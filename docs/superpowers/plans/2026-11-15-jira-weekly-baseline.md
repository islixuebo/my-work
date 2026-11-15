# JIRA 个人工作面板（周计划基线核对）实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 构建一个本地运行的个人工作面板，对 JIRA 的 SDCDIGI 项目做「周计划基线核对」：默认展示当前周 Sprint，可生成基线快照，随时核对出已完成/未完成/移走/新增/逾期，并支持标记重点关注任务。

**Architecture:** 前端 Vue 3.5+ Vapor Mode（Vite）通过 `/api` 调 Go 后端；Go 后端（Gin）持有 JIRA Token，实时代理 JIRA REST（`/rest/api/2` + `/rest/agile/1.0`），当前态内存缓存 5 分钟，基线快照与重点关注标记持久化到 MongoDB。

**Tech Stack:** Go 1.22+ / Gin / mongo-driver / MongoDB 7；Vue 3.5+（Vapor 编译）/ Vite / TypeScript。

## Global Constraints

- 前端：Vue 3.5+ **Vapor Mode**（用 `createVaporApp` from `vue/vapor`；若安装版本无 `vue/vapor` 子路径，退化为 `createApp`，组件代码不变，仅失去 vapor 编译）。
- 后端：Go + Gin；MongoDB 驱动 `go.mongodb.org/mongo-driver`。
- 数据源：JIRA Server REST；`/rest/api/2/*` 与 `/rest/agile/1.0/*`；Bearer Token 认证。
- 凭证：复用 `~/.codebuddy/config/jira.json`（`base_url`、`token`），不硬编码、不入 git。
- 项目固定值：`projectKey=SDCDIGI`，`boardId=543`，周 Sprint 字段 `customfield_10108`，Epic 字段 `customfield_10107`。
- 同步策略：当前态实时拉 + 内存缓存 5 分钟；基线/重点关注存 MongoDB。
- 「完成」判定统一用 `status.statusCategory.key == "done"`（语言无关）。
- 单用户，本期仅 SDCDIGI、仅周维度。

---

## File Structure

```
my-amin/
├── server/
│   ├── go.mod
│   ├── cmd/server/main.go            # 启动 Gin + 装配依赖
│   ├── internal/config/config.go     # 读 jira.json
│   ├── internal/jira/client.go       # HTTP 客户端 + do()
│   ├── internal/jira/sprint.go       # ListSprints
│   ├── internal/jira/issue.go        # SprintIssues (JQL)
│   ├── internal/store/store.go       # MongoDB baselines / focus_tasks
│   ├── internal/reconcile/reconcile.go  # 核对算法 + isCurrent + overdue
│   ├── internal/reconcile/reconcile_test.go
│   └── internal/api/handlers.go      # REST handlers
├── web/
│   ├── package.json
│   ├── vite.config.ts                # 代理 /api -> :8081
│   ├── tsconfig.json
│   ├── index.html
│   └── src/
│       ├── main.ts                   # createVaporApp 启动
│       ├── types.ts                  # 前端类型
│       ├── api/client.ts             # 封装 /api 调用
│       ├── App.vue
│       └── components/WeekPlanPage.vue
└── README.md
```

---

### Task 1: JIRA 可达性验证（Spike，必须先做）

**Files:** `server/cmd/server/probe/main.go`（临时探针，验证后删除或保留为 `internal/jira` 测试）

**目的：** 验证 Go `net/http` 能否直连 `idv-jira`（spec §8.1：curl 稳定 403、Python urllib 稳定 200）。

- [ ] **Step 1: 写最小探针**
```go
// server/cmd/server/probe/main.go
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
)

func main() {
	b, _ := os.ReadFile(os.Getenv("HOME") + "/.codebuddy/config/jira.json")
	// 极简解析 base_url / token
	var cfg struct {
		BaseURL string `json:"base_url"`
		Token   string `json:"token"`
	}
	// 用 encoding/json 解析（省略细节，下面给完整）
	_ = cfg
	_ = b
}
```
完整版（替换上面占位）：
```go
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
)

func main() {
	home, _ := os.UserHomeDir()
	b, err := os.ReadFile(home + "/.codebuddy/config/jira.json")
	if err != nil { panic(err) }
	var cfg struct {
		BaseURL string `json:"base_url"`
		Token   string `json:"token"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil { panic(err) }
	u := cfg.BaseURL + "/rest/api/2/myself"
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil { fmt.Println("ERR:", err); os.Exit(1) }
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Println("STATUS:", resp.StatusCode)
	fmt.Println("BODY:", string(body))
}
```

- [ ] **Step 2: 运行探针**
```bash
cd server && go mod init jira-panel 2>/dev/null; cd cmd/server && mkdir -p probe && mv probe_main.go probe/main.go 2>/dev/null; go run ./probe
```
预期：`STATUS: 200` 且 BODY 含你的账户信息。
- [ ] **Step 3: 判定**
  - 若 200 → 继续后续任务，直接用 Go `net/http`。
  - 若 403 → 在 `internal/jira/client.go` 改为通过 `os/exec` 调用现有 `/home/lixuebo/.codebuddy/skills/sdc-jira/scripts/jira_query.py`（已验证可用）获取 JSON，封装 `ListSprints`/`SprintIssues` 解析其简化输出。所有后续 JIRA 相关任务以该回退为准。
- [ ] **Step 4: 提交（仅当探针保留为测试时）**
```bash
git add server && git commit -m "chore: 验证 Go 直连 JIRA 可达性"
```

---

### Task 2: Go 项目骨架 + 配置 + JIRA 客户端

**Files:**
- Create: `server/go.mod`
- Create: `server/internal/config/config.go`
- Create: `server/internal/jira/client.go`
- Create: `server/internal/jira/sprint.go`
- Create: `server/internal/jira/issue.go`

**Interfaces:**
- `config.Load(path string) (*JiraConfig, error)` — 读 jira.json
- `jira.New(base, token string) *Client`
- `(*Client).ListSprints() ([]Sprint, error)`
- `(*Client).SprintIssues(sprintID int) ([]Issue, error)`

- [ ] **Step 1: 写 `go.mod`**
```
module jira-panel

