package api

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

const aiUnlockTTL = 10 * time.Minute

type aiCrypto struct{ key []byte }

// newAICrypto 优先使用 AI_ACCOUNT_KEY 环境变量，否则在 ~/.codebuddy/config 下生成并复用本地密钥文件。
// 环境变量为 64 位 hex 时直接作为原始密钥（便于容器间复用同一密钥解密历史数据），否则按密码短语做 sha256。
func newAICrypto() (*aiCrypto, error) {
	if env := strings.TrimSpace(os.Getenv("AI_ACCOUNT_KEY")); env != "" {
		if key, err := hex.DecodeString(env); err == nil && len(key) == 32 {
			return &aiCrypto{key: key}, nil
		}
		sum := sha256.Sum256([]byte(env))
		return &aiCrypto{key: sum[:]}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".codebuddy", "config")
	path := filepath.Join(dir, "ai_accounts.key")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		encoded := []byte(hex.EncodeToString(b))
		if err := os.WriteFile(path, encoded, 0600); err != nil {
			return nil, err
		}
		raw = encoded
	} else if err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("AI 账号加密密钥无效: %s", path)
	}
	return &aiCrypto{key: key}, nil
}

func (c *aiCrypto) encrypt(plain string) (string, error) {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil)), nil
}

func (c *aiCrypto) decrypt(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("密文格式错误")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

type aiAdminState struct {
	mu     sync.Mutex
	tokens map[string]time.Time
}

func (s *aiAdminState) issue() (string, time.Time) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	expiry := time.Now().Add(aiUnlockTTL)
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, exp := range s.tokens {
		if exp.Before(time.Now()) {
			delete(s.tokens, k)
		}
	}
	s.tokens[token] = expiry
	return token, expiry
}

func (s *aiAdminState) valid(token string) bool {
	if token == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	expiry, ok := s.tokens[token]
	return ok && expiry.After(time.Now())
}

func adminHash(saltHex, password string) (string, error) {
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append(salt, []byte(password)...))
	return hex.EncodeToString(sum[:]), nil
}

func (h *Handler) verifyAdminPassword(ctx context.Context, password string) bool {
	admin, err := h.st.GetAIAdmin(ctx)
	if err != nil || admin == nil {
		return false
	}
	hash, err := adminHash(admin.Salt, password)
	return err == nil && hash == admin.Hash
}

