package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"jira-panel/internal/sinedb"
	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

func sineDBConfigOut(cfg *store.SINEDBConfig) gin.H {
	if cfg == nil {
		cfg = &store.SINEDBConfig{}
	}
	return gin.H{
		"url":            cfg.URL,
		"user":           cfg.User,
		"passwordMasked": mask(cfg.PasswordEnc),
		"configured":     cfg.URL != "" && cfg.User != "" && cfg.PasswordEnc != "",
	}
}

// GetSineDBConfig 返回 DB 直连统计的连接状态，不回传密码明文。
func (h *Handler) GetSineDBConfig(c *gin.Context) {
	cfg, err := h.st.GetSINEDBConfig(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, sineDBConfigOut(cfg))
}

type sineDBConfigReq struct {
	URL      string `json:"url"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// PutSineDBConfig 保存 DB 直连统计的只读账号；密码留空表示保留原值。
func (h *Handler) PutSineDBConfig(c *gin.Context) {
	var req sineDBConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	url := strings.TrimSpace(req.URL)
	user := strings.TrimSpace(req.User)
	if url == "" || user == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "数据库地址和账号不能为空"})
		return
	}

	ctx := context.Background()
	cfg, err := h.st.GetSINEDBConfig(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if cfg == nil {
		cfg = &store.SINEDBConfig{}
	}
	cfg.URL = url
	cfg.User = user
	if req.Password != "" {
		enc, err := h.aiCrypto.encrypt(req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		cfg.PasswordEnc = enc
	}
	if cfg.PasswordEnc == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "密码不能为空"})
		return
	}
	if err := h.st.SaveSINEDBConfig(ctx, cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, sineDBConfigOut(cfg))
}

// GetSineDBStats 按日期区间直连 MySQL 聚合访问统计。
func (h *Handler) GetSineDBStats(c *gin.Context) {
	startStr := strings.TrimSpace(c.Query("start"))
	endStr := strings.TrimSpace(c.Query("end"))
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.Local
	}
	start, err := time.ParseInLocation("2006-01-02", startStr, loc)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "开始日期格式应为 YYYY-MM-DD"})
		return
	}
	end, err := time.ParseInLocation("2006-01-02", endStr, loc)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "结束日期格式应为 YYYY-MM-DD"})
		return
	}
	if start.After(end) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "开始日期不能晚于结束日期"})
		return
	}

	stored, err := h.st.GetSINEDBConfig(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	dbCfg := sinedb.Config{}
	if stored != nil {
		dbCfg.URL = strings.TrimSpace(stored.URL)
		dbCfg.User = strings.TrimSpace(stored.User)
		if stored.PasswordEnc != "" {
			dbCfg.Password, err = h.aiCrypto.decrypt(stored.PasswordEnc)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "数据库密码解密失败: " + err.Error()})
				return
			}
		}
	}
	if err := dbCfg.Validate(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
	defer cancel()
	dashboard, err := sinedb.BuildDashboard(ctx, dbCfg, start, end.AddDate(0, 0, 1))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, dashboard)
}