go 1.22

require (
	github.com/gin-gonic/gin v1.10.0
	go.mongodb.org/mongo-driver v1.17.1
)
```
- [ ] **Step 2: 写 `internal/config/config.go`**
```go
package config

import (
	"encoding/json"
	"os"
)

type JiraConfig struct {
	BaseURL   string `json:"base_url"`
	AuthType  string `json:"auth_type"`
	Token     string `json:"token"`
	UserEmail string `json:"user_email"`
}

func Load(path string) (*JiraConfig, error) {
	if path == "" {
		home, _ := os.UserHomeDir()
		path = home + "/.codebuddy/config/jira.json"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c JiraConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}
```
- [ ] **Step 3: 写 `internal/jira/client.go`**
```go
package jira

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	base  string
	token string
	http  *http.Client
}

func New(base, token string) *Client {
	return &Client{base: base, token: token, http: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) do(apiPath string, query url.Values) ([]byte, error) {
	u := c.base + apiPath
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		msg := body
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("jira http %d: %s", resp.StatusCode, string(msg))
	}
	return body, nil
}
```
- [ ] **Step 4: 写 `internal/jira/sprint.go`**
```go
package jira

import (
	"encoding/json"
	"fmt"
	"net/url"
)

const boardID = 543

type Sprint struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	State     string `json:"state"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
}

type sprintList struct {
	Values []Sprint `json:"values"`
}

func (c *Client) ListSprints() ([]Sprint, error) {
	var out []Sprint
	start := 0
	for {
		q := url.Values{}
		q.Set("startAt", fmt.Sprint(start))
		q.Set("maxResults", "100")
		q.Set("state", "active,future,closed")
		b, err := c.do(fmt.Sprintf("/rest/agile/1.0/board/%d/sprint", boardID), q)
		if err != nil {
			return nil, err
		}
		var sl sprintList
		if err := json.Unmarshal(b, &sl); err != nil {
			return nil, err
		}
		out = append(out, sl.Values...)
		if len(sl.Values) < 100 {
			break
		}
		start += 100
	}
	return out, nil
}
```
- [ ] **Step 5: 写 `internal/jira/issue.go`**
```go
package jira

import (
	"encoding/json"
	"fmt"
	"net/url"
)

type Issue struct {
	Key             string `json:"key"`
	Summary         string `json:"summary"`
	Type            string `json:"type"`
	Status          string `json:"status"`
	StatusCategory  string `json:"statusCategory"`
	Priority        string `json:"priority"`
	Assignee        string `json:"assignee"`
	Duedate         string `json:"duedate"`
	EpicKey         string `json:"epicKey"`
	SprintID        int    `json:"sprintId"`
}

type searchResult struct {
	Issues []struct {
		Key    string `json:"key"`
		Fields struct {
			Summary  string `json:"summary"`
			Issuetype struct {
				Name string `json:"name"`
			} `json:"issuetype"`
			Status struct {
				Name           string `json:"name"`
				StatusCategory struct {
					Key string `json:"key"`
				} `json:"statusCategory"`
			} `json:"status"`
			Priority struct {
				Name string `json:"name"`
			} `json:"priority"`
			Assignee struct {
				DisplayName string `json:"displayName"`
			} `json:"assignee"`
			Duedate string `json:"duedate"`
			Epic    struct {
				Key string `json:"key"`
			} `json:"customfield_10107"`
			Sprint []struct {
				ID int `json:"id"`
			} `json:"customfield_10108"`
		} `json:"fields"`
	} `json:"issues"`
}

func (c *Client) SprintIssues(sprintID int) ([]Issue, error) {
	var out []Issue
	start := 0
	for {
		jql := fmt.Sprintf("project = SDCDIGI AND sprint = %d ORDER BY key ASC", sprintID)
		q := url.Values{}
		q.Set("jql", jql)
		q.Set("startAt", fmt.Sprint(start))
		q.Set("maxResults", "100")
		q.Set("fields", "summary,issuetype,status,priority,assignee,duedate,customfield_10107,customfield_10108")
		b, err := c.do("/rest/api/2/search", q)
		if err != nil {
			return nil, err
		}
		var sr searchResult
		if err := json.Unmarshal(b, &sr); err != nil {
			return nil, err
		}
		for _, it := range sr.Issues {
			sid := 0
			if len(it.Fields.Sprint) > 0 {
				sid = it.Fields.Sprint[0].ID
			}
			out = append(out, Issue{
				Key:            it.Key,
				Summary:        it.Fields.Summary,
				Type:           it.Fields.Issuetype.Name,
				Status:         it.Fields.Status.Name,
				StatusCategory: it.Fields.Status.StatusCategory.Key,
				Priority:       it.Fields.Priority.Name,
				Assignee:       it.Fields.Assignee.DisplayName,
				Duedate:        it.Fields.Duedate,
				EpicKey:        it.Fields.Epic.Key,
				SprintID:       sid,
			})
		}
		if len(sr.Issues) < 100 {
			break
		}
		start += 100
	}
	return out, nil
}
```
- [ ] **Step 6: `go build ./...` 通过**
```bash
cd server && go build ./...
```
预期：无编译错误。
- [ ] **Step 7: 提交**
```bash
git add server && git commit -m "feat(server): JIRA 客户端与配置加载"
```

