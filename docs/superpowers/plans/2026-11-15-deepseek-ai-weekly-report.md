# 实现计划：DeepSeek AI 接入（配置打底 + 周报生成）

对应设计：`docs/superpowers/specs/2026-11-15-deepseek-ai-weekly-report-design.md`

**Goal:** 在周计划面板接入 DeepSeek：设置页可配置地址/Key/模型并测试连接；周计划页一键把核对结果生成三段式中文周报并可复制。

**Architecture:** 后端新增 `internal/ai` 包（OpenAI 兼容 chat 客户端 + 周报 prompt），config 由 `app_config` 的 `_id=deepseek` 记录持有，复用现有 Handler/reconcile；前端在 ConfigPage/WeekPlanPage 增量加 UI。

**Tech Stack:** Go net/http（60s 超时）/ Gin / mongo-driver；Vue 3 + TypeScript。

## Global Constraints
- baseUrl 标准化去尾 `/` 且补 `/v1`（若缺失）；端点 `{base}/chat/completions`。
- API Key 明文仅存本地 MongoDB，对外一律脱敏（`config.MaskPAT`），留空保留原值。
- 周报复用 `sprintIssuesCached` + `reconcile.Reconcile`，prompt 不含任何凭证。
- 「完成」判定沿用 `statusCategory=done`；本次不加流式/导出/多厂商。
- 环境：Go 在 `~/.local/go/bin/go`（命令前 `export PATH="$HOME/.local/go/bin:$PATH"`）；Node v24；MongoDB 无法在本环境启动（Docker 需 sudo 密码、无 mongod）——持久化链路靠代码审查 + 单测，AI 逻辑靠 httptest 验证。

---

### Task 1: 存储层加 AIConfig
**Files:** Modify `server/internal/store/store.go`
- 新增类型 `AIConfig { BaseURL, APIKey, Model string; UpdatedAt time.Time }`（bson tag `baseUrl/apiKey/model/updatedAt`）。
- `Store` 无需新集合字段，复用 `app_config`（`jiraConfig` collection 即可，按 `_id` 区分）。
- 新增方法 `GetAIConfig(ctx) (*AIConfig, error)`（FindOne `_id=deepseek`，`ErrNoDocuments`→nil,nil）、`SaveAIConfig(ctx, *AIConfig) error`（UpdateOne `_id=deepseek` + `$set` + upsert，设 UpdatedAt）。
- 验证：`go build ./...`。

### Task 2: `internal/ai` 包 + 单测（TDD）
**Files:** Create `server/internal/ai/client.go`、`server/internal/ai/report.go`、`server/internal/ai/client_test.go`
- `client.go`：
  - `type Client struct{ baseURL, apiKey, model string; http *http.Client }`
  - `New(baseURL, apiKey, model string) *Client`：base 标准化，timeout 60s。
  - `normalizeBase(base string) string`：TrimRight `/`；无 `/v1` 后缀则补。
  - `type Message struct{ Role, Content string }`
  - `chat(ctx, msgs []Message, maxTokens int) (string, error)`：POST JSON `{model, messages, max_tokens, stream:false}`，Header `Authorization: Bearer <key>` + `Content-Type`，解析 `choices[0].message.content`；非 2xx / error 字段 / 空 choices → 可读 error。
  - `Test(ctx) (reply string, err error)`：`chat(ctx, [{user, 请只回复 ok}], 16)`。
  - `Complete(ctx, prompt string) (string, error)`：`chat(ctx, [{system, 周报助手指令}, {user, prompt}], 0)`（遵循 spec §5）。
- `report.go`：`BuildReportPrompt(sprintName string, r reconcile.Result) string`，按 spec §5 拼三段指令 + 分组数据（含关键字段、移走标注、完成率）。依赖 `reconcile` 包（单向）。
- `client_test.go`：httptest 覆盖 spec §7 四场景。
- 验证：`go test ./internal/ai/...` 通过。

### Task 3: handlers 加 4 个 AI 接口
**Files:** Modify `server/internal/api/handlers.go`
- import 加 `"jira-panel/internal/ai"`。
- `aiConfigFrom(store, body)` 辅助：合并提交值与已存配置（空值回退），填默认 base/model。
- `GetAICfg / PutAICfg / TestAICfg / GenerateReport` 四个 handler：
  - GenerateReport：读 AI 配置→未配置 Key 报 `not_configured`；取基线→无基线报 `no_baseline`；构造 bi/ci（同 Reconcile）→ `reconcile.Reconcile` → `ai.BuildReportPrompt` → `ai.New(...).Complete` → 返回 `{report, sprintName, model}`。sprintName 从 sprints 列表查。
  - 错误统一 200 + `{error}` 或 400/500，前端按 error 分支处理。
- `RegisterRoutes` 增加 4 条路由。
- 验证：`go build ./... && go test ./...`。

### Task 4: 后端提交
```bash
git add server docs/superpowers && git commit -m "feat: DeepSeek AI 接入-配置API+周报生成(含httptest单测)"
```

### Task 5: 前端类型 + API
**Files:** Modify `web/src/types.ts`、`web/src/api/client.ts`
- types 加 `AIConfig {baseUrl, model, apiKeyMasked, configured}`、`TestAIResult {ok, reply?, error?}`、`ReportResult {report?, sprintName?, model?, error?}`。
- client 加 `getAIConfig/updateAIConfig/testAIConfig/generateReport`。

### Task 6: 设置页加 DeepSeek 配置卡片
**Files:** Modify `web/src/components/ConfigPage.vue`
- script：加 `aiForm={baseUrl,apiKey,model}`、`aiMasked`、`aiConfigured`、`aiMsg/aiMsgType`、`aiBusy`；`onMounted` 拉 `getAIConfig`；`testAI/saveAI` 两个函数（保存后清空 Key 输入、刷新状态）。
- template：JIRA 卡片下加 `<hr>` + DeepSeek 卡片（地址/Key/模型 + 测试/保存 + 独立消息）。

### Task 7: 周计划页加「生成周报」
**Files:** Modify `web/src/components/WeekPlanPage.vue`
- script：加 `report=ref('')`、`reportBusy`、`reportMsg`、`reportModel`；`genReport()` 调 `generateReport(selectedId)`，处理 no_baseline/not_configured/其他 error。
- template：工具栏加「生成周报」按钮（`:disabled="!hasBaseline || reportBusy"`）；展示区 `<pre>` 周报 + 「复制」按钮（`navigator.clipboard.writeText`）。

### Task 8: 前端构建 + 提交
```bash
cd web && npm run build
git add web && git commit -m "feat(web): DeepSeek配置卡片+一键生成周报(可复制)"
```

### Task 9: 验收
- `go build ./... && go test ./...`、`npm run build` 通过。
- 用 httptest 结果确认客户端协议正确；真实连通/周报需用户填 Key 后在页面验证（本环境无 Key、无 Mongo 端到端）。

---

## Self-Review
- Spec coverage: §3 数据模型→Task1；§4 API→Task3；§5 Prompt→Task2 report.go；§6 前端→Task5-7；§7 测试→Task2；§8 验收→Task9。✅
- Placeholder scan: 无 TBD。✅
- Type consistency: 前端类型与后端返回字段一致（baseUrl/model/apiKeyMasked/configured、report/sprintName/model/error）。✅
