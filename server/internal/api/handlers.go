package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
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
	jc *jira.Client
	st *store.Store

	sprintMu    sync.RWMutex
	sprintCache []jira.Sprint // Sprint 列表最近一次成功结果，JIRA 不可用时兜底
	syncMu      sync.Mutex    // 多页面同时刷新时串行同步，避免水位竞争

	aiCrypto *aiCrypto
	aiAdmin  *aiAdminState
	auth     *authState
}

func NewHandler(jc *jira.Client, st *store.Store) (*Handler, error) {
	crypto, err := newAICrypto()
	if err != nil {
		return nil, err
	}
	h := &Handler{jc: jc, st: st, aiCrypto: crypto, aiAdmin: &aiAdminState{tokens: map[string]time.Time{}}, auth: &authState{tokens: map[string]string{}}}
	h.SeedDefaultUser(context.Background())
	return h, nil
}

// syncNow 增量同步任务到本地快照：首次全量，之后只拉 updated >= 上次同步-60s 的变更任务。
// 回退 60s 防边界漏单，重叠部分 upsert 幂等。
func (h *Handler) syncNow(ctx context.Context) (int, bool, error) {
	h.syncMu.Lock()
	defer h.syncMu.Unlock()
	last, err := h.st.GetSyncState(ctx)
	if err != nil {
		return 0, false, err
	}
	var jql string
	full := last.IsZero()
	// 范围：工作台两个固定项目 + 当前用户经办/报告的所有其他项目（「我的任务」跨项目）
	const scope = "(project IN (SDCDIGI, SDCDN) OR assignee = currentUser() OR reporter = currentUser())"
	if full {
		jql = scope + " ORDER BY key ASC"
	} else {
		from := last.Add(-60 * time.Second).Format("2006/01/02 15:04")
		jql = fmt.Sprintf("%s AND updated >= \"%s\" ORDER BY updated ASC", scope, from)
	}
	issues, err := h.jc.SearchIssues(jql)
	if err != nil {
		return 0, full, err
	}
	docs := make([]store.IssueDoc, 0, len(issues))
	for _, i := range issues {
		docs = append(docs, store.IssueDoc{
			Key: i.Key, Project: i.Project, Summary: i.Summary, Type: i.Type, Status: i.Status,
			StatusCategory: i.StatusCategory, Priority: i.Priority, Assignee: i.Assignee, Reporter: i.Reporter,
			Duedate: i.Duedate, DeliveryDate: i.DeliveryDate, ParentKey: i.ParentKey, EpicKey: i.EpicKey, SprintID: i.SprintID, System: i.System, Version: i.Version,
			Raw: i.RawMap(),
		})
	}
	if err := h.st.UpsertIssues(ctx, docs); err != nil {
		return 0, full, err
	}
	if err := h.st.SaveSyncState(ctx, time.Now()); err != nil {
		return 0, full, err
	}
	return len(docs), full, nil
}

// sprintIssuesFromCache 从快照读取某 Sprint 的任务（转 jira.Issue 保持响应结构不变）。
func (h *Handler) sprintIssuesFromCache(sprintID int) ([]jira.Issue, error) {
	docs, err := h.st.GetIssuesBySprint(context.Background(), sprintID)
	if err != nil {
		return nil, err
	}
	issues := make([]jira.Issue, 0, len(docs))
	for _, d := range docs {
		issues = append(issues, jira.Issue{
			Key: d.Key, Project: d.Project, Summary: d.Summary, Type: d.Type, Status: d.Status,
			StatusCategory: d.StatusCategory, Priority: d.Priority, Assignee: d.Assignee, Reporter: d.Reporter,
			Duedate: d.Duedate, DeliveryDate: d.DeliveryDate, ParentKey: d.ParentKey, EpicKey: d.EpicKey, SprintID: d.SprintID, System: d.System, Version: d.Version,
		})
	}
	return issues, nil
}

// reconcileCurrentIssues 构造核对用的 current 任务集：基线中每个 key 的当前真实状态
// （被移出 Sprint 的任务 SprintID 已变化，会被识别为 Moved）+ 当前 Sprint 的任务（用于发现新增）。
// 只用 sprintIssuesFromCache 会因按 SprintID 过滤而漏掉被移走的任务，导致 Moved 恒空。
func (h *Handler) reconcileCurrentIssues(ctx context.Context, baseline []store.IssueDoc, sprintID int) ([]jira.Issue, error) {
	keys := make([]string, 0, len(baseline))
	for _, d := range baseline {
		keys = append(keys, d.Key)
	}
	docs, err := h.st.GetIssuesByKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(docs))
	out := make([]jira.Issue, 0, len(docs))
	toIssue := func(d store.IssueDoc) jira.Issue {
		return jira.Issue{
			Key: d.Key, Project: d.Project, Summary: d.Summary, Type: d.Type, Status: d.Status,
			StatusCategory: d.StatusCategory, Priority: d.Priority, Assignee: d.Assignee, Reporter: d.Reporter,
			Duedate: d.Duedate, DeliveryDate: d.DeliveryDate, ParentKey: d.ParentKey, EpicKey: d.EpicKey, SprintID: d.SprintID, System: d.System, Version: d.Version,
		}
	}
	for _, d := range docs {
		seen[d.Key] = true
		out = append(out, toIssue(d))
	}
	// 补当前 Sprint 中、基线里没有的任务（新增）
	cur, err := h.st.GetIssuesBySprint(ctx, sprintID)
	if err != nil {
		return nil, err
	}
	for _, d := range cur {
		if seen[d.Key] {
			continue
		}
		seen[d.Key] = true
		out = append(out, toIssue(d))
	}
	return out, nil
}

// getSprintsWithFallback 实时拉 Sprint 列表并缓存；JIRA 不可用时返回最近一次成功结果。
func (h *Handler) getSprintsWithFallback() ([]jira.Sprint, error) {
	sprints, err := h.jc.ListSprints()
	if err == nil {
		h.sprintMu.Lock()
		h.sprintCache = sprints
		h.sprintMu.Unlock()
		if b, e := json.Marshal(sprints); e == nil {
			_ = h.st.SaveSprintCache(context.Background(), string(b))
		}
		return sprints, nil
	}
	h.sprintMu.RLock()
	cached := h.sprintCache
	h.sprintMu.RUnlock()
	if len(cached) > 0 {
		return cached, nil
	}
	// 内存无缓存（如刚重启），从 Mongo 取上次成功结果
	if raw, e := h.st.GetSprintCache(context.Background()); e == nil && raw != "" {
		var fromDB []jira.Sprint
		if json.Unmarshal([]byte(raw), &fromDB) == nil && len(fromDB) > 0 {
			h.sprintMu.Lock()
			h.sprintCache = fromDB
			h.sprintMu.Unlock()
			return fromDB, nil
		}
	}
	return nil, err
}