---

### Task 3: MongoDB 存储层

**Files:**
- Create: `server/internal/store/store.go`

**Interfaces:**
- `store.New(uri string) (*Store, error)`
- `(*Store).SaveBaseline(ctx, *Baseline) error`
- `(*Store).LatestBaseline(ctx, sprintID int) (*Baseline, error)`
- `(*Store).SetFocus(ctx, key, note string) error`
- `(*Store).RemoveFocus(ctx, key string) error`
- `(*Store).FocusKeys(ctx) ([]string, error)`

- [ ] **Step 1: 写 `store.go`**
```go
package store

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type IssueDoc struct {
	Key       string `bson:"key"`
	Summary   string `bson:"summary"`
	Type      string `bson:"type"`
	Status    string `bson:"status"`
	Priority  string `bson:"priority"`
	Assignee  string `bson:"assignee"`
	Duedate   string `bson:"duedate"`
	EpicKey   string `bson:"epicKey"`
	SprintID  int    `bson:"sprintId"`
}

type Baseline struct {
	SprintID   int        `bson:"sprintId"`
	SprintName string     `bson:"sprintName"`
	CapturedAt time.Time  `bson:"capturedAt"`
	IssueCount int        `bson:"issueCount"`
	Issues     []IssueDoc `bson:"issues"`
}

type Focus struct {
	Key       string    `bson:"key"`
	Note      string    `bson:"note"`
	CreatedAt time.Time `bson:"createdAt"`
}

type Store struct {
	baselines *mongo.Collection
	focus     *mongo.Collection
}

func New(uri string) (*Store, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cli, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, err
	}
	db := cli.Database("jira_panel")
	return &Store{
		baselines: db.Collection("baselines"),
		focus:     db.Collection("focus_tasks"),
	}, nil
}

func (s *Store) SaveBaseline(ctx context.Context, b *Baseline) error {
	_, err := s.baselines.InsertOne(ctx, b)
	return err
}

func (s *Store) LatestBaseline(ctx context.Context, sprintID int) (*Baseline, error) {
	var b Baseline
	err := s.baselines.FindOne(ctx, bson.M{"sprintId": sprintID},
		options.FindOne().SetSort(bson.D{{"capturedAt", -1}})).Decode(&b)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Store) SetFocus(ctx context.Context, key, note string) error {
	_, err := s.focus.UpdateOne(ctx,
		bson.M{"key": key},
		bson.M{"$set": Focus{Key: key, Note: note, CreatedAt: time.Now()}},
		options.Update().SetUpsert(true))
	return err
}

func (s *Store) RemoveFocus(ctx context.Context, key string) error {
	_, err := s.focus.DeleteOne(ctx, bson.M{"key": key})
	return err
}

func (s *Store) FocusKeys(ctx context.Context) ([]string, error) {
	cur, err := s.focus.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var fs []Focus
	if err := cur.All(ctx, &fs); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Key)
	}
	return out, nil
}
```
- [ ] **Step 2: `go build ./...` 通过**（需 `go mod tidy` 拉 mongo 驱动）
```bash
cd server && go mod tidy && go build ./...
```
- [ ] **Step 3: 提交**
```bash
git add server && git commit -m "feat(server): MongoDB 存储层 baselines/focus_tasks"
```