func (h *Handler) AIOverview(c *gin.Context) {
	ctx := context.Background()
	accounts, err := h.st.ListAIAccounts(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	people, err := h.st.ListAIPeople(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	links, err := h.st.ListAILinks(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	usages, err := h.st.ListAIUsages(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for i := range accounts {
		accounts[i].PasswordSet = accounts[i].PasswordEnc != ""
	}
	c.JSON(http.StatusOK, gin.H{"accounts": accounts, "people": people, "links": links, "usages": usages})
}

type aiAccountReq struct {
	Account        string `json:"account"`
	Tool           string `json:"tool"`
	Owner          string `json:"owner"`
	QuotaExhausted bool   `json:"quotaExhausted"`
	Password       string `json:"password"`
	Note           string `json:"note"`
}

func (h *Handler) CreateAIAccount(c *gin.Context) {
	var req aiAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Account = strings.TrimSpace(req.Account)
	if req.Account == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "账号不能为空"})
		return
	}
	ctx := context.Background()
	old, err := h.st.GetAIAccountByName(ctx, req.Account)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if old != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "账号已存在"})
		return
	}
	enc := ""
	if req.Password != "" {
		enc, err = h.aiCrypto.encrypt(req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	a := &store.AIAccount{Account: req.Account, Tool: req.Tool, Owner: req.Owner, QuotaExhausted: req.QuotaExhausted, Note: req.Note, PasswordEnc: enc}
	if err := h.st.CreateAIAccount(ctx, a); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	a.PasswordSet = enc != ""
	c.JSON(http.StatusOK, a)
}

func (h *Handler) UpdateAIAccount(c *gin.Context) {
	var req aiAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx := context.Background()
	a, err := h.st.GetAIAccount(ctx, c.Param("id"))
	if err != nil || a == nil {
		if err == nil {
			err = errors.New("账号不存在")
		}
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(req.Account) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "账号不能为空"})
		return
	}
	if dup, err := h.st.GetAIAccountByName(ctx, strings.TrimSpace(req.Account)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	} else if dup != nil && dup.ID != a.ID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "账号已存在"})
		return
	}
	a.Account, a.Tool, a.Owner, a.Note = strings.TrimSpace(req.Account), req.Tool, req.Owner, req.Note
	a.QuotaExhausted = req.QuotaExhausted
	if req.Password != "" {
		a.PasswordEnc, err = h.aiCrypto.encrypt(req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	if err := h.st.UpdateAIAccount(ctx, a); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	a.PasswordSet = a.PasswordEnc != ""
	c.JSON(http.StatusOK, a)
}

func (h *Handler) DeleteAIAccount(c *gin.Context) {
	if err := h.st.DeleteAIAccount(context.Background(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) DecryptAIAccountPassword(c *gin.Context) {
	if !h.aiAdmin.valid(c.GetHeader("X-Unlock-Token")) {
		c.JSON(http.StatusForbidden, gin.H{"error": "请先输入管理密码解锁"})
		return
	}
	a, err := h.st.GetAIAccount(context.Background(), c.Param("id"))
	if err != nil || a == nil {
		if err == nil {
			err = errors.New("账号不存在")
		}
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	plain, err := h.aiCrypto.decrypt(a.PasswordEnc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码解密失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"password": plain})
}

type aiPersonReq struct {
	Name string `json:"name"`
	Dept string `json:"dept"`
}

func (h *Handler) CreateAIPerson(c *gin.Context) {
	var req aiPersonReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "姓名不能为空"})
		return
	}
	p := &store.AIPerson{Name: req.Name, Dept: req.Dept}
	if err := h.st.CreateAIPerson(context.Background(), p); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h *Handler) UpdateAIPerson(c *gin.Context) {
	var req aiPersonReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx := context.Background()
	p, err := h.st.GetAIPerson(ctx, c.Param("id"))
	if err != nil || p == nil {
		if err == nil {
			err = errors.New("人员不存在")
		}
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "姓名不能为空"})
		return
	}
	p.Name, p.Dept = strings.TrimSpace(req.Name), req.Dept
	if err := h.st.UpdateAIPerson(ctx, p); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h *Handler) DeleteAIPerson(c *gin.Context) {
	if err := h.st.DeleteAIPerson(context.Background(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) CreateAILink(c *gin.Context) {
	var req struct {
		Person  string `json:"person"`
		Account string `json:"account"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(req.Person) == "" || strings.TrimSpace(req.Account) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "人员和账号不能为空"})
		return
	}
	l, err := h.st.CreateAILink(context.Background(), &store.AILink{Person: req.Person, Account: req.Account})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, l)
}

func (h *Handler) DeleteAILink(c *gin.Context) {
	if err := h.st.DeleteAILink(context.Background(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) UpsertAIUsage(c *gin.Context) {
	var req struct {
		Scope string  `json:"scope"`
		Key   string  `json:"key"`
		Month string  `json:"month"`
		Value float64 `json:"value"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if (req.Scope != "account" && req.Scope != "person") || strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.Month) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "范围、对象或月份不合法"})
		return
	}
	u, err := h.st.UpsertAIUsage(context.Background(), &store.AIUsage{
		Scope: req.Scope, Key: strings.TrimSpace(req.Key), Month: strings.TrimSpace(req.Month), Value: req.Value,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, u)
}

func (h *Handler) DeleteAIUsage(c *gin.Context) {
	if err := h.st.DeleteAIUsage(context.Background(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) AIAdminStatus(c *gin.Context) {
	admin, err := h.st.GetAIAdmin(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"configured": admin != nil})
}

type aiAdminReq struct {
	Password    string `json:"password"`
	OldPassword string `json:"oldPassword"`
}

func (h *Handler) SetAIAdminPassword(c *gin.Context) {
	var req aiAdminReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req.Password) < 4 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "管理密码至少 4 位"})
		return
	}
	ctx := context.Background()
	admin, err := h.st.GetAIAdmin(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if admin != nil && !h.verifyAdminPassword(ctx, req.OldPassword) {
		c.JSON(http.StatusForbidden, gin.H{"error": "原管理密码不正确"})
		return
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	saltHex := hex.EncodeToString(salt)
	hash, err := adminHash(saltHex, req.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := h.st.SaveAIAdmin(ctx, &store.AIAdmin{Salt: saltHex, Hash: hash}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	token, expiry := h.aiAdmin.issue()
	c.JSON(http.StatusOK, gin.H{"ok": true, "token": token, "expiresAt": expiry})
}

func (h *Handler) UnlockAIAdmin(c *gin.Context) {
	var req aiAdminReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !h.verifyAdminPassword(context.Background(), req.Password) {
		c.JSON(http.StatusForbidden, gin.H{"error": "管理密码不正确"})
		return
	}
	token, expiry := h.aiAdmin.issue()
	c.JSON(http.StatusOK, gin.H{"ok": true, "token": token, "expiresAt": expiry})
}