func (h *Handler) ListSprints(c *gin.Context) {
	sprints, err := h.getSprintsWithFallback()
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
	issues, err := h.sprintIssuesFromCache(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, issues)
}

// Sync 手动触发增量同步（前端 load 前调用）。
func (h *Handler) Sync(c *gin.Context) {
	n, full, err := h.syncNow(context.Background())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "updated": n, "full": full, "syncedAt": time.Now()})
}

func (h *Handler) CreateBaseline(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	// 生成基线前强制增量同步，保证快照尽量新
	if _, _, err := h.syncNow(context.Background()); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	issues, err := h.sprintIssuesFromCache(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if len(issues) == 0 {
		c.JSON(http.StatusOK, gin.H{"error": "empty_sprint", "message": "快照中该 Sprint 无任务，请稍后重试"})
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
			Key: i.Key, Project: i.Project, Summary: i.Summary, Type: i.Type, Status: i.Status,
			StatusCategory: i.StatusCategory, Priority: i.Priority, Assignee: i.Assignee, Reporter: i.Reporter,
			Duedate: i.Duedate, DeliveryDate: i.DeliveryDate, ParentKey: i.ParentKey, EpicKey: i.EpicKey, SprintID: i.SprintID, System: i.System, Version: i.Version,
			Raw: i.RawMap(),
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
	// 同一 Sprint 只保留最新一条基线，避免重复点击导致历史无限堆积。
	if err := h.st.PruneBaselines(context.Background(), id, b.CapturedAt); err != nil {
		log.Printf("警告: 清理旧基线失败 sprint=%d: %v", id, err)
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
	cur, err := h.reconcileCurrentIssues(context.Background(), base.Issues, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	bi := make([]reconcile.Issue, 0, len(base.Issues))
	for _, d := range base.Issues {
		bi = append(bi, reconcile.Issue{Key: d.Key, Summary: d.Summary, Type: d.Type, Status: d.Status, Priority: d.Priority, StatusCategory: d.StatusCategory, Assignee: d.Assignee, Duedate: d.Duedate, ParentKey: d.ParentKey, EpicKey: d.EpicKey, System: d.System, SprintID: d.SprintID})
	}
	ci := make([]reconcile.Issue, 0, len(cur))
	for _, i := range cur {
		ci = append(ci, reconcile.Issue{Key: i.Key, Summary: i.Summary, Type: i.Type, Status: i.Status, Priority: i.Priority, StatusCategory: i.StatusCategory, Assignee: i.Assignee, Duedate: i.Duedate, ParentKey: i.ParentKey, EpicKey: i.EpicKey, System: i.System, SprintID: i.SprintID})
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
	var body struct {
		Note string `json:"note"`
	}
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
		"baseUrl":       cfg.BaseURL,
		"browseBaseUrl": cfg.BrowseBaseURL,
		"browseUrl":     config.BrowseURL(cfg.BaseURL, cfg.BrowseBaseURL),
		"patMasked":     config.MaskPAT(cfg.PAT),
		"configured":    cfg.PAT != "",
		"updatedAt":     cfg.UpdatedAt,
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
	if cfg.BrowseBaseURL == "" && cur != nil {
		cfg.BrowseBaseURL = cur.BrowseBaseURL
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
	cli := ai.New(cfg.BaseURL, cfg.APIKey, cfg.Model)
	h.hookAIUsage(cli, &cfg, "连接测试")
	reply, err := cli.Test(context.Background())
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
	cur, err := h.reconcileCurrentIssues(context.Background(), base.Issues, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	bi := make([]reconcile.Issue, 0, len(base.Issues))
	for _, d := range base.Issues {
		bi = append(bi, reconcile.Issue{Key: d.Key, Summary: d.Summary, Type: d.Type, Status: d.Status, Priority: d.Priority, StatusCategory: d.StatusCategory, Assignee: d.Assignee, Duedate: d.Duedate, ParentKey: d.ParentKey, EpicKey: d.EpicKey, System: d.System, SprintID: d.SprintID})
	}
	ci := make([]reconcile.Issue, 0, len(cur))
	for _, i := range cur {
		ci = append(ci, reconcile.Issue{Key: i.Key, Summary: i.Summary, Type: i.Type, Status: i.Status, Priority: i.Priority, StatusCategory: i.StatusCategory, Assignee: i.Assignee, Duedate: i.Duedate, ParentKey: i.ParentKey, EpicKey: i.EpicKey, System: i.System, SprintID: i.SprintID})
	}
	r := reconcile.Reconcile(bi, ci, time.Now())

	sprintName := base.SprintName
	cli := ai.New(cfg.BaseURL, cfg.APIKey, cfg.Model)
	h.hookAIUsage(cli, cfg, "周报生成")
	report, err := cli.Complete(context.Background(), ai.BuildReportPrompt(sprintName, r))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"report": report, "sprintName": sprintName, "model": cfg.Model})
}

// hookAIUsage 给客户端挂上用量回调：每次成功调用写入调用日志（时间/功能/模型/token/估算费用）。
func (h *Handler) hookAIUsage(cli *ai.Client, cfg *store.AIConfig, feature string) {
	cli.SetUsageHook(func(u ai.Usage) {
		cost := ai.EstimateCost(cfg.Model, u)
		if p, err := h.st.GetAIPricing(context.Background()); err == nil && p != nil && len(p.Prices) > 0 {
			custom := make(map[string]ai.Price, len(p.Prices))
			for k, v := range p.Prices {
				custom[strings.ToLower(strings.TrimSpace(k))] = ai.Price{Input: v.Input, CachedInput: v.CachedInput, Output: v.Output}
			}
			cost = ai.EstimateCostWithPrices(cfg.Model, u, custom)
		}
		_ = h.st.SaveAILog(context.Background(), store.AILog{
			Time: time.Now(), Feature: feature, Model: cfg.Model,
			PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens,
			CachedTokens: u.CachedTokens, TotalTokens: u.TotalTokens,
			Cost: cost,
		})
	})
}

// AIPricingGet 返回可维护价表；未配置时返回内置默认价供前端展示。
func (h *Handler) AIPricingGet(c *gin.Context) {
	p, err := h.st.GetAIPricing(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	prices := map[string]store.AIPricingPrice{}
	if p != nil {
		prices = p.Prices
	} else {
		for k, v := range ai.ModelPrices {
			prices[k] = store.AIPricingPrice{Input: v.Input, CachedInput: v.CachedInput, Output: v.Output}
		}
	}
	c.JSON(http.StatusOK, gin.H{"prices": prices, "default": store.AIPricingPrice{Input: ai.DefaultPrice.Input, CachedInput: ai.DefaultPrice.CachedInput, Output: ai.DefaultPrice.Output}, "configured": p != nil})
}

// AIPricingSave 保存价表（整表覆盖）。
func (h *Handler) AIPricingSave(c *gin.Context) {
	var req struct {
		Prices map[string]store.AIPricingPrice `json:"prices" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	clean := make(map[string]store.AIPricingPrice, len(req.Prices))
	for k, v := range req.Prices {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" || v.Input < 0 || v.CachedInput < 0 || v.Output < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "模型名或价格不合法"})
			return
		}
		clean[k] = v
	}
	if err := h.st.SaveAIPricing(context.Background(), &store.AIPricing{Prices: clean}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// aiClientOrRespond 读取 AI 配置并构造客户端；未配置时写响应并返回 nil。
func (h *Handler) aiClientOrRespond(c *gin.Context, feature string) *ai.Client {
	cfg, err := h.st.GetAIConfig(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return nil
	}
	if cfg == nil || cfg.APIKey == "" {
		c.JSON(http.StatusOK, gin.H{"error": "not_configured", "message": "请先在配置管理页配置 DeepSeek"})
		return nil
	}
	cli := ai.New(cfg.BaseURL, cfg.APIKey, cfg.Model)
	h.hookAIUsage(cli, cfg, feature)
	return cli
}

// AIBalance 查询当前 API Key 的账户余额（DeepSeek /user/balance）。
func (h *Handler) AIBalance(c *gin.Context) {
	cfg, err := h.st.GetAIConfig(context.Background())
	if err != nil || cfg == nil || cfg.APIKey == "" {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "请先配置 API Key"})
		return
	}
	base := strings.TrimSuffix(strings.TrimRight(cfg.BaseURL, "/"), "/v1")
	if base == "" {
		base = "https://api.deepseek.com"
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, base+"/user/balance", nil)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": err.Error()})
		return
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": err.Error()})
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(raw))})
		return
	}
	var result struct {
		BalanceInfos []map[string]any `json:"balance_infos"`
		ErrorMsg     string           `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "解析余额响应失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": result.ErrorMsg == "", "error": result.ErrorMsg, "infos": result.BalanceInfos})
}

// AILogs 返回最近的模型调用记录。
func (h *Handler) AILogs(c *gin.Context) {
	limit, _ := strconv.ParseInt(c.Query("limit"), 10, 64)
	logs, err := h.st.ListAILogs(context.Background(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"logs": logs})
}

// EpicAISummary AI 生成 Epic 分组摘要（epicKey 为空表示「未关联数字化项目」）。
func (h *Handler) EpicAISummary(c *gin.Context) {
	var body struct {
		Project string `json:"project"`
		EpicKey string `json:"epicKey"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Project == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "project 必填"})
		return
	}
	cli := h.aiClientOrRespond(c, "Epic摘要")
	if cli == nil {
		return
	}
	docs, err := h.st.GetIssuesByProject(context.Background(), body.Project)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// Epic 标题从大表取（Epic 本身也是一条 issue）
	epicTitle := ""
	items := make([]ai.EpicIssue, 0, len(docs))
	for _, d := range docs {
		if d.Key == body.EpicKey {
			epicTitle = d.Summary
		}
		if d.EpicKey == body.EpicKey {
			items = append(items, ai.EpicIssue{
				Key: d.Key, Summary: d.Summary, Type: d.Type,
				Status: d.Status, Due: d.Duedate, Assignee: d.Assignee,
			})
		}
	}
	if len(items) == 0 {
		c.JSON(http.StatusOK, gin.H{"error": "empty", "message": "该分组无任务"})
		return
	}
	summary, err := cli.EpicSummary(context.Background(), body.Project, epicTitle, items)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"summary": summary})
}

// RiskAIAnalysis 基于周计划核对数据生成 AI 风险分析。
func (h *Handler) RiskAIAnalysis(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	cli := h.aiClientOrRespond(c, "风险分析")
	if cli == nil {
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
	cur, err := h.reconcileCurrentIssues(context.Background(), base.Issues, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	bi := make([]reconcile.Issue, 0, len(base.Issues))
	for _, d := range base.Issues {
		bi = append(bi, reconcile.Issue{Key: d.Key, Summary: d.Summary, Type: d.Type, Status: d.Status, Priority: d.Priority, StatusCategory: d.StatusCategory, Assignee: d.Assignee, Duedate: d.Duedate, ParentKey: d.ParentKey, EpicKey: d.EpicKey, System: d.System, SprintID: d.SprintID})
	}
	ci := make([]reconcile.Issue, 0, len(cur))
	for _, i := range cur {
		ci = append(ci, reconcile.Issue{Key: i.Key, Summary: i.Summary, Type: i.Type, Status: i.Status, Priority: i.Priority, StatusCategory: i.StatusCategory, Assignee: i.Assignee, Duedate: i.Duedate, ParentKey: i.ParentKey, EpicKey: i.EpicKey, System: i.System, SprintID: i.SprintID})
	}
	r := reconcile.Reconcile(bi, ci, time.Now())
	analysis, err := cli.RiskAnalysis(context.Background(), base.SprintName, r)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"analysis": analysis})
}

// PublishRelease 发布版本：只接受已完成需求，回写 JIRA fixVersions 并留本地发布记录。
func (h *Handler) PublishRelease(c *gin.Context) {
	var body struct {
		Project   string   `json:"project"`
		Version   string   `json:"version"`
		IssueKeys []string `json:"issueKeys"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式错误"})
		return
	}
	body.Version = strings.TrimSpace(body.Version)
	if body.Project == "" || body.Version == "" || len(body.IssueKeys) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "项目、版本号、需求列表必填"})
		return
	}
	docs, err := h.st.GetIssuesByKeys(context.Background(), body.IssueKeys)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	byKey := make(map[string]store.IssueDoc, len(docs))
	for _, d := range docs {
		byKey[d.Key] = d
	}
	invalid := make([]string, 0)
	for _, key := range body.IssueKeys {
		d, ok := byKey[key]
		if !ok || d.StatusCategory != "done" {
			invalid = append(invalid, key)
		}
	}
	if len(invalid) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅已完成的需求可以发布", "keys": invalid})
		return
	}
	versions, err := h.jc.ListVersions(body.Project)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "读取 JIRA 版本列表失败: " + err.Error()})
		return
	}
	versionID := ""
	for _, v := range versions {
		if v.Name == body.Version {
			versionID = v.ID
			break
		}
	}
	if versionID == "" {
		created, err := h.jc.CreateVersion(body.Project, body.Version)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"ok": false, "error": "创建 JIRA 版本失败: " + err.Error()})
			return
		}
		versionID = created.ID
	}
	failed := make([]string, 0)
	for _, key := range body.IssueKeys {
		if err := h.jc.UpdateFields(key, map[string]any{
			"fixVersions": []map[string]string{{"id": versionID}},
		}); err != nil {
			failed = append(failed, key+": "+err.Error())
		}
	}
	if len(failed) > 0 {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "部分需求回写 JIRA 失败", "failed": failed})
		return
	}
	rec := store.Release{
		Project: body.Project, Version: body.Version, IssueKeys: body.IssueKeys,
		Count: len(body.IssueKeys), ReleasedAt: time.Now(),
	}
	if err := h.st.SaveRelease(context.Background(), rec); err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "JIRA 已回写，但本地发布记录保存失败: " + err.Error()})
		return
	}
	// 回写后立即刷新大表快照，让「版本」列即时可见。
	if refreshed, err := h.jc.IssuesByKeys(body.IssueKeys); err == nil {
		updates := make([]store.IssueDoc, 0, len(refreshed))
		for _, i := range refreshed {
			updates = append(updates, store.IssueDoc{
				Key: i.Key, Project: i.Project, Summary: i.Summary, Type: i.Type, Status: i.Status,
				StatusCategory: i.StatusCategory, Priority: i.Priority, Assignee: i.Assignee, Reporter: i.Reporter,
				Duedate: i.Duedate, DeliveryDate: i.DeliveryDate, ParentKey: i.ParentKey, EpicKey: i.EpicKey,
				SprintID: i.SprintID, System: i.System, Version: i.Version, Raw: i.RawMap(),
			})
		}
		_ = h.st.UpsertIssues(context.Background(), updates)
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "version": body.Version, "count": len(body.IssueKeys)})
}