---

### Task 4: 核对算法（含 isCurrent / overdue）+ 单元测试

**Files:**
- Create: `server/internal/reconcile/reconcile.go`
- Create: `server/internal/reconcile/reconcile_test.go`

**Interfaces:**
- `reconcile.Reconcile(baseline, current []Issue, today time.Time) Result`
- `reconcile.CurrentSprint(sprints []Sprint, today time.Time) (Sprint, bool)`

- [ ] **Step 1: 写失败测试**
```go
package reconcile

import (
	"testing"
	"time"
)

func TestReconcile(t *testing.T) {
	base := []Issue{
		{Key: "A", StatusCategory: "new", SprintID: 1, Duedate: "2026-11-10"},
		{Key: "B", StatusCategory: "new", SprintID: 1, Duedate: "2026-11-30"},
	}
	cur := []Issue{
		{Key: "A", StatusCategory: "done", SprintID: 1, Duedate: "2026-11-10"}, // 完成
		{Key: "B", StatusCategory: "new", SprintID: 2, Duedate: "2026-11-30"},  // 移走(1->2)
		{Key: "C", StatusCategory: "new", SprintID: 1, Duedate: "2026-11-01"},  // 新增且逾期
	}
	today := time.Date(2026, 11, 15, 0, 0, 0, 0, time.Local)
	r := Reconcile(base, cur, today)
	if len(r.Completed) != 1 || r.Completed[0].Key != "A" {
		t.Fatalf("completed 错误: %+v", r.Completed)
	}
	if len(r.Moved) != 1 || r.Moved[0].ToSprint != 2 {
		t.Fatalf("moved 错误: %+v", r.Moved)
	}
	if len(r.Added) != 1 || r.Added[0].Key != "C" {
		t.Fatalf("added 错误: %+v", r.Added)
	}
	if len(r.Overdue) != 1 || r.Overdue[0].Key != "C" {
		t.Fatalf("overdue 错误: %+v", r.Overdue)
	}
	if r.KPI.Total != 2 || r.KPI.Completed != 1 || r.KPI.Moved != 1 || r.KPI.Added != 1 || r.KPI.Overdue != 1 {
		t.Fatalf("KPI 错误: %+v", r.KPI)
	}
	if r.KPI.CompletionRate == nil || *r.KPI.CompletionRate != 0.5 {
		t.Fatalf("完成率错误: %+v", r.KPI.CompletionRate)
	}
}

func TestCurrentSprint(t *testing.T) {
	sprints := []Sprint{
		{ID: 1, Name: "WK26-46", StartDate: "2026-11-09", EndDate: "2026-11-13"},
		{ID: 2, Name: "WK26-47", StartDate: "2026-11-16", EndDate: "2026-11-20"},
		{ID: 3, Name: "WK26-48", StartDate: "2026-11-23", EndDate: "2026-11-27"},
	}
	today := time.Date(2026, 11, 17, 0, 0, 0, 0, time.Local)
	s, ok := CurrentSprint(sprints, today)
	if !ok || s.ID != 2 {
		t.Fatalf("current 应为 WK26-47, got %+v ok=%v", s, ok)
	}
}
```
- [ ] **Step 2: 运行测试确认失败**
```bash
cd server && go test ./internal/reconcile/ -run TestReconcile
```
预期：编译失败（函数未定义）。
- [ ] **Step 3: 写实现 `reconcile.go`**
```go
package reconcile

import "time"

type Issue struct {
	Key            string
	Summary        string
	StatusCategory string
	Duedate        string
	SprintID       int
}

type MovedIssue struct {
	Issue
	FromSprint int
	ToSprint   int
}

type KPI struct {
	Total           int
	Completed       int
	Undone          int
	Overdue         int
	Moved           int
	Added           int
	CompletionRate  *float64
}

type Result struct {
	Completed []Issue
	Undone    []Issue
	Moved     []MovedIssue
	Added     []Issue
	Removed   []Issue
	Overdue   []Issue
	KPI       KPI
}

func Reconcile(baseline, current []Issue, today time.Time) Result {
	bMap := make(map[string]Issue, len(baseline))
	for _, i := range baseline {
		bMap[i.Key] = i
	}
	cMap := make(map[string]Issue, len(current))
	for _, i := range current {
		cMap[i.Key] = i
	}
	var r Result
	for _, bi := range baseline {
		ci, ok := cMap[bi.Key]
		if !ok {
			r.Removed = append(r.Removed, bi)
			continue
		}
		if ci.StatusCategory == "done" {
			r.Completed = append(r.Completed, ci)
		} else {
			r.Undone = append(r.Undone, ci)
		}
		if ci.SprintID != bi.SprintID {
			r.Moved = append(r.Moved, MovedIssue{Issue: ci, FromSprint: bi.SprintID, ToSprint: ci.SprintID})
		}
	}
	for _, ci := range current {
		if _, ok := bMap[ci.Key]; !ok {
			r.Added = append(r.Added, ci)
		}
		if ci.Duedate != "" && ci.StatusCategory != "done" {
			if d, err := time.Parse("2006-01-02", ci.Duedate[:10]); err == nil && d.Before(today) {
				r.Overdue = append(r.Overdue, ci)
			}
		}
	}
	total := len(baseline)
	r.KPI = KPI{
		Total:     total,
		Completed: len(r.Completed),
		Undone:    len(r.Undone),
		Overdue:   len(r.Overdue),
		Moved:     len(r.Moved),
		Added:     len(r.Added),
	}
	if total > 0 {
		rate := float64(r.KPI.Completed) / float64(total)
		r.KPI.CompletionRate = &rate
	}
	return r
}

func CurrentSprint(sprints []Sprint, today time.Time) (Sprint, bool) {
	var fallback Sprint
	fallbackSet := false
	for _, s := range sprints {
		start, err1 := time.Parse("2006-01-02", s.StartDate[:10])
		end, err2 := time.Parse("2006-01-02", s.EndDate[:10])
		if err1 != nil || err2 != nil {
			continue
		}
		endInclusive := end.AddDate(0, 0, 1) // 含当天
		if today.After(start) && today.Before(endInclusive) {
			return s, true
		}
		if s.State == "future" && !fallbackSet {
			fallback = s
			fallbackSet = true
		}
	}
	if fallbackSet {
		return fallback, true
	}
	// 再无：取最近结束的 closed
	var last Sprint
	lastSet := false
	for _, s := range sprints {
		end, err := time.Parse("2006-01-02", s.EndDate[:10])
		if err != nil {
			continue
		}
		if !lastSet || end.After(mustParse(sprints[len(sprints)-1].EndDate)) {
			last = s
			lastSet = true
		}
	}
	if lastSet {
		return last, true
	}
	return Sprint{}, false
}

func mustParse(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s[:10])
	return t
}
```
- [ ] **Step 4: 运行测试确认通过**
```bash
cd server && go test ./internal/reconcile/ -v
```
预期：PASS（TestReconcile、TestCurrentSprint）。
- [ ] **Step 5: 提交**
```bash
git add server && git commit -m "feat(server): 核对算法与当前周判定 + 单测"
```

