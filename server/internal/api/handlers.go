package api

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"

	"jira-panel/internal/ai"
	"jira-panel/internal/config"
	"jira-panel/internal/jira"
	"jira-panel/internal/reconcile"
	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	jc    *jira.Client
	st    *store.Store
	mu    sync.Mutex
	cache map[int]cacheEntry
}

type cacheEntry struct {
	issues   []jira.Issue
	expireAt time.Time
}

func NewHandler(jc *jira.Client, st *store.Store) *Handler {
	return &Handler{jc: jc, st: st, cache: map[int]cacheEntry{}}
}

func (h *Handler) clearCache() {
	h.mu.Lock()
	h.cache = map[int]cacheEntry{}
	h.mu.Unlock()
}

func (h *Handler) sprintIssuesCached(sprintID int) ([]jira.Issue, error) {
	h.mu.Lock()
	if e, ok := h.cache[sprintID]; ok && time.Now().Before(e.expireAt) {
		h.mu.Unlock()
		return e.issues, nil
	}
	h.mu.Unlock()
	issues, err := h.jc.SprintIssues(sprintID)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.cache[sprintID] = cacheEntry{issues: issues, expireAt: time.Now().Add(5 * time.Minute)}
	h.mu.Unlock()
	return issues, nil
}

func (h *Handler) ListSprints(c *gin.Context) {
	sprints, err := h.jc.ListSprints()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	rs := make([]reconcile.Sprint, 0, len(sprints))
	for _, s := range sprints {
		rs = append(rs, reconcile.Sprint{ID: s.ID, Name: s.Name, State: s.State, StartDate: s.StartDate, EndDate: s.EndDate})
	}
	cur, _ := reconcile.CurrentSprint(rs, time.Now())
	out := make([]gin.H, 0, len(sprints))
	for _, s := range sprints {
		out = append(out, gin.H{
			"id": s.ID, "name": s.Name, "state": s.State,
			"startDate": s.StartDate, "endDate": s.EndDate,
			"isCurrent": s.ID == cur.ID,
		})
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) SprintIssues(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	issues, err := h.sprintIssuesCached(id)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, issues)
}

func (h *Handler) CreateBaseline(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	issues, err := h.jc.SprintIssues(id)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	sprints, err := h.jc.ListSprints()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	name := strconv.Itoa(id)
	for _, s := range sprints {
		if s.ID == id {
			name = s.Name
		}
	}
	docs := make([]store.IssueDoc, 0, len(issues))
	for _, i := range issues {
		docs = append(docs, store.IssueDoc{
			Key: i.Key, Summary: i.Summary, Type: i.Type, Status: i.Status,
			StatusCategory: i.StatusCategory, Priority: i.Priority, Assignee: i.Assignee,
			Duedate: i.Duedate, EpicKey: i.EpicKey, SprintID: i.SprintID,
		})
	}
	b := &store.Baseline{
		SprintID: id, SprintName: name, CapturedAt: time.Now(),
		IssueCount: len(docs), Issues: docs,
	}
	if err := h.st.SaveBaseline(context.Background(), b); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "issueCount": len(docs)})
}

