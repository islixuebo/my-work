package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

const authTokenTTL = 24 * time.Hour

type authState struct {
	mu     sync.RWMutex
	tokens map[string]string // token -> username
}

func (a *authState) issue(username string) (string, time.Time) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	a.mu.Lock()
	a.tokens[token] = username
	a.mu.Unlock()
	return token, time.Now().Add(authTokenTTL)
}

func (a *authState) user(token string) (string, bool) {
	if token == "" {
		return "", false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	u, ok := a.tokens[token]
	return u, ok
}

func (a *authState) revoke(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.tokens, token)
}

func bearer(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return c.GetHeader("X-Auth-Token")
}

// AuthMiddleware 保护 /api/*，白名单为登录与令牌探测接口。
func (h *Handler) AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.URL.Path == "/api/auth/login" || !strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Next()
			return
		}
		username, ok := h.auth.user(bearer(c))
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未登录或会话已过期"})
			return
		}
		c.Set("authUser", username)
		c.Next()
	}
}

// SeedDefaultUser 首次启动确保存在本地用户 lixuebo/lixuebo（按 username 判断，不重复创建）。
func (h *Handler) SeedDefaultUser(ctx context.Context) {
	const def = "lixuebo"
	u, err := h.st.GetUserByUsername(ctx, def)
	if err != nil {
		log.Printf("警告: 检查默认用户失败: %v", err)
		return
	}
	if u != nil {
		return
	}
	enc, err := h.aiCrypto.encrypt(def)
	if err != nil {
		log.Printf("警告: 加密默认用户密码失败: %v", err)
		return
	}
	u = &store.User{
		Username: def, DisplayName: "李雪波", Source: "local", Role: "admin", Enabled: true, PasswordEnc: enc,
	}
	if err := h.st.CreateUser(ctx, u); err != nil {
		log.Printf("警告: 创建默认用户失败: %v", err)
	}
}

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *Handler) Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名和密码不能为空"})
		return
	}
	ctx := context.Background()
	u, err := h.st.GetUserByUsername(ctx, req.Username)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if u == nil || !u.Enabled {
		c.JSON(http.StatusForbidden, gin.H{"error": "用户不存在或已停用"})
		return
	}
	if u.Source == "domain" {
		c.JSON(http.StatusForbidden, gin.H{"error": "域账号请通过域认证登录"})
		return
	}
	plain, err := h.aiCrypto.decrypt(u.PasswordEnc)
	if err != nil || plain != req.Password {
		c.JSON(http.StatusForbidden, gin.H{"error": "密码错误"})
		return
	}
	token, expiry := h.auth.issue(u.Username)
	c.JSON(http.StatusOK, gin.H{"token": token, "expiresAt": expiry, "user": u})
}

func (h *Handler) Logout(c *gin.Context) {
	h.auth.revoke(bearer(c))
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) AuthMe(c *gin.Context) {
	username, _ := c.Get("authUser")
	u, err := h.st.GetUserByUsername(context.Background(), username.(string))
	if err != nil || u == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户不存在"})
		return
	}
	c.JSON(http.StatusOK, u)
}

type passwordReq struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

func (h *Handler) ChangePassword(c *gin.Context) {
	var req passwordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req.NewPassword) < 4 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "新密码至少 4 位"})
		return
	}
	username, _ := c.Get("authUser")
	u, err := h.st.GetUserByUsername(context.Background(), username.(string))
	if err != nil || u == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户不存在"})
		return
	}
	old, err := h.aiCrypto.decrypt(u.PasswordEnc)
	if err != nil || old != req.OldPassword {
		c.JSON(http.StatusForbidden, gin.H{"error": "原密码不正确"})
		return
	}
	enc, err := h.aiCrypto.encrypt(req.NewPassword)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	u.PasswordEnc = enc
	if err := h.st.UpdateUser(context.Background(), u); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