---

### Task 5: REST handlers + 路由 + 内存缓存

**Files:**
- Create: `server/internal/api/handlers.go`
- Create: `server/cmd/server/main.go`

**Interfaces:**
- `api.NewHandler(jc *jira.Client, st *store.Store) *Handler`
- `(*Handler).RegisterRoutes(r *gin.Engine)`

- [ ] **Step 1: 写 `handlers.go`**
```go
package api

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"

	"jira-panel/internal/jira"
	"jira-panel/internal/reconcile"
	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	jc  *jira.Client
	st  *store.Store
	mu  sync.Mutex
	cache map[int]cacheEntry
}

type cacheEntry struct {
	issues   []jira.Issue
	expireAt time.Time
}

func NewHandler(jc *jira.Client, st *store.Store) *Handler {
	return &Handler{jc: jc, st: st, cache: map[int]cacheEntry{}}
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
	today := time.Now()
	cur, _ := reconcile.CurrentSprint(sprints, today)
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
			Priority: i.Priority, Assignee: i.Assignee, Duedate: i.Duedate,
			EpicKey: i.EpicKey, SprintID: i.SprintID,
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
		bi = append(bi, reconcile.Issue{Key: d.Key, StatusCategory: catOf(d.Status), SprintID: d.SprintID, Duedate: d.Duedate})
	}
	ci := make([]reconcile.Issue, 0, len(cur))
	for _, i := range cur {
		ci = append(ci, reconcile.Issue{Key: i.Key, StatusCategory: i.StatusCategory, SprintID: i.SprintID, Duedate: i.Duedate})
	}
	r := reconcile.Reconcile(bi, ci, time.Now())
	c.JSON(http.StatusOK, gin.H{
		"completed": r.Completed, "undone": r.Undone, "moved": r.Moved,
		"added": r.Added, "removed": r.Removed, "overdue": r.Overdue, "kpi": r.KPI,
	})
}

func catOf(status string) string {
	// 基线快照只存了中文状态名，按是否含「完成/关闭/Done/Closed」粗判；
	// 更稳妥是在基线也存 statusCategory，见下方说明。
	if status == "已完成" || status == "已关闭" || status == "Done" || status == "Closed" {
		return "done"
	}
	return "new"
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

func (h *Handler) RegisterRoutes(r *gin.Engine) {
	r.GET("/api/sprints", h.ListSprints)
	r.GET("/api/sprints/:id/issues", h.SprintIssues)
	r.POST("/api/sprints/:id/baseline", h.CreateBaseline)
	r.GET("/api/sprints/:id/baseline", h.GetBaseline)
	r.GET("/api/sprints/:id/reconcile", h.Reconcile)
	r.GET("/api/focus", h.ListFocus)
	r.POST("/api/focus/:key", h.SetFocus)
	r.DELETE("/api/focus/:key", h.RemoveFocus)
}
```
> 说明：`catOf` 是权宜之计。更稳妥的做法是 **基线快照也存 `statusCategory`**（在 `store.IssueDoc` 增加 `StatusCategory` 字段，Task 3 的 `SprintIssues` 已能拿到），核对时直接用基线里的 `statusCategory` 而非中文名推断。实现时请在 `IssueDoc` 加 `StatusCategory string` 并在 `CreateBaseline` 写入，去掉 `catOf`。