// ListReleaseRecords 返回最近的发布记录。
func (h *Handler) ListReleaseRecords(c *gin.Context) {
	limit, _ := strconv.ParseInt(c.Query("limit"), 10, 64)
	records, err := h.st.ListReleases(context.Background(), c.Query("project"), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"records": records})
}

// HomeSummary 首页总览：当前周 KPI + 重点关注任务实时详情。
func (h *Handler) HomeSummary(c *gin.Context) {
	// 与我相关清单（按配置：状态/报告人/经办人），与 Sprint 无关，无论有无当前周都返回
	relatedTasks := []gin.H{}
	if cfg, err := h.st.GetRelatedConfig(context.Background()); err == nil && len(cfg) > 0 {
		if docs, err := h.st.GetRelatedIssues(context.Background(), cfg); err == nil {
			for _, d := range docs {
				relatedTasks = append(relatedTasks, gin.H{
					"key": d.Key, "project": d.Project, "summary": d.Summary, "type": d.Type, "status": d.Status,
					"statusCategory": d.StatusCategory, "assignee": d.Assignee, "reporter": d.Reporter,
					"duedate": d.Duedate, "parentKey": d.ParentKey, "epicKey": d.EpicKey,
				})
			}
		}
	}

	sprints, err := h.getSprintsWithFallback()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	rs := make([]reconcile.Sprint, 0, len(sprints))
	for _, s := range sprints {
		rs = append(rs, reconcile.Sprint{ID: s.ID, Name: s.Name, State: s.State, StartDate: s.StartDate, EndDate: s.EndDate})
	}
	cur, ok := reconcile.CurrentSprint(rs, time.Now())
	if !ok {
		c.JSON(http.StatusOK, gin.H{"currentSprint": nil, "kpi": nil, "focusTasks": []gin.H{}, "focusCount": 0, "relatedTasks": relatedTasks})
		return
	}

	// 本周 KPI：有基线才计算
	var kpiOut any
	if base, _ := h.st.LatestBaseline(context.Background(), cur.ID); base != nil {
		if curIssues, err := h.reconcileCurrentIssues(context.Background(), base.Issues, cur.ID); err == nil {
			bi := make([]reconcile.Issue, 0, len(base.Issues))
			for _, d := range base.Issues {
				bi = append(bi, reconcile.Issue{Key: d.Key, Summary: d.Summary, Type: d.Type, Status: d.Status, Priority: d.Priority, StatusCategory: d.StatusCategory, Assignee: d.Assignee, Duedate: d.Duedate, ParentKey: d.ParentKey, EpicKey: d.EpicKey, System: d.System, SprintID: d.SprintID})
			}
			ci := make([]reconcile.Issue, 0, len(curIssues))
			for _, i := range curIssues {
				ci = append(ci, reconcile.Issue{Key: i.Key, Summary: i.Summary, Type: i.Type, Status: i.Status, Priority: i.Priority, StatusCategory: i.StatusCategory, Assignee: i.Assignee, Duedate: i.Duedate, ParentKey: i.ParentKey, EpicKey: i.EpicKey, System: i.System, SprintID: i.SprintID})
			}
			r := reconcile.Reconcile(bi, ci, time.Now())
			kpiOut = r.KPI
		}
	}

	// 重点关注任务详情：直接引用任务大表（快照），不再实时调 JIRA
	focusTasks := []gin.H{}
	if keys, _ := h.st.FocusKeys(context.Background()); len(keys) > 0 {
		if docs, err := h.st.GetIssuesByKeys(context.Background(), keys); err == nil {
			ty, tm, td := time.Now().Date()
			today := time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC)
			for _, d := range docs {
				overdue := false
				if d.Duedate != "" && len(d.Duedate) >= 10 && d.StatusCategory != "done" {
					if dd, e := time.Parse("2006-01-02", d.Duedate[:10]); e == nil {
						overdue = dd.Before(today)
					}
				}
				focusTasks = append(focusTasks, gin.H{
					"key": d.Key, "summary": d.Summary, "type": d.Type, "status": d.Status,
					"statusCategory": d.StatusCategory, "assignee": d.Assignee, "duedate": d.Duedate,
					"parentKey": d.ParentKey, "epicKey": d.EpicKey,
					"overdue": overdue, "sprintId": d.SprintID,
				})
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"currentSprint": gin.H{"id": cur.ID, "name": cur.Name, "startDate": cur.StartDate, "endDate": cur.EndDate},
		"kpi":           kpiOut,
		"focusTasks":    focusTasks,
		"focusCount":    len(focusTasks),
		"relatedTasks":  relatedTasks,
	})
}