func (h *Handler) GetBaseline(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	b, err := h.st.LatestBaseline(context.Background(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if b == nil {
		c.JSON(http.StatusOK, nil)
		return
	}
	c.JSON(http.StatusOK, b)
}

func (h *Handler) Reconcile(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	base, err := h.st.LatestBaseline(context.Background(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if base == nil {
		c.JSON(http.StatusOK, gin.H{"error": "no_baseline", "message": "请先生成本周基线"})
		return
	}
	cur, err := h.sprintIssuesCached(id)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	bi := make([]reconcile.Issue, 0, len(base.Issues))
	for _, d := range base.Issues {
		bi = append(bi, reconcile.Issue{Key: d.Key, Summary: d.Summary, StatusCategory: d.StatusCategory, SprintID: d.SprintID, Duedate: d.Duedate})
	}
	ci := make([]reconcile.Issue, 0, len(cur))
	for _, i := range cur {
		ci = append(ci, reconcile.Issue{Key: i.Key, Summary: i.Summary, StatusCategory: i.StatusCategory, SprintID: i.SprintID, Duedate: i.Duedate})
	}
	r := reconcile.Reconcile(bi, ci, time.Now())
	c.JSON(http.StatusOK, gin.H{
		"completed": r.Completed, "undone": r.Undone, "moved": r.Moved,
		"added": r.Added, "removed": r.Removed, "overdue": r.Overdue, "kpi": r.KPI,
	})
}

func (h *Handler) ListFocus(c *gin.Context) {
	keys, err := h.st.FocusKeys(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, keys)
}

func (h *Handler) SetFocus(c *gin.Context) {
	key := c.Param("key")
	var body struct{ Note string `json:"note"` }
	_ = c.ShouldBindJSON(&body)
	if err := h.st.SetFocus(context.Background(), key, body.Note); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) RemoveFocus(c *gin.Context) {
	key := c.Param("key")
	if err := h.st.RemoveFocus(context.Background(), key); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) applyConfig(cfg *store.JiraConfig) {
	h.jc.SetCredentials(cfg.BaseURL, cfg.PAT)
	h.clearCache()
}

func (h *Handler) GetConfig(c *gin.Context) {
	cfg, err := h.st.GetJiraConfig(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	base, pat := h.jc.Credentials()
	if cfg == nil {
		cfg = &store.JiraConfig{BaseURL: base, PAT: pat}
	}
	c.JSON(http.StatusOK, gin.H{
		"baseUrl":    cfg.BaseURL,
		"browseUrl":  config.BrowseURL(cfg.BaseURL, cfg.BrowseBaseURL),
		"patMasked":  config.MaskPAT(cfg.PAT),
		"configured": cfg.PAT != "",
		"updatedAt":  cfg.UpdatedAt,
	})
}

func (h *Handler) PutConfig(c *gin.Context) {
	var body struct {
		BaseURL       string `json:"baseUrl"`
		PAT           string `json:"pat"`
		BrowseBaseURL string `json:"browseBaseUrl"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cur, _ := h.st.GetJiraConfig(context.Background())
	base, pat := h.jc.Credentials()
	cfg := &store.JiraConfig{
		BaseURL:       body.BaseURL,
		BrowseBaseURL: body.BrowseBaseURL,
		PAT:           body.PAT,
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = base
	}
	if cfg.PAT == "" {
		if cur != nil && cur.PAT != "" {
			cfg.PAT = cur.PAT
		} else {
			cfg.PAT = pat
		}
	}
	if err := h.st.SaveJiraConfig(context.Background(), cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	h.applyConfig(cfg)
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "baseUrl": cfg.BaseURL,
		"browseUrl": config.BrowseURL(cfg.BaseURL, cfg.BrowseBaseURL),
		"patMasked": config.MaskPAT(cfg.PAT), "configured": true,
	})
}

func (h *Handler) TestConfig(c *gin.Context) {
	var body struct {
		BaseURL string `json:"baseUrl"`
		PAT     string `json:"pat"`
	}
	_ = c.ShouldBindJSON(&body)
	base, curPat := h.jc.Credentials()
	if body.BaseURL == "" {
		body.BaseURL = base
	}
	if body.PAT == "" {
		body.PAT = curPat
	}
	name, err := jira.Myself(body.BaseURL, body.PAT)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "displayName": name})
}

// aiConfigInput 合并提交值与已存配置：空值回退到已存值，base/model 空则填默认。
func (h *Handler) resolveAIConfig(in store.AIConfig) store.AIConfig {
	saved, _ := h.st.GetAIConfig(context.Background())
	var out store.AIConfig
	if saved != nil {
		out = *saved
	}
	if in.BaseURL != "" {
		out.BaseURL = in.BaseURL
	}
	if in.APIKey != "" {
		out.APIKey = in.APIKey
	}
	if in.Model != "" {
		out.Model = in.Model
	}
	if out.BaseURL == "" {
		out.BaseURL = "https://api.deepseek.com"
	}
	if out.Model == "" {
		out.Model = "deepseek-chat"
	}
	return out
}

func (h *Handler) GetAIConfig(c *gin.Context) {
	cfg, err := h.st.GetAIConfig(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	base, model := "https://api.deepseek.com", "deepseek-chat"
	key := ""
	if cfg != nil {
		base, model, key = cfg.BaseURL, cfg.Model, cfg.APIKey
	}
	c.JSON(http.StatusOK, gin.H{
		"baseUrl": base, "model": model,
		"apiKeyMasked": config.MaskPAT(key), "configured": key != "",
	})
}

func (h *Handler) PutAIConfig(c *gin.Context) {
	var body struct {
		BaseURL string `json:"baseUrl"`
		APIKey  string `json:"apiKey"`
		Model   string `json:"model"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cfg := h.resolveAIConfig(store.AIConfig{BaseURL: body.BaseURL, APIKey: body.APIKey, Model: body.Model})
	if err := h.st.SaveAIConfig(context.Background(), &cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "baseUrl": cfg.BaseURL, "model": cfg.Model,
		"apiKeyMasked": config.MaskPAT(cfg.APIKey), "configured": cfg.APIKey != "",
	})
}

func (h *Handler) TestAIConfig(c *gin.Context) {
	var body struct {
		BaseURL string `json:"baseUrl"`
		APIKey  string `json:"apiKey"`
		Model   string `json:"model"`
	}
	_ = c.ShouldBindJSON(&body)
	cfg := h.resolveAIConfig(store.AIConfig{BaseURL: body.BaseURL, APIKey: body.APIKey, Model: body.Model})
	if cfg.APIKey == "" {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "请先填写 API Key"})
		return
	}
	reply, err := ai.New(cfg.BaseURL, cfg.APIKey, cfg.Model).Test(context.Background())
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "reply": reply})
}

// ListAIModels 从上游拉取可用模型列表（下拉选择用）。
func (h *Handler) ListAIModels(c *gin.Context) {
	var body struct {
		BaseURL string `json:"baseUrl"`
		APIKey  string `json:"apiKey"`
	}
	_ = c.ShouldBindJSON(&body)
	cfg := h.resolveAIConfig(store.AIConfig{BaseURL: body.BaseURL, APIKey: body.APIKey})
	if cfg.APIKey == "" {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "请先填写 API Key"})
		return
	}
	models, err := ai.New(cfg.BaseURL, cfg.APIKey, cfg.Model).ListModels(context.Background())
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "models": models})
}

