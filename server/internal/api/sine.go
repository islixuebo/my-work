package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"jira-panel/internal/sine"
	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

// SINEConfigOut 是对外的配置视图，凭证只回传掩码。
type sineConfigOut struct {
	BaseURL        string `json:"baseUrl"`
	LoginPath      string `json:"loginPath"`
	Username       string `json:"username"`
	PasswordMasked string `json:"passwordMasked"`
	TokenMasked    string `json:"tokenMasked"`
	Configured     bool   `json:"configured"`
	UpdatedAt      string `json:"updatedAt"`
}

func sineCfgOut(c *store.SINEConfig) sineConfigOut {
	out := sineConfigOut{
		BaseURL: c.BaseURL, LoginPath: c.LoginPath, Username: c.Username,
		PasswordMasked: mask(c.PasswordEnc), TokenMasked: mask(c.Token),
		Configured: c.BaseURL != "" && (c.PasswordEnc != "" || c.Token != ""),
	}
	if !c.UpdatedAt.IsZero() {
		out.UpdatedAt = c.UpdatedAt.Format(time.RFC3339)
	}
	return out
}

// mask 不解密，按密文长度给固定掩码，避免明文回传。
func mask(secret string) string {
	if secret == "" {
		return ""
	}
	return "••••••"
}