// issueOut 把大表文档转为 API 输出结构。
func issueOut(docs []store.IssueDoc) []gin.H {
	out := make([]gin.H, 0, len(docs))
	for _, d := range docs {
		out = append(out, gin.H{
			"key": d.Key, "project": d.Project, "summary": d.Summary, "type": d.Type,
			"status": d.Status, "statusCategory": d.StatusCategory, "priority": d.Priority,
			"assignee": d.Assignee, "reporter": d.Reporter, "duedate": d.Duedate, "deliveryDate": d.DeliveryDate, "parentKey": d.ParentKey, "epicKey": d.EpicKey, "sprintId": d.SprintID,
			"system": d.System, "version": d.Version,
		})
	}
	return out
}

// listProjectIssues 返回指定项目的全部任务（读大表）。
func (h *Handler) listProjectIssues(c *gin.Context, project string) {
	docs, err := h.st.GetIssuesByProject(context.Background(), project)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, issueOut(docs))
}

// ListDigitalProjectVersions 返回 SDCDIGI 项目的全部 JIRA 版本（实时，含全量版本信息）。
func (h *Handler) ListDigitalProjectVersions(c *gin.Context) {
	versions, err := h.jc.ListVersions("SDCDIGI")
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "读取 JIRA 版本列表失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, versions)
}

