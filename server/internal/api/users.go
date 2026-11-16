package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

type userReq struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Source      string `json:"source"`
	Domain      string `json:"domain"`
	Email       string `json:"email"`
	Dept        string `json:"dept"`
	Role        string `json:"role"`
	Enabled     *bool  `json:"enabled"`
	Note        string `json:"note"`
	Password    string `json:"password"`
}

func normalizeUser(req userReq, u *store.User) string {
	u.Username = strings.TrimSpace(req.Username)
	u.DisplayName = strings.TrimSpace(req.DisplayName)
	u.Source = req.Source
	if u.Source != "domain" {
		u.Source = "local"
	}
	u.Domain = strings.TrimSpace(req.Domain)
	u.Email = strings.TrimSpace(req.Email)
	u.Dept = strings.TrimSpace(req.Dept)
	u.Role = req.Role
	if u.Role != "admin" {
		u.Role = "user"
	}
	if req.Enabled != nil {
		u.Enabled = *req.Enabled
	}
	u.Note = strings.TrimSpace(req.Note)
	return u.Username
}

func (h *Handler) ListUsers(c *gin.Context) {
	us, err := h.st.ListUsers(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, us)
}

func (h *Handler) CreateUser(c *gin.Context) {
	var req userReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	u := &store.User{Enabled: true}
	username := normalizeUser(req, u)
	if username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名不能为空"})
		return
	}
	ctx := context.Background()
	if dup, err := h.st.GetUserByUsername(ctx, username); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	} else if dup != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名已存在"})
		return
	}
	if req.Password != "" {
		enc, err := h.aiCrypto.encrypt(req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		u.PasswordEnc = enc
	}
	if err := h.st.CreateUser(ctx, u); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	u.PasswordSet = u.PasswordEnc != ""
	c.JSON(http.StatusOK, u)
}

func (h *Handler) UpdateUser(c *gin.Context) {
	var req userReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx := context.Background()
	u, err := h.st.GetUser(ctx, c.Param("id"))
	if err != nil || u == nil {
		if err == nil {
			err = errors.New("用户不存在")
		}
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	username := normalizeUser(req, u)
	if username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名不能为空"})
		return
	}
	if dup, err := h.st.GetUserByUsername(ctx, username); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	} else if dup != nil && dup.ID != u.ID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名已存在"})
		return
	}
	if req.Password != "" {
		enc, err := h.aiCrypto.encrypt(req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		u.PasswordEnc = enc
	}
	if err := h.st.UpdateUser(ctx, u); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	u.PasswordSet = u.PasswordEnc != ""
	c.JSON(http.StatusOK, u)
}

func (h *Handler) DeleteUser(c *gin.Context) {
	if err := h.st.DeleteUser(context.Background(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
