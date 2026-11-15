# 个人工作台 — 功能设计文档

- 日期：2026-11-16
- 状态：当前系统全量功能设计（已实现功能的权威说明）
- 前身：2026-11-15-jira-weekly-baseline-design.md（周计划基线核对）、2026-11-15-deepseek-ai-weekly-report-design.md（AI 接入）

## 1. 系统定位

本地运行的**个人工作台**，面向 JIRA `SDCDIGI` 项目，核心是「周计划基线核对」：周初锁定计划快照，周内随时核出已完成 / 未完成 / 移走 / 新增 / 逾期，辅以重点关注、任务总览、数字化项目视图与 DeepSeek AI 周报。单用户、仅 SDCDIGI、周维度。

**全局设计原则：一张任务大表 + 功能引用**
所有 JIRA 任务统一存于 MongoDB `issue_cache`（每 key 一文档，全字段），其余功能（周列表、核对、基线、首页、数字化项目、重点关注详情）全部直接引用该表，不再各自实时请求 JIRA。数据新鲜度由统一的增量同步保证（见 §4）。

## 2. 技术栈

- 前端：Vue 3.5 + Vite + TypeScript（目标 Vapor Mode，因官方工具链未稳定暂用 `createApp`，组件兼容 Vapor）
- 后端：Go 1.23 + Gin + mongo-driver
- 数据库：MongoDB（podman rootless 容器 `jira-mongo`，mongo:9.0，端口 27017，无认证）
- 数据源：JIRA Server REST（`/rest/api/2`、`/rest/agile/1.0`，Bearer PAT）
- AI：DeepSeek（OpenAI 兼容 `/v1/chat/completions`、`/v1/models`）

## 3. 界面与菜单

```
顶部头部：个人工作台 | 右侧当前 JIRA 地址
左侧菜单：
  首页
  项目管理 ▾          ← 可展开/收起的分组头，不承载页面
    ├ 周计划           ← 核对页
    └ 数字化项目        ← Epic 分组视图
  配置管理
```

| 页面 | 内容 |
|---|---|
| **首页** | 当前周信息（年-月-日（周几））；本周 KPI 卡片（计划/完成/未完成/逾期/完成率，无基线时提示去生成）；★ 重点关注任务列表（实时详情来自大表，含状态/截止日/逾期标红/所属 Sprint/取消关注） |
| **周计划** | Sprint 下拉（原始 ISO 时间格式化为 年-月-日（周几），默认当前周）；生成基线 / 刷新核对 / 生成周报；KPI 卡片；本周进展 AI 周报展示+复制；★ 重点关注；核对分组表（已完成/未完成/移走(原周→现周)/新增/逾期） |
| **数字化项目** | 当前周全部任务，按 Epic（customfield_10107）分组；过滤栏：任务类型 / 状态 / 只看关注 / Key+标题搜索 + 清除；组内表格含 Key（跳 JIRA）/标题/类型/状态/截止日/★ 关注；无 Epic 归入「未关联数字化项目」 |
| **配置管理** | JIRA 地址/PAT/浏览链接前缀 + 测试连接；DeepSeek 地址/API Key/模型（datalist 自动拉取官方 `/v1/models` 列表，保留手动输入）+ 测试连接；凭证脱敏、留空保留原值、保存即时生效 |

## 4. 核心机制

### 4.1 任务大表与增量同步（中枢）

- **存储**：`issue_cache` 集合，每任务一文档，`_id=key`，字段含 summary/type/status/statusCategory/priority/assignee/duedate/epicKey/sprintId。
- **同步入口**：`POST /api/sync`，前端每次页面 load 前自动调用（失败降级用快照）。
- **首次全量**：同步水位为空时 JQL `project = SDCDIGI ORDER BY key ASC`，全量分页拉取（实测 885 条）逐条 upsert。
- **后续增量**：JQL `project = SDCDIGI AND updated >= "<上次同步-60s>"`，只拉变更任务 upsert（实测每次 12 条）。回退 60s 防边界漏单，重叠幂等。
- **水位**：`app_config` 的 `_id=issue_sync`，记录 `lastSyncedAt`；生成基线前强制同步一次。
- **任务移走**：sprintId 随增量 upsert 更新，任务自动从旧 Sprint 视图消失，无需删除逻辑。
- **消费方**：周任务列表、核对、基线生成、首页 KPI、重点关注详情全部读 `issue_cache`，不再实时请求 JIRA；Sprint 列表（agile 端点）仍实时获取。

### 4.2 基线核对

