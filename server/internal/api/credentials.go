package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

// credUploadDir 返回附件根目录（~/.codebuddy/config/myamin-credentials）。
func credUploadDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".codebuddy", "config", "myamin-credentials")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// 凭证列表 / 详情 / 增改 / 删
func (h *Handler) ListCredentials(c *gin.Context) {
	items, err := h.st.ListCredentials(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}

type credReq struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	Secret      string `json:"secret"`
	Category    string `json:"category"`
	AccountType string `json:"accountType"`
	Account     string `json:"account"`
	Note        string `json:"note"`
}

func (h *Handler) CreateCredential(c *gin.Context) {
	var req credReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名不能为空"})
		return
	}
	enc := ""
	if req.Password != "" {
		var err error
		enc, err = h.aiCrypto.encrypt(req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	secretEnc := ""
	if req.Secret != "" {
		var err error
		secretEnc, err = h.aiCrypto.encrypt(req.Secret)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	cred := &store.Credential{
		Username: req.Username, PasswordEnc: enc, SecretEnc: secretEnc, Category: req.Category,
		AccountType: req.AccountType, Account: req.Account, Note: req.Note,
	}
	if err := h.st.CreateCredential(context.Background(), cred); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	cred.PasswordSet = enc != ""
	cred.SecretSet = secretEnc != ""
	c.JSON(http.StatusOK, cred)
}

func (h *Handler) UpdateCredential(c *gin.Context) {
	var req credReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx := context.Background()
	cred, err := h.st.GetCredential(ctx, c.Param("id"))
	if err != nil || cred == nil {
		if err == nil {
			err = fmt.Errorf("记录不存在")
		}
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名不能为空"})
		return
	}
	cred.Username, cred.Category = req.Username, req.Category
	cred.AccountType, cred.Account, cred.Note = req.AccountType, req.Account, req.Note
	if req.Password != "" {
		cred.PasswordEnc, err = h.aiCrypto.encrypt(req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	if req.Secret != "" {
		cred.SecretEnc, err = h.aiCrypto.encrypt(req.Secret)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	if err := h.st.UpdateCredential(ctx, cred); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	cred.PasswordSet = cred.PasswordEnc != ""
	cred.SecretSet = cred.SecretEnc != ""
	c.JSON(http.StatusOK, cred)
}

func (h *Handler) DeleteCredential(c *gin.Context) {
	ctx := context.Background()
	id := c.Param("id")
	cred, err := h.st.GetCredential(ctx, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if cred != nil {
		root, rerr := credUploadDir()
		if rerr == nil {
			_ = os.RemoveAll(filepath.Join(root, id)) // 删除该记录整个附件目录
		}
	}
	if err := h.st.DeleteCredential(ctx, id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// 查看明文密码：需管理密码解锁 token（复用 aiAdmin）。
func (h *Handler) DecryptCredentialPassword(c *gin.Context) {
	if !h.aiAdmin.valid(c.GetHeader("X-Unlock-Token")) {
		c.JSON(http.StatusForbidden, gin.H{"error": "请先输入管理密码解锁"})
		return
	}
	cred, err := h.st.GetCredential(context.Background(), c.Param("id"))
	if err != nil || cred == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}
	plain, err := h.aiCrypto.decrypt(cred.PasswordEnc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码解密失败: " + err.Error()})
		return
	}
	secret := ""
	if cred.SecretEnc != "" {
		secret, err = h.aiCrypto.decrypt(cred.SecretEnc)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "加密区解密失败: " + err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"password": plain, "secret": secret})
}

// 附件上传：multipart 文件字段名为 file。
func (h *Handler) UploadCredentialAttachment(c *gin.Context) {
	ctx := context.Background()
	cred, err := h.st.GetCredential(ctx, c.Param("id"))
	if err != nil || cred == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少文件: " + err.Error()})
		return
	}
	defer file.Close()
	if header.Size > 20<<20 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件不能超过 20MB"})
		return
	}
	root, err := credUploadDir()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	dir := filepath.Join(root, cred.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ext := filepath.Ext(header.Filename)
	stored := randomHex(16) + ext
	if err := saveUploaded(file, filepath.Join(dir, stored)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	att := store.CredAttachment{
		ID: randomHex(8), Name: header.Filename, StoredName: stored,
		Size: header.Size, UploadedAt: time.Now().Format("2006-01-02 15:04"),
	}
	cred.Attachments = append(cred.Attachments, att)
	if err := h.st.PatchCredentialAttachments(ctx, cred.ID, cred.Attachments); err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	cred.PasswordSet = cred.PasswordEnc != ""
	cred.SecretSet = cred.SecretEnc != ""
	c.JSON(http.StatusOK, cred)
}

func saveUploaded(src multipart.File, dst string) error {
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, src)
	return err
}

// 附件删除。
func (h *Handler) DeleteCredentialAttachment(c *gin.Context) {
	ctx := context.Background()
	cred, err := h.st.GetCredential(ctx, c.Param("id"))
	if err != nil || cred == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}
	attID := c.Param("aid")
	next := make([]store.CredAttachment, 0, len(cred.Attachments))
	var removed *store.CredAttachment
	for _, a := range cred.Attachments {
		if a.ID == attID {
			removed = &a
			continue
		}
		next = append(next, a)
	}
	if removed == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "附件不存在"})
		return
	}
	if root, rerr := credUploadDir(); rerr == nil {
		_ = os.Remove(filepath.Join(root, cred.ID, removed.StoredName))
	}
	if err := h.st.PatchCredentialAttachments(ctx, cred.ID, next); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	cred.Attachments = next
	cred.PasswordSet = cred.PasswordEnc != ""
	cred.SecretSet = cred.SecretEnc != ""
	c.JSON(http.StatusOK, cred)
}

// 附件下载。
func (h *Handler) DownloadCredentialAttachment(c *gin.Context) {
	ctx := context.Background()
	cred, err := h.st.GetCredential(ctx, c.Param("id"))
	if err != nil || cred == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}
	attID := c.Param("aid")
	var found *store.CredAttachment
	for i := range cred.Attachments {
		if cred.Attachments[i].ID == attID {
			found = &cred.Attachments[i]
			break
		}
	}
	if found == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "附件不存在"})
		return
	}
	root, err := credUploadDir()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	path := filepath.Join(root, cred.ID, found.StoredName)
	if _, err := os.Stat(path); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件已丢失"})
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": found.Name}))
	c.File(path)
}

// 字段选项字典。
func (h *Handler) GetCredOptions(c *gin.Context) {
	o, err := h.st.GetCredOptions(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, o)
}

func (h *Handler) SaveCredOptions(c *gin.Context) {
	var o store.CredOptions
	if err := c.ShouldBindJSON(&o); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.st.SaveCredOptions(context.Background(), &o); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