// ListDigitalProjectVersionIssues 返回 SDCDIGI 指定版本下的全部任务（实时 JQL 查询）。
func (h *Handler) ListDigitalProjectVersionIssues(c *gin.Context) {
	version := strings.TrimSpace(c.Query("version"))
	if version == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 version 参数"})
		return
	}
	escaped := strings.ReplaceAll(version, `"`, `\"`)
	jql := fmt.Sprintf(`project = SDCDIGI AND fixVersion = "%s" ORDER BY key ASC`, escaped)
	issues, err := h.jc.SearchIssues(jql)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "查询版本任务失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, issues)
}

// ListMyIssues 返回当前用户相关的全部任务（经办人或报告人，跨项目，读大表）。
// 当前用户名实时查 /rest/api/2/myself；JIRA 不可达时降级用首次成功后缓存的 displayName。
func (h *Handler) ListMyIssues(c *gin.Context) {
	ctx := context.Background()
	user, err := h.jc.CurrentUser()
	if err != nil {
		if user, _ = h.st.GetMyselfName(ctx); user == "" {
			c.JSON(http.StatusBadGateway, gin.H{"error": "无法获取当前用户（JIRA 不可达且无缓存），请先在配置管理页测试连接"})
			return
		}
	} else {
		_ = h.st.SaveMyselfName(ctx, user)
	}
	docs, err := h.st.GetIssuesByUser(ctx, user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// 排除项目过滤（配置管理 → 项目排除）
	excluded, _ := h.st.GetExcludedProjects(ctx)
	if len(excluded) > 0 {
		exSet := make(map[string]bool, len(excluded))
		for _, p := range excluded {
			exSet[p] = true
		}
		filtered := docs[:0]
		for _, d := range docs {
			if !exSet[d.Project] {
				filtered = append(filtered, d)
			}
		}
		docs = filtered
	}
	projects, _ := h.projectsMap(ctx)
	c.JSON(http.StatusOK, gin.H{"user": user, "issues": issueOut(docs), "projects": projects})
}

// projectsMap 项目 key→中文名：实时拉取并缓存，JIRA 不可达时用缓存兜底。
func (h *Handler) projectsMap(ctx context.Context) (map[string]string, error) {
	if ps, err := h.jc.ListProjects(); err == nil {
		projects := make(map[string]string, len(ps))
		for _, p := range ps {
			projects[p.Key] = p.Name
		}
		if err := h.st.SaveProjectsMap(ctx, projects); err != nil {
			return projects, err
		}
		return projects, nil
	}
	cached, err := h.st.GetProjectsMap(ctx)
	if cached == nil {
		return map[string]string{}, err
	}
	return cached, err
}

// GetProjectsList 返回全部 JIRA 项目（key→中文名）。
func (h *Handler) GetProjectsList(c *gin.Context) {
	projects, err := h.projectsMap(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"projects": projects})
}

// GetExcludedProjects 返回排除的项目 key 列表。
func (h *Handler) GetExcludedProjects(c *gin.Context) {
	projects, err := h.st.GetExcludedProjects(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if projects == nil {
		projects = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"projects": projects})
}