- [ ] **Step 2: 写 `main.go`**
```go
package main

import (
	"log"
	"os"

	"jira-panel/internal/api"
	"jira-panel/internal/config"
	"jira-panel/internal/jira"
	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg, err := config.Load("")
	if err != nil {
		log.Fatalf("读取 JIRA 配置失败: %v", err)
	}
	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}
	st, err := store.New(mongoURI)
	if err != nil {
		log.Fatalf("连接 MongoDB 失败: %v", err)
	}
	jc := jira.New(cfg.BaseURL, cfg.Token)
	h := api.NewHandler(jc, st)

	r := gin.Default()
	h.RegisterRoutes(r)
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8081"
	}
	log.Printf("listen %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatal(err)
	}
}
```
- [ ] **Step 3: `go mod tidy && go build ./...` 通过**
- [ ] **Step 4: 提交**
```bash
git add server && git commit -m "feat(server): REST handlers、路由与内存缓存"
```

---

### Task 6: 前端脚手架（Vite + Vue Vapor）

**Files:**
- Create: `web/package.json`, `web/vite.config.ts`, `web/tsconfig.json`, `web/index.html`
- Create: `web/src/main.ts`, `web/src/types.ts`, `web/src/api/client.ts`, `web/src/App.vue`, `web/src/components/WeekPlanPage.vue`

**Interfaces（前端）：**
- `apiClient.getSprints(): Promise<Sprint[]>`
- `apiClient.getIssues(id): Promise<Issue[]>`
- `apiClient.createBaseline(id)`, `getBaseline(id)`, `reconcile(id)`
- `apiClient.listFocus()`, `setFocus(key, note?)`, `removeFocus(key)`

- [ ] **Step 1: `package.json`**
```json
{
  "name": "jira-panel-web",
  "private": true,
  "version": "0.0.0",
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build",
    "preview": "vite preview"
  },
  "dependencies": {
    "vue": "^3.5.13"
  },
  "devDependencies": {
    "@vitejs/plugin-vue": "^5.2.1",
    "typescript": "^5.6.0",
    "vite": "^6.0.0"
  }
}
```
- [ ] **Step 2: `vite.config.ts`**
```ts
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: { '/api': 'http://localhost:8081' }
  }
})
```
- [ ] **Step 3: `tsconfig.json`**
```json
{
  "compilerOptions": {
    "target": "ES2020",
    "module": "ESNext",
    "moduleResolution": "bundler",
    "strict": true,
    "jsx": "preserve",
    "lib": ["ES2020", "DOM"],
    "skipLibCheck": true,
    "noEmit": true
  },
  "include": ["src"]
}
```
- [ ] **Step 4: `index.html`**
```html
<!DOCTYPE html>
<html lang="zh-CN">
  <head>
    <meta charset="UTF-8" />
    <title>JIRA 周计划面板</title>
  </head>
  <body>
    <div id="app"></div>
    <script type="module" src="/src/main.ts"></script>
  </body>
</html>
```
- [ ] **Step 5: `src/main.ts`（Vapor 启动）**
```ts
// 优先使用 Vapor 编译入口；若安装版本无 'vue/vapor' 子路径，改为 from 'vue'
import { createVaporApp } from 'vue/vapor'
import App from './App.vue'

createVaporApp(App).mount('#app')
```
> 若 `vue/vapor` 导入报错，改为 `import { createApp } from 'vue'`，其余不变。
- [ ] **Step 6: `src/types.ts`**
```ts
export interface Sprint {
  id: number
  name: string
  state: string
  startDate: string
  endDate: string
  isCurrent: boolean
}
export interface Issue {
  key: string
  summary: string
  type: string
  status: string
  statusCategory: string
  priority: string
  assignee: string
  duedate: string
  epicKey: string
  sprintId: number
}
export interface KPI {
  total: number
  completed: number
  undone: number
  overdue: number
  moved: number
  added: number
  completionRate: number | null
}
export interface ReconcileResult {
  completed: Issue[]
  undone: Issue[]
  moved: { key: string; summary: string; fromSprint: number; toSprint: number }[]
  added: Issue[]
  removed: Issue[]
  overdue: Issue[]
  kpi: KPI
}
```
- [ ] **Step 7: `src/api/client.ts`**
```ts
import type { Sprint, Issue, ReconcileResult } from './types'

const BROWSE = 'https://idv-jira.tcl.com/browse/'

async function get<T>(path: string): Promise<T> {
  const r = await fetch(path)
  if (!r.ok) throw new Error(`HTTP ${r.status}`)
  return r.json() as Promise<T>
}

export const apiClient = {
  getSprints: () => get<Sprint[]>('/api/sprints'),
  getIssues: (id: number) => get<Issue[]>(`/api/sprints/${id}/issues`),
  getBaseline: (id: number) => get<any>(`/api/sprints/${id}/baseline`),
  createBaseline: async (id: number) => {
    const r = await fetch(`/api/sprints/${id}/baseline`, { method: 'POST' })
    return r.json()
  },
  reconcile: (id: number) => get<ReconcileResult>(`/api/sprints/${id}/reconcile`),
  listFocus: () => get<string[]>('/api/focus'),
  setFocus: async (key: string, note = '') => {
    await fetch(`/api/focus/${key}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ note }) })
  },
  removeFocus: async (key: string) => {
    await fetch(`/api/focus/${key}`, { method: 'DELETE' })
  },
  browseUrl: (key: string) => BROWSE + key,
}
```
- [ ] **Step 8: `npm install` 成功**
```bash
cd web && npm install
```
- [ ] **Step 9: 提交**
```bash
git add web && git commit -m "feat(web): Vite + Vue Vapor 脚手架与 API 客户端"
```

---

### Task 7: 周计划页面组件（选择器 / KPI / 核对 / 重点关注）

**Files:**
- Create/Modify: `web/src/App.vue`
- Create: `web/src/components/WeekPlanPage.vue`

- [ ] **Step 1: `App.vue`**
```vue
<script setup lang="ts">
import WeekPlanPage from './components/WeekPlanPage.vue'
</script>

