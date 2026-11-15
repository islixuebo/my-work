# 设计：DeepSeek AI 接入（配置打底 + 周报生成）

- 日期：2026-11-15
- 状态：已确认
- 关联：在 `2026-11-15-jira-weekly-baseline-design.md`（周计划面板）基础上增量

## 1. 目标与范围

为 JIRA 周计划面板接入 DeepSeek，分两部分：

1. **配置打底**：在「设置」页配置 DeepSeek 的 API 地址、API Key、模型，支持连通测试；配置持久化到 MongoDB，API Key 脱敏展示。
2. **周报生成**：在周计划页点「生成周报」，把当前 Sprint 的核对结果（已完成/未完成/移走/新增/逾期）发给 DeepSeek，生成「本周进展 / 风险与问题 / 下周计划」三段式中文周报，前端展示并可复制。

**本期不做**：其他 AI 能力（风险分析、问答）、周报导出 Word/PDF、流式输出、多厂商切换。YAGNI。

## 2. 架构与数据流

```
[设置页] PUT /api/ai/config ──► MongoDB app_config (_id=deepseek)
                                     │
[周计划页] POST /api/ai/weekly-report {sprintId}
        │                            │ 读配置(base/key/model)
        ├─ 复用 reconcile: baseline vs current ──► 结构化 issue 数据
        │                            │ 组装 prompt
        │                            ▼
        │                 DeepSeek POST {base}/v1/chat/completions
        │                            │ 返回周报文本
        ◄────────────────────────────┘ {report, sprintName, model}
```

- 后端新包 `internal/ai`：DeepSeek 客户端 + 周报 prompt 组装。
- 配置读库现用现构造客户端（配置改动即时生效，无需热更新/共享 client 状态）。
- 连通测试与周报生成共用同一客户端的 `chat()`，仅 prompt 与 maxTokens 不同。

## 3. 数据模型

MongoDB `app_config` 新增一条记录 `_id=deepseek`（与现有 `_id=jira` 共存于同一集合）：

```json
{
  "_id": "deepseek",
  "baseUrl": "https://api.deepseek.com",
  "apiKey": "sk-xxxxxxxx",
  "model": "deepseek-chat",
  "updatedAt": "2026-11-15T10:00:00+08:00"
}
```

- 默认值：`baseUrl=https://api.deepseek.com`、`model=deepseek-chat`（用户通常只需填 Key）。
- baseUrl 标准化：去掉尾部 `/`；若未以 `/v1` 结尾则补 `/v1`（兼容官方根地址与 OpenAI 格式中转，避免重复 `/v1`）。
- API Key 明文仅存本地 MongoDB；所有对外 API 返回脱敏值（复用 `config.MaskPAT` 规则：前3后3，中间 `***`）；留空表示保留原值。

## 4. REST API（4 个）

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | `/api/ai/config` | - | `{baseUrl, model, apiKeyMasked, configured}` |
| PUT | `/api/ai/config` | `{baseUrl?, apiKey?, model?}` | `{ok, baseUrl, model, apiKeyMasked, configured}` |
| POST | `/api/ai/config/test` | `{baseUrl?, apiKey?, model?}`（空则回退已存配置） | `{ok, reply?, error?}` |
| POST | `/api/ai/weekly-report` | `{sprintId}` | `{report, sprintName, model}` 或 `{error}` |

- `config/test`：临时构造 client，发一句 `请只回复 ok`（max_tokens=16），返回模型回复以证明账户与模型名均有效。
- `weekly-report`：
  1. 取该 Sprint 最新基线；无基线返回 `{error:"no_baseline"}`。
  2. 复用 `sprintIssuesCached` 取当前态，调用 `reconcile.Reconcile` 得分组结果。
  3. 组装 prompt（见 §5），读 AI 配置构造 client 调用 DeepSeek。
  4. 未配置 Key 返回 `{error:"not_configured"}`；上游错误返回 `{error: ...}`。
- HTTP 超时 60s（生成较慢，区别于 JIRA 客户端的 30s）。

## 5. 周报 Prompt

- System：`你是一位研发团队的周报助手。根据用户提供的 JIRA 周计划核对数据，生成结构化中文周报。只输出周报正文，不要解释。`
- User：注入 Sprint 名称 + 以下结构化数据（每条含 key、标题、截止日；移走项标注 `原周→现周`）：
  - 计划总数 / 完成数 / 未完成 / 逾期 / 移走 / 新增 / 完成率
  - 已完成列表、未完成列表、逾期列表、移走列表、新增列表
- 明确要求输出三段：`## 本周进展`、`## 风险与问题`、`## 下周计划`；无数据的分组写「无」；语气客观简洁。
- prompt 只含 issue 数据，绝不含 PAT / API Key。

## 6. 前端改动

- `types.ts`：新增 `AIConfig`、`TestAIResult`、`ReportResult`。
- `api/client.ts`：新增 `getAIConfig/updateAIConfig/testAIConfig/generateReport`。
- `ConfigPage.vue`：在 JIRA 配置卡片下方加「DeepSeek AI 配置」卡片：API 地址 / API Key（密码框）/ 模型名 + 「测试连接」「保存」，展示脱敏 Key；与 JIRA 配置各自独立的消息提示。
- `WeekPlanPage.vue`：工具栏加「生成周报」按钮（有基线时可用）；下方加周报展示区（`<pre>` 纯文本 + 「复制」按钮），生成中显示 loading，错误内联提示。

## 7. 错误处理与测试

- 上游 HTTP 非 2xx / 错误 JSON / 空 choices 均转成可读 error，不 panic。
- `internal/ai/client_test.go` 用 `httptest` 模拟 DeepSeek 端点，覆盖：
  1. 连通测试成功（返回 reply）；
  2. 401 错误；
  3. 周报请求体包含正确 model 与三段式指令；
  4. 非 2xx 与错误 JSON（error 字段）。
- 真实连通验证需用户提供 Key 后在设置页点「测试连接」——不假设有 Key。

## 8. 验收标准

1. 设置页可填写并保存 DeepSeek 地址/Key/模型；`GET /api/ai/config` 只返回脱敏 Key。
2. Key 留空保存后仍保留原值；「测试连接」返回模型回复。
3. 周计划页点「生成周报」能返回三段式中文周报并可复制；无基线/未配置 Key 时给出明确提示。
4. `go build ./...`、`go test ./...`、前端 `npm run build` 均通过。