func (h *Handler) GenerateReport(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	cfg, err := h.st.GetAIConfig(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if cfg == nil || cfg.APIKey == "" {
		c.JSON(http.StatusOK, gin.H{"error": "not_configured", "message": "请先在设置页配置 DeepSeek"})
		return
	}
	base, err := h.st.LatestBaseline(context.Background(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if base == nil {
		c.JSON(http.StatusOK, gin.H{"error": "no_baseline", "message": "请先生成本周基线"})
		return
	}
	cur, err := h.sprintIssuesCached(id)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	bi := make([]reconcile.Issue, 0, len(base.Issues))
	for _, d := range base.Issues {
		bi = append(bi, reconcile.Issue{Key: d.Key, Summary: d.Summary, StatusCategory: d.StatusCategory, SprintID: d.SprintID, Duedate: d.Duedate})
	}
	ci := make([]reconcile.Issue, 0, len(cur))
	for _, i := range cur {
		ci = append(ci, reconcile.Issue{Key: i.Key, Summary: i.Summary, StatusCategory: i.StatusCategory, SprintID: i.SprintID, Duedate: i.Duedate})
	}
	r := reconcile.Reconcile(bi, ci, time.Now())

	sprintName := base.SprintName
	report, err := ai.New(cfg.BaseURL, cfg.APIKey, cfg.Model).Complete(context.Background(), ai.BuildReportPrompt(sprintName, r))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"report": report, "sprintName": sprintName, "model": cfg.Model})
}

func (h *Handler) RegisterRoutes(r *gin.Engine) {
	r.GET("/api/sprints", h.ListSprints)
	r.GET("/api/sprints/:id/issues", h.SprintIssues)
	r.POST("/api/sprints/:id/baseline", h.CreateBaseline)
	r.GET("/api/sprints/:id/baseline", h.GetBaseline)
	r.GET("/api/sprints/:id/reconcile", h.Reconcile)
	r.GET("/api/focus", h.ListFocus)
	r.POST("/api/focus/:key", h.SetFocus)
	r.DELETE("/api/focus/:key", h.RemoveFocus)
	r.GET("/api/config", h.GetConfig)
	r.PUT("/api/config", h.PutConfig)
	r.POST("/api/config/test", h.TestConfig)
	r.GET("/api/ai/config", h.GetAIConfig)
	r.PUT("/api/ai/config", h.PutAIConfig)
	r.POST("/api/ai/config/test", h.TestAIConfig)
	r.POST("/api/ai/models", h.ListAIModels)
	r.POST("/api/sprints/:id/report", h.GenerateReport)
}