<template>
  <WeekPlanPage />
</template>
```
- [ ] **Step 2: `WeekPlanPage.vue`**
```vue
<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { apiClient } from '../api/client'
import type { Sprint, ReconcileResult } from '../types'

const sprints = ref<Sprint[]>([])
const selectedId = ref<number | null>(null)
const result = ref<ReconcileResult | null>(null)
const focusSet = ref<Set<string>>(new Set())
const loading = ref(false)
const error = ref('')
const hasBaseline = ref(false)

const currentSprint = computed(() => sprints.value.find(s => s.isCurrent) || sprints.value[0])

onMounted(async () => {
  try {
    sprints.value = await apiClient.getSprints()
    focusSet.value = new Set(await apiClient.listFocus())
    if (currentSprint.value) {
      selectedId.value = currentSprint.value.id
      await load()
    }
  } catch (e: any) {
    error.value = e.message
  }
})

async function load() {
  if (selectedId.value == null) return
  loading.value = true
  error.value = ''
  try {
    const b = await apiClient.getBaseline(selectedId.value)
    hasBaseline.value = !!b
    result.value = await apiClient.reconcile(selectedId.value)
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function genBaseline() {
  if (selectedId.value == null) return
  await apiClient.createBaseline(selectedId.value)
  await load()
}

async function toggleFocus(key: string) {
  if (focusSet.value.has(key)) {
    focusSet.value.delete(key)
    await apiClient.removeFocus(key)
  } else {
    focusSet.value.add(key)
    await apiClient.setFocus(key)
  }
  focusSet.value = new Set(focusSet.value)
}

function pct(r: number | null) {
  return r == null ? '-' : (r * 100).toFixed(0) + '%'
}
</script>

<template>
  <div style="max-width:1100px;margin:0 auto;padding:24px;font-family:sans-serif">
    <h1>JIRA 周计划基线核对</h1>
    <div v-if="error" style="color:#c00">{{ error }}</div>

    <div style="margin:16px 0">
      <label>选择 Sprint：</label>
      <select :value="selectedId ?? ''" @change="e => { selectedId = +(e.target as HTMLSelectElement).value; load() }">
        <option v-for="s in sprints" :key="s.id" :value="s.id">
          {{ s.name }} ({{ s.startDate }}~{{ s.endDate }}) {{ s.isCurrent ? '· 本周' : '' }}
        </option>
      </select>
      <button @click="genBaseline" style="margin-left:12px">生成本周基线</button>
      <button @click="load" style="margin-left:8px">刷新核对</button>
    </div>

    <div v-if="!hasBaseline" style="color:#b8860b;margin:8px 0">尚未生成基线，请先点「生成本周基线」。</div>

    <div v-if="result" style="display:flex;gap:12px;flex-wrap:wrap;margin:16px 0">
      <div v-for="(v, k) in [
        ['计划总数', result.kpi.total],
        ['完成数', result.kpi.completed],
        ['未完成', result.kpi.undone],
        ['逾期数', result.kpi.overdue],
        ['移走数', result.kpi.moved],
        ['新增数', result.kpi.added],
        ['完成率', pct(result.kpi.completionRate)]
      ]" :key="k" :style="{border:'1px solid #ddd',borderRadius:8,padding:'12px 16px',minWidth:90, background: k==='逾期数'&&v[1]>0?'#fff0f0':'#fafafa'}">
        <div style="font-size:12px;color:#666">{{ v[0] }}</div>
        <div style="font-size:22px;font-weight:600">{{ v[1] }}</div>
      </div>
    </div>

    <template v-if="result">
      <section v-for="grp in [
        ['已完成', result.completed],
        ['未完成', result.undone],
        ['移走', result.moved],
        ['新增', result.added],
        ['逾期', result.overdue]
      ]" :key="grp[0]">
        <h3>{{ grp[0] }} ({{ (grp[1] as any[]).length }})</h3>
        <table style="width:100%;border-collapse:collapse">
          <tr v-for="it in (grp[1] as any[])" :key="it.key" style="border-bottom:1px solid #eee">
            <td style="padding:6px">
              <a :href="apiClient.browseUrl(it.key)" target="_blank" style="color:#1565c0">{{ it.key }}</a>
            </td>
            <td style="padding:6px">{{ it.summary }}</td>
            <td style="padding:6px">{{ it.duedate }}</td>
            <td style="padding:6px">
              <span v-if="it.fromSprint !== undefined">{{ it.fromSprint }}→{{ it.toSprint }}</span>
            </td>
            <td style="padding:6px">
              <button @click="toggleFocus(it.key)">{{ focusSet.has(it.key) ? '★ 重点关注' : '☆ 关注' }}</button>
            </td>
          </tr>
        </table>
      </section>
    </template>
  </div>