func (h *Handler) GetSINEConfig(c *gin.Context) {
	cfg, err := h.st.GetSINEConfig(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if cfg == nil {
		cfg = &store.SINEConfig{LoginPath: sine.DefaultLoginPath}
	}
	c.JSON(http.StatusOK, sineCfgOut(cfg))
}

type sineConfigReq struct {
	BaseURL   string `json:"baseUrl"`
	LoginPath string `json:"loginPath"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	Token     string `json:"token"`
}

func (h *Handler) PutSINEConfig(c *gin.Context) {
	var req sineConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx := context.Background()
	cfg, err := h.st.GetSINEConfig(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if cfg == nil {
		cfg = &store.SINEConfig{}
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if cfg.BaseURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "服务地址不能为空"})
		return
	}
	cfg.LoginPath = strings.TrimSpace(req.LoginPath)
	if cfg.LoginPath == "" {
		cfg.LoginPath = sine.DefaultLoginPath
	}
	cfg.Username = strings.TrimSpace(req.Username)
	// 空密码/空 token 保留旧值（掩码提交场景）
	if req.Password != "" {
		enc, err := h.aiCrypto.encrypt(req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		cfg.PasswordEnc = enc
	}
	if req.Token != "" {
		enc, err := h.aiCrypto.encrypt(req.Token)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		cfg.Token = enc
	}
	if err := h.st.SaveSINEConfig(ctx, cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, sineCfgOut(cfg))
}

// sineClientFrom 用当前配置构造客户端，凭证解密后传入；未配置返回 nil。
func (h *Handler) sineClientFrom() (*sine.Client, error) {
	cfg, err := h.st.GetSINEConfig(context.Background())
	if err != nil || cfg == nil || cfg.BaseURL == "" {
		return nil, fmt.Errorf("请先在配置管理页填写 SINE 服务地址与凭证")
	}
	password := ""
	if cfg.PasswordEnc != "" {
		password, _ = h.aiCrypto.decrypt(cfg.PasswordEnc)
	}
	token := ""
	if cfg.Token != "" {
		token, _ = h.aiCrypto.decrypt(cfg.Token)
	}
	if password == "" && token == "" {
		return nil, fmt.Errorf("请填写 SINE 密码或 Token")
	}
	return sine.New(cfg.BaseURL, cfg.LoginPath, cfg.Username, password, token), nil
}

// TestSINEConfig 测试登录并拉一页访问统计。
func (h *Handler) TestSINEConfig(c *gin.Context) {
	cli, err := h.sineClientFrom()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	token, err := cli.Login(ctx)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "登录失败: " + err.Error()})
		return
	}
	records, err := cli.FetchAll(ctx, token, "today")
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "取数失败: " + err.Error()})
		return
	}
	subs := 0
	for _, m := range records {
		subs += len(m.SubModules)
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "modules": len(records), "subModules": subs})
}

// RefreshSINEStats 拉全量 + 聚合 + 缓存，返回看板数据。
func (h *Handler) RefreshSINEStats(c *gin.Context) {
	timeRange := strings.TrimSpace(c.Query("timeRange"))
	if timeRange == "" {
		timeRange = "7d"
	}
	cli, err := h.sineClientFrom()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	token, err := cli.Login(ctx)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "登录失败: " + err.Error()})
		return
	}
	records, err := cli.FetchAll(ctx, token, timeRange)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "取数失败: " + err.Error()})
		return
	}
	if len(records) == 0 {
		c.JSON(http.StatusBadGateway, gin.H{"error": "SINE 未返回访问数据，请检查时间范围与权限"})
		return
	}

	// 部门映射：增量查新增账号，已缓存账号不重复请求
	deptMap, err := h.st.GetSINEDeptMap(ctx)
	if err != nil {
		deptMap = map[string]store.SINEDept{}
	}
	usernames := map[string]bool{}
	for _, m := range records {
		for _, sm := range m.SubModules {
			for _, u := range sm.Users {
				if u.Username != "" {
					usernames[u.Username] = true
				}
			}
		}
	}
	names := make([]string, 0, len(usernames))
	for name := range usernames {
		if _, ok := deptMap[name]; !ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		if ctx.Err() != nil {
			break
		}
		info, err := cli.FetchDept(ctx, token, name)
		if err == nil && info != nil {
			deptMap[name] = store.SINEDept{Room: info.Room, Center: info.Center, Group: info.Group}
		} else {
			deptMap[name] = store.SINEDept{Room: "未知"}
		}
	}
	_ = h.st.SaveSINEDeptMap(ctx, deptMap)

	// 聚合：store 映射 → sine.DeptInfo
	depts := make(map[string]sine.DeptInfo, len(deptMap))
	for name, d := range deptMap {
		depts[name] = sine.DeptInfo{Room: d.Room, Center: d.Center, Group: d.Group}
	}
	dashboard := sine.Aggregate(records, depts, timeRange, nil)
	now := time.Now()
	dashboard.GeneratedAt = now.Format("2006-01-02 15:04:05")
	raw, _ := json.Marshal(dashboard)
	if err := h.st.SaveSINESnapshot(ctx, &store.SINESnapshot{
		JSON: string(raw), TimeRange: timeRange, GeneratedAt: now,
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "缓存快照失败: " + err.Error()})
		return
	}
	// 每日原始记录落盘，供后续按时间粒度/自选区间重新聚合
	dailyRecords := records
	if timeRange != "today" {
		dailyRecords, err = cli.FetchAll(ctx, token, "today")
	}
	if err == nil {
		if dailyRaw, e := json.Marshal(dailyRecords); e == nil {
			_ = h.st.SaveSINDailyRaw(ctx, now.Format("2006-01-02"), string(dailyRaw))
		}
	}
	c.JSON(http.StatusOK, dashboard)
}

// GetSINEHistory 按日期区间重聚合每日落盘的原始记录。
func (h *Handler) GetSINEHistory(c *gin.Context) {
	start, end := strings.TrimSpace(c.Query("start")), strings.TrimSpace(c.Query("end"))
	if _, err := time.Parse("2006-01-02", start); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "开始日期格式应为 YYYY-MM-DD"})
		return
	}
	if _, err := time.Parse("2006-01-02", end); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "结束日期格式应为 YYYY-MM-DD"})
		return
	}
	if start > end {
		c.JSON(http.StatusBadRequest, gin.H{"error": "开始日期不能晚于结束日期"})
		return
	}
	ctx := context.Background()
	docs, err := h.st.ListSINDailyRaw(ctx, start, end)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var records []sine.RawRecord
	for _, doc := range docs {
		var day []sine.RawRecord
		if e := json.Unmarshal([]byte(doc.JSON), &day); e == nil {
			records = append(records, day...)
		}
	}
	if len(records) == 0 {
		c.JSON(http.StatusOK, gin.H{"not_refreshed": true})
		return
	}
	deptMap, err := h.st.GetSINEDeptMap(ctx)
	if err != nil {
		deptMap = map[string]store.SINEDept{}
	}
	depts := make(map[string]sine.DeptInfo, len(deptMap))
	for name, d := range deptMap {
		depts[name] = sine.DeptInfo{Room: d.Room, Center: d.Center, Group: d.Group}
	}
	dashboard := sine.Aggregate(records, depts, start+"~"+end, nil)
	dashboard.GeneratedAt = time.Now().Format("2006-01-02 15:04:05")
	c.JSON(http.StatusOK, dashboard)
}

// SINEAIRisk 基于当前看板数据生成 AI 风险分析。
func (h *Handler) SINEAIRisk(c *gin.Context) {
	var dashboard sine.Dashboard
	if err := c.ShouldBindJSON(&dashboard); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cli := h.aiClientOrRespond(c, "SINE风险分析")
	if cli == nil {
		return
	}
	risks, err := cli.SineRiskAnalysis(context.Background(), &dashboard)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"risks": risks})
}

// GetSINEStats 读最近一次缓存快照；未刷新过时返回 not_refreshed。
func (h *Handler) GetSINEStats(c *gin.Context) {
	snap, err := h.st.GetSINESnapshot(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if snap == nil || snap.JSON == "" {
		c.JSON(http.StatusOK, gin.H{"not_refreshed": true})
		return
	}
	var dashboard any
	if err := json.Unmarshal([]byte(snap.JSON), &dashboard); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "缓存数据解析失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, dashboard)
}