// PutExcludedProjects 保存排除的项目 key 列表。
func (h *Handler) PutExcludedProjects(c *gin.Context) {
	var body struct {
		Projects []string `json:"projects"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.Projects == nil {
		body.Projects = []string{}
	}
	if err := h.st.SaveExcludedProjects(context.Background(), body.Projects); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "projects": body.Projects})
}

// ListJiraPriorities JIRA 优先级列表（编辑弹窗下拉用）。
func (h *Handler) ListJiraPriorities(c *gin.Context) {
	ps, err := h.jc.ListPriorities()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	out := make([]gin.H, 0, len(ps))
	for _, p := range ps {
		out = append(out, gin.H{"id": p.ID, "name": p.Name})
	}
	c.JSON(http.StatusOK, out)
}

// ListAssignableUsers 任务可分配的用户（经办人选择用，支持 q 搜索过滤）。
func (h *Handler) ListAssignableUsers(c *gin.Context) {
	users, err := h.jc.AssignableUsers(c.Param("key"), c.Query("q"))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	out := make([]gin.H, 0, len(users))
	for _, u := range users {
		out = append(out, gin.H{"name": u.Name, "displayName": u.DisplayName})
	}
	c.JSON(http.StatusOK, out)
}

// GetIssue 返回任务详情（读大表 + raw 提取关键元数据）。
func (h *Handler) GetIssue(c *gin.Context) {
	key := c.Param("key")
	docs, err := h.st.GetIssuesByKeys(context.Background(), []string{key})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if len(docs) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不在本地快照中，请先同步"})
		return
	}
	d := docs[0]
	created, updated, creator, desc := "", "", "", ""
	if d.Raw != nil {
		if v, ok := d.Raw["created"].(string); ok {
			created = v
		}
		if v, ok := d.Raw["updated"].(string); ok {
			updated = v
		}
		if c2, ok := d.Raw["creator"].(map[string]any); ok {
			creator, _ = c2["displayName"].(string)
		}
		if v, ok := d.Raw["description"].(string); ok {
			if r := []rune(v); len(r) > 800 {
				v = string(r[:800]) + "……（截断）"
			}
			desc = v
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"key": d.Key, "project": d.Project, "summary": d.Summary, "type": d.Type,
		"status": d.Status, "statusCategory": d.StatusCategory, "priority": d.Priority,
		"assignee": d.Assignee, "reporter": d.Reporter, "duedate": d.Duedate,
		"deliveryDate": d.DeliveryDate, "parentKey": d.ParentKey,
		"epicKey": d.EpicKey, "sprintId": d.SprintID, "system": d.System, "version": d.Version,
		"created": created, "updated": updated, "creator": creator, "description": desc,
	})
}

// GetIssueTransitions 返回任务可用的状态流转（前端编辑状态下拉）。
func (h *Handler) GetIssueTransitions(c *gin.Context) {
	ts, err := h.jc.GetTransitions(c.Param("key"))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	out := make([]gin.H, 0, len(ts))
	for _, t := range ts {
		out = append(out, gin.H{"id": t.ID, "name": t.Name, "toStatus": t.To.Name})
	}
	c.JSON(http.StatusOK, out)
}

// UpdateIssue 修改任务并反传 JIRA，成功后重拉该任务更新大表并返回最新数据。
func (h *Handler) UpdateIssue(c *gin.Context) {
	key := c.Param("key")
	var body struct {
		Summary     *string `json:"summary"`
		Priority    *string `json:"priority"`
		Assignee    *string `json:"assignee"`
		Duedate     *string `json:"duedate"`
		Description *string `json:"description"`
		Status      *string `json:"status"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	fields := map[string]any{}
	if body.Summary != nil && *body.Summary != "" {
		fields["summary"] = *body.Summary
	}
	if body.Description != nil {
		fields["description"] = *body.Description
	}
	if body.Priority != nil && *body.Priority != "" {
		fields["priority"] = map[string]string{"name": *body.Priority}
	}
	if body.Duedate != nil {
		if *body.Duedate == "" {
			fields["duedate"] = nil // 空串=清除截止日（JIRA 要求 null）
		} else {
			fields["duedate"] = *body.Duedate
		}
	}
	if body.Assignee != nil {
		if *body.Assignee == "" {
			fields["assignee"] = nil // 空串=清除经办人（JIRA 要求 null）
		} else {
			name, err := h.jc.FindUserName(*body.Assignee)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "经办人解析失败：" + err.Error()})
				return
			}
			fields["assignee"] = map[string]string{"name": name}
		}
	}
	if len(fields) > 0 {
		if err := h.jc.UpdateFields(key, fields); err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
	}
	if body.Status != nil && *body.Status != "" {
		ts, err := h.jc.GetTransitions(key)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		var tid string
		for _, t := range ts {
			if t.Name == *body.Status || t.To.Name == *body.Status {
				tid = t.ID
				break
			}
		}
		if tid == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "状态「" + *body.Status + "」不在当前可用流转中"})
			return
		}
		if err := h.jc.ApplyTransition(key, tid); err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
	}

	// 重拉该任务最新数据，更新大表并返回
	issues, err := h.jc.IssuesByKeys([]string{key})
	if err != nil || len(issues) == 0 {
		c.JSON(http.StatusOK, gin.H{"ok": true, "issue": nil, "message": "JIRA 已更新；快照稍后随同步刷新"})
		return
	}
	i := issues[0]
	docs := []store.IssueDoc{{
		Key: i.Key, Project: i.Project, Summary: i.Summary, Type: i.Type, Status: i.Status,
		StatusCategory: i.StatusCategory, Priority: i.Priority, Assignee: i.Assignee, Reporter: i.Reporter,
		Duedate: i.Duedate, DeliveryDate: i.DeliveryDate, ParentKey: i.ParentKey, EpicKey: i.EpicKey, SprintID: i.SprintID, System: i.System, Version: i.Version,
		Raw: i.RawMap(),
	}}
	if err := h.st.UpsertIssues(context.Background(), docs); err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": true, "message": "JIRA 已更新；快照刷新失败：" + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true,
		"issue": gin.H{
			"key": i.Key, "project": i.Project, "summary": i.Summary, "type": i.Type,
			"status": i.Status, "statusCategory": i.StatusCategory, "priority": i.Priority,
			"assignee": i.Assignee, "reporter": i.Reporter, "duedate": i.Duedate,
			"deliveryDate": i.DeliveryDate, "parentKey": i.ParentKey,
			"epicKey": i.EpicKey, "sprintId": i.SprintID, "system": i.System, "version": i.Version,
		},
	})
}