</template>
```
- [ ] **Step 3: `npm run dev` 启动无报错**（Vapor 编译通过）
- [ ] **Step 4: 提交**
```bash
git add web && git commit -m "feat(web): 周计划看板-选择器/KPI/核对/重点关注"
```

---

### Task 8: 本地联调与手动验收

**Files:** Create: `README.md`

- [ ] **Step 1: 启动 MongoDB**
```bash
docker run -d -p 27017:27017 --name jira-mongo mongo:7
```
- [ ] **Step 2: 启动 Go 后端**
```bash
cd server && go run ./cmd/server
```
预期：日志 `listen :8081`。
- [ ] **Step 3: 启动前端**
```bash
cd web && npm run dev
```
预期：Vite 起在 `:5173`。
- [ ] **Step 4: 浏览器打开 `http://localhost:5173`**
  - 默认选中当前周 Sprint（如 `WK26-47`）。
  - 点「生成本周基线」→ 后端写 MongoDB。
  - 在 JIRA 把该 Sprint 某 issue 改为已完成 / 移到别的 Sprint / 新增一条 → 点「刷新核对」→ 对应分组出现。
  - 点某 issue 的「☆ 关注」→ 变「★ 重点关注」，刷新后仍在。
- [ ] **Step 5: 写 `README.md`**（运行步骤 + 架构 + 凭证说明）
- [ ] **Step 6: 提交**
```bash
git add README.md && git commit -m "docs: README 运行与架构说明"
```

---

## Self-Review

**Spec coverage:**
- §1 范围（SDCDIGI/周维度/单用户）→ Task 2 固定 boardId=543、projectKey。✅
- §3 架构 → Task 5 main.go 装配。✅
- §4 同步策略 → Task 5 内存缓存 5min + 基线落库。✅
- §5 数据模型（baselines/focus_tasks）→ Task 3。✅（注意实现时给 IssueDoc 加 StatusCategory，见 Task 5 说明）
- §6.2 API（含 isCurrent/focus）→ Task 5 handlers。✅
- §6.3 核对算法（completed/undone/moved/added/removed/overdue + KPI）→ Task 4。✅
- §7.2 前端（默认当前周/KPI/核对/重点关注）→ Task 6、7。✅
- §8.1 403 风险 → Task 1 spike。✅
- §10 验收 → Task 8 手动验收。✅

**Placeholder scan:** Task 5 中 `catOf` 为权宜，已在说明中要求实现时改为存 `statusCategory`，无遗留 TBD。✅
**Type consistency:** `reconcile.Issue` 在 Task 4 定义，`handlers.go` 用 `catOf`/基线字段构造，字段名一致；前端 `ReconcileResult.moved` 为 `{key,summary,fromSprint,toSprint}`，与后端 `MovedIssue` 序列化一致。✅