- 基线：`POST /api/sprints/:id/baseline` 先强制同步，再从大表取该 Sprint 任务落 `baselines` 快照（存 statusCategory）。
- 核对：`GET /api/sprints/:id/reconcile` = 基线 vs 大表当前态。
  - 完成：`statusCategory == "done"`（语言无关）；逾期：due < 今天且未完成
  - 移走：同一 key 的 sprintId 变化；新增/移除：基线/当前集合差
  - KPI：总数/完成/未完成/逾期/移走/新增/完成率
- 返回 JSON 全小写字段（`key/total/completionRate` 等），空分组返回 `[]` 而非 `null`。

### 4.3 AI 周报

- 入口：周计划页「生成周报」（需先有基线且已配 DeepSeek Key）。
- 数据流：取核对结果 → 组装 prompt（KPI + 各组任务 key/标题/截止日，移走标注 原周→现周，不含凭证）→ DeepSeek `/v1/chat/completions` → 三段式中文周报（本周进展 / 风险与问题 / 下周计划）→ 纯文本展示+复制。
- baseUrl 标准化：去尾 `/`，无 `/v1` 则补；兼容官方与 OpenAI 格式中转。模型列表从官方 `/v1/models` 拉取供下拉选择。
- 模型默认值 `deepseek-chat`；实测官方当前可用模型 `deepseek-flash`、`deepseek-v4-pro`（以官方列表为准）。

## 5. 数据模型（MongoDB `jira_panel`）

| 集合 | 内容 |
|---|---|
| `issue_cache` | **任务大表**（§4.1），每 key 一文档，全字段 |
| `baselines` | 基线快照：`{sprintId, sprintName, capturedAt, issueCount, issues[]}` |
| `focus_tasks` | 重点关注：`{key, note, createdAt}`，key 唯一 |
| `app_config` | `_id=jira`（JIRA 地址/PAT/浏览前缀）、`_id=deepseek`（地址/Key/模型）、`_id=issue_sync`（同步水位） |

凭证：PAT / API Key 明文仅存本地 MongoDB，所有 API 返回脱敏值（保留前3后3），留空表示保留原值，不入 git。

## 6. REST API（18 个）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/sync` | 增量同步任务大表（首次全量） |
| GET | `/api/home/summary` | 首页总览（当前周 KPI + 关注任务详情） |
| GET | `/api/sprints` | Sprint 列表（当前周判定） |
| GET | `/api/sprints/:id/issues` | Sprint 任务（读大表） |
| POST/GET | `/api/sprints/:id/baseline` | 生成/读取基线 |
| GET | `/api/sprints/:id/reconcile` | 核对结果 |
| GET/POST/DELETE | `/api/focus` , `/api/focus/:key` | 重点关注 |
| GET/PUT/POST | `/api/config` , `/api/config/test` | JIRA 配置（PAT 脱敏/测试） |
| GET/PUT/POST | `/api/ai/config` , `/api/ai/config/test` | DeepSeek 配置（Key 脱敏/测试） |
| POST | `/api/ai/models` | 从官方拉取模型列表 |
| POST | `/api/sprints/:id/report` | 生成 AI 周报 |

## 7. 错误处理与边界

- MongoDB 不可用时 2s 快速降级（server-selection 超时），不阻塞启动；配置类接口返回 500 不挂起。
- JIRA 网络：依赖 Windows 企业准入路由；WSL 内到内网 IP 的 TCP 可能不通（DNS 正常、公网正常），表现为接口 502/30s 超时；大表快照功能不受影响。
- 「完成」统一用 statusCategory；日期比较归一化到 UTC 日历日，避免时区偏移误判。
- 无基线 / 未配置 Key 时前端给出明确提示，不报错阻塞。

## 8. 验证状态与遗留

**已验证**：Go build/test（含 reconcile/ai httptest 单测）、前端 vue-tsc+vite build、真实 JIRA 联调（Sprint/当前周/29 issue 字段）、MongoDB 端到端（配置保存/基线 29 条/核对/首页/885 条全量+12 条增量同步）、模型列表真实拉取。

**遗留**：
- DeepSeek 真实周报生成待在页面填 Key 后验证（本环境不假设有 Key）。
- Vue Vapor Mode 未启用（工具链未稳定），main.ts 留升级点。
- MongoDB 容器无数据卷挂载，删除容器会丢数据；建议后续加 `-v ~/mongo-data:/data/db`。
- WSL 内网路由问题：WSL 未继承 Windows 企业网关 `10.5.139.244` 的 /32 路由，需重连准入后 `wsl --shutdown` 或 sudo 加策略路由。