// CreateIssue 按 JIRA 字段要求创建任务，成功后写快照并自动关注。
func (h *Handler) CreateIssue(c *gin.Context) {
	var body struct {
		Project      string `json:"project"`
		Type         string `json:"type"`
		Summary      string `json:"summary"`
		Assignee     string `json:"assignee"`
		Priority     string `json:"priority"`
		Duedate      string `json:"duedate"`
		DeliveryDate string `json:"deliveryDate"`
		EpicKey      string `json:"epicKey"`
		System       string `json:"system"`
		Description  string `json:"description"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.Project == "" {
		body.Project = "SDCDIGI"
	}
	if body.Type == "" {
		body.Type = "任务"
	}
	if strings.TrimSpace(body.Summary) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "标题必填"})
		return
	}
	fields := map[string]any{
		"project":   map[string]string{"key": body.Project},
		"issuetype": map[string]string{"name": body.Type},
		"summary":   strings.TrimSpace(body.Summary),
	}
	if body.Assignee != "" {
		name, err := h.jc.FindUserName(body.Assignee)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "经办人解析失败：" + err.Error()})
			return
		}
		fields["assignee"] = map[string]string{"name": name}
	}
	if body.Priority != "" {
		fields["priority"] = map[string]string{"name": body.Priority}
	}
	if body.Duedate != "" {
		fields["duedate"] = body.Duedate
	}
	if body.Description != "" {
		fields["description"] = body.Description
	}
	if body.EpicKey != "" {
		fields["customfield_10107"] = body.EpicKey
	}
	if body.DeliveryDate != "" {
		fields["customfield_10300"] = body.DeliveryDate
	}
	if body.System != "" {
		fields["customfield_10348"] = map[string]string{"value": body.System}
	}
	key, err := h.jc.CreateIssue(fields)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	ctx := context.Background()
	message := ""
	if err := h.st.SetFocus(ctx, key, "新增任务自动关注"); err != nil {
		message = "；自动关注失败：" + err.Error()
	}
	if issues, err := h.jc.IssuesByKeys([]string{key}); err == nil && len(issues) > 0 {
		i := issues[0]
		_ = h.st.UpsertIssues(ctx, []store.IssueDoc{{
			Key: i.Key, Project: i.Project, Summary: i.Summary, Type: i.Type, Status: i.Status,
			StatusCategory: i.StatusCategory, Priority: i.Priority, Assignee: i.Assignee, Reporter: i.Reporter,
			Duedate: i.Duedate, DeliveryDate: i.DeliveryDate, ParentKey: i.ParentKey, EpicKey: i.EpicKey,
			SprintID: i.SprintID, System: i.System, Version: i.Version, Raw: i.RawMap(),
		}})
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "key": key, "message": "JIRA 已创建并自动关注" + message})
}

// GetRelatedConfig 返回「与我相关」配置；未配置时返回默认（SDCDIGI 需求未就绪）。
func (h *Handler) GetRelatedConfig(c *gin.Context) {
	projects, err := h.st.GetRelatedConfig(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if projects == nil {
		projects = []store.RelatedProject{{Project: "SDCDIGI", Statuses: []string{"需求未就绪"}}}
	}
	c.JSON(http.StatusOK, gin.H{"projects": projects})
}

// PutRelatedConfig 保存「与我相关」配置。
func (h *Handler) PutRelatedConfig(c *gin.Context) {
	var body struct {
		Projects []store.RelatedProject `json:"projects"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.st.SaveRelatedConfig(context.Background(), body.Projects); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "projects": body.Projects})
}

// ListRequirements 返回 SDCDN（数字化&AI需求）项目的全部任务（读大表）。
func (h *Handler) ListRequirements(c *gin.Context) { h.listProjectIssues(c, "SDCDN") }

// ListDigitalProjects 返回 SDCDIGI（数字化项目）项目的全部任务（读大表）。
func (h *Handler) ListDigitalProjects(c *gin.Context) { h.listProjectIssues(c, "SDCDIGI") }

// ListMeetings 会议列表。
func (h *Handler) ListMeetings(c *gin.Context) {
	ms, err := h.st.ListMeetings(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, ms)
}

// CreateMeeting 新建会议。
func (h *Handler) CreateMeeting(c *gin.Context) {
	var m store.Meeting
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if m.Title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "会议主题必填"})
		return
	}
	if err := h.st.CreateMeeting(context.Background(), &m); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, m)
}

// GetMeeting 会议详情。
func (h *Handler) GetMeeting(c *gin.Context) {
	m, err := h.st.GetMeeting(context.Background(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if m == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "会议不存在"})
		return
	}
	c.JSON(http.StatusOK, m)
}

// UpdateMeeting 更新会议（含纪要）。
func (h *Handler) UpdateMeeting(c *gin.Context) {
	id := c.Param("id")
	old, err := h.st.GetMeeting(context.Background(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if old == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "会议不存在"})
		return
	}
	var m store.Meeting
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	m.ID = id
	if err := h.st.UpdateMeeting(context.Background(), &m); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, m)
}

// DeleteMeeting 删除会议。
func (h *Handler) DeleteMeeting(c *gin.Context) {
	if err := h.st.DeleteMeeting(context.Background(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// GenerateMeetingMinutes 根据会议要点生成结构化纪要（不落库，前端确认后保存）。
func (h *Handler) GenerateMeetingMinutes(c *gin.Context) {
	var body struct {
		Title     string `json:"title"`
		MetAt     string `json:"metAt"`
		Attendees string `json:"attendees"`
		Notes     string `json:"notes"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(body.Notes) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请先填写会议要点"})
		return
	}
	cli := h.aiClientOrRespond(c, "会议纪要")
	if cli == nil {
		return
	}
	minutes, err := cli.MeetingMinutes(context.Background(), body.Title, body.MetAt, body.Attendees, body.Notes)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"minutes": minutes})
}

// ExtractMeetingAI 从会议通知/聊天文本中提取会议信息（不落库，前端确认后保存）。
func (h *Handler) ExtractMeetingAI(c *gin.Context) {
	var body struct {
		Text  string `json:"text"`
		Image string `json:"image"` // data:image/...;base64,... 可空
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(body.Text) == "" && body.Image == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请粘贴会议通知、上传文件或截图"})
		return
	}
	if body.Image != "" {
		if !strings.HasPrefix(body.Image, "data:image/") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "仅支持图片文件"})
			return
		}
		if len(body.Image) > 12<<20 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "图片过大（上限约 8MB），请压缩后重试"})
			return
		}
	}
	cli := h.aiClientOrRespond(c, "会议信息提取")
	if cli == nil {
		return
	}
	draft, err := cli.ExtractMeeting(context.Background(), body.Text, body.Image)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": err.Error()})
		return
	}
	if draft.Title == "" && draft.MetAt == "" && draft.Attendees == "" && draft.Notes == "" {
		c.JSON(http.StatusOK, gin.H{"error": "未能从文本中识别出会议信息，请补充更完整的内容"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "meeting": draft})
}

// ListIssueMeetings 返回关联了某 JIRA 任务的会议列表。
func (h *Handler) ListIssueMeetings(c *gin.Context) {
	ms, err := h.st.MeetingsByIssue(context.Background(), c.Param("key"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, ms)
}

// LinkIssueMeeting 把任务关联到某会议（body: meetingId）。
func (h *Handler) LinkIssueMeeting(c *gin.Context) {
	var body struct {
		MeetingID string `json:"meetingId"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.MeetingID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "meetingId 必填"})
		return
	}
	if err := h.st.LinkMeetingIssue(context.Background(), body.MeetingID, c.Param("key")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// UnlinkIssueMeeting 移除任务与某会议的关联。
func (h *Handler) UnlinkIssueMeeting(c *gin.Context) {
	if err := h.st.UnlinkMeetingIssue(context.Background(), c.Param("id"), c.Param("key")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) RegisterRoutes(r *gin.Engine) {
	r.Use(h.AuthMiddleware())
	r.POST("/api/auth/login", h.Login)
	r.POST("/api/auth/logout", h.Logout)
	r.GET("/api/auth/me", h.AuthMe)
	r.POST("/api/auth/password", h.ChangePassword)
	r.POST("/api/sync", h.Sync)
	r.GET("/api/my-issues", h.ListMyIssues)
	r.GET("/api/requirements", h.ListRequirements)
	r.GET("/api/issues/:key", h.GetIssue)
	r.GET("/api/issues/:key/transitions", h.GetIssueTransitions)
	r.GET("/api/issues/:key/assignees", h.ListAssignableUsers)
	r.GET("/api/issues/:key/meetings", h.ListIssueMeetings)
	r.POST("/api/issues/:key/meetings", h.LinkIssueMeeting)
	r.DELETE("/api/issues/:key/meetings/:id", h.UnlinkIssueMeeting)
	r.GET("/api/jira/priorities", h.ListJiraPriorities)
	r.PUT("/api/issues/:key", h.UpdateIssue)
	r.POST("/api/issues", h.CreateIssue)
	r.GET("/api/digital-projects", h.ListDigitalProjects)
	r.GET("/api/digital-projects/versions", h.ListDigitalProjectVersions)
	r.GET("/api/digital-projects/version-issues", h.ListDigitalProjectVersionIssues)
	r.GET("/api/home/summary", h.HomeSummary)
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
	r.GET("/api/related/config", h.GetRelatedConfig)
	r.PUT("/api/related/config", h.PutRelatedConfig)
	r.GET("/api/projects", h.GetProjectsList)
	r.GET("/api/excluded-projects", h.GetExcludedProjects)
	r.PUT("/api/excluded-projects", h.PutExcludedProjects)
	r.POST("/api/ai/config/test", h.TestAIConfig)
	r.POST("/api/ai/models", h.ListAIModels)
	r.GET("/api/ai/balance", h.AIBalance)
	r.GET("/api/ai/logs", h.AILogs)
	r.GET("/api/ai/pricing", h.AIPricingGet)
	r.PUT("/api/ai/pricing", h.AIPricingSave)
	r.GET("/api/ai/outputs", h.ListAIOutputs)
	r.POST("/api/ai/outputs", h.SaveAIOutput)
	r.DELETE("/api/ai/outputs/:id", h.DeleteAIOutput)
	r.POST("/api/releases", h.PublishRelease)
	r.GET("/api/releases", h.ListReleaseRecords)
	r.POST("/api/sprints/:id/report", h.GenerateReport)
	r.POST("/api/ai/epic-summary", h.EpicAISummary)
	r.POST("/api/ai/risk-analysis/:id", h.RiskAIAnalysis)
	r.GET("/api/meetings", h.ListMeetings)
	r.POST("/api/meetings", h.CreateMeeting)
	r.POST("/api/meetings/generate-minutes", h.GenerateMeetingMinutes)
	r.POST("/api/meetings/extract-ai", h.ExtractMeetingAI)
	r.GET("/api/meetings/:id", h.GetMeeting)
	r.PUT("/api/meetings/:id", h.UpdateMeeting)
	r.DELETE("/api/meetings/:id", h.DeleteMeeting)
	r.GET("/api/ai/overview", h.AIOverview)
	r.POST("/api/ai/accounts", h.CreateAIAccount)
	r.PUT("/api/ai/accounts/:id", h.UpdateAIAccount)
	r.DELETE("/api/ai/accounts/:id", h.DeleteAIAccount)
	r.GET("/api/ai/accounts/:id/password", h.DecryptAIAccountPassword)
	r.POST("/api/ai/people", h.CreateAIPerson)
	r.PUT("/api/ai/people/:id", h.UpdateAIPerson)
	r.DELETE("/api/ai/people/:id", h.DeleteAIPerson)
	r.POST("/api/ai/links", h.CreateAILink)
	r.DELETE("/api/ai/links/:id", h.DeleteAILink)
	r.POST("/api/ai/usages", h.UpsertAIUsage)
	r.DELETE("/api/ai/usages/:id", h.DeleteAIUsage)
	r.GET("/api/ai/admin/status", h.AIAdminStatus)
	r.POST("/api/ai/admin/password", h.SetAIAdminPassword)
	r.POST("/api/ai/admin/unlock", h.UnlockAIAdmin)
	r.GET("/api/users", h.ListUsers)
	r.POST("/api/users", h.CreateUser)
	r.PUT("/api/users/:id", h.UpdateUser)
	r.DELETE("/api/users/:id", h.DeleteUser)
	r.GET("/api/credentials", h.ListCredentials)
	r.POST("/api/credentials", h.CreateCredential)
	r.PUT("/api/credentials/:id", h.UpdateCredential)
	r.DELETE("/api/credentials/:id", h.DeleteCredential)
	r.POST("/api/credentials/:id/decrypt", h.DecryptCredentialPassword)
	r.POST("/api/credentials/:id/attachments", h.UploadCredentialAttachment)
	r.DELETE("/api/credentials/:id/attachments/:aid", h.DeleteCredentialAttachment)
	r.GET("/api/credentials/:id/attachments/:aid/download", h.DownloadCredentialAttachment)
	r.GET("/api/cred-options", h.GetCredOptions)
	r.PUT("/api/cred-options", h.SaveCredOptions)
	r.GET("/api/sine/config", h.GetSINEConfig)
	r.PUT("/api/sine/config", h.PutSINEConfig)
	r.POST("/api/sine/config/test", h.TestSINEConfig)
	r.POST("/api/sine/refresh", h.RefreshSINEStats)
	r.GET("/api/sine/access-stats", h.GetSINEStats)
	r.GET("/api/sine/history", h.GetSINEHistory)
	r.POST("/api/sine/ai-risk", h.SINEAIRisk)
	r.GET("/api/sinedb/config", h.GetSineDBConfig)
	r.PUT("/api/sinedb/config", h.PutSineDBConfig)
	r.GET("/api/sinedb/stats", h.GetSineDBStats)
}
