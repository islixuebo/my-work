# JIRA 个人工作面板 —— 周计划基线核对（设计文档）

- 日期：2026-11-15
- 状态：已确认，待实现
- 作者：CodeBuddy（基于与用户的 brainstorming 对话）

---

## 1. 概述与定位

### 1.1 背景
用户日常使用 JIRA（`idv-jira.tcl.com`）管理研发工作，其中 **SDCDIGI** 项目用于管理「周任务」：每周用一个 JIRA Sprint（敏捷迭代）承载该周的 plans，Sprint 命名形如 `WK26-47`（WK=周，26=2026 年，47=ISO 周数）。

用户需要一个**个人工作面板**，核心诉求是：
- 看清**每周计划**（某周 Sprint 里有哪些任务）；
- 看清**完成情况**（完成率、已完成/未完成清单）；
- 做**基线与核对**：周初锁定一份「计划基线」，之后随时核对，能看出**哪些任务被移走了**（被改派到别的周 / 从计划中剔除），以及周中**新增**了哪些。

### 1.2 范围（本期）
- 项目：仅 **SDCDIGI**（`projectKey=SDCDIGI`，看板 `boardId=543`）。
- 模块：仅**周计划基线核对**。
- **不做**月维度（用户确认：本期只做周，月聚合以后再说）。
- 形态：本地（WSL）运行的**单用户**个人面板，复用用户现有 JIRA 账号/Token。

### 1.3 未来可扩展（"会有很多模块"）
架构需为后续模块预留空间，例如：我的工单清单、冲刺燃尽图、个人效能 KPI、到期/逾期提醒、月维度聚合等。本期只落地周计划基线核对，但后端 API 与数据层按可扩展结构设计。

---

## 2. 技术栈

| 层 | 技术 | 说明 |
|---|---|---|
| 前端 | **Vue 3.5+ Vapor Mode** | 编译期优化、无虚拟 DOM 运行时；Vite 构建 |
| 后端 | **Go** | HTTP 服务（推荐 Gin），封装 JIRA REST 客户端 |
| 数据库 | **MongoDB** | 持久化基线快照 |
| 数据源 | JIRA Server REST API | `/rest/api/2/*` 与 `/rest/agile/1.0/*`，Bearer Token 认证 |

### 2.1 JIRA 字段映射（已实测）
| 含义 | 来源 |
|---|---|
| 周 Sprint | `customfield_10108`（GreenHopper Sprint 对象，含 name/startDate/endDate/state） |
| Epic 归属 | `customfield_10107`（父 Epic 的 issue key） |
| 项目 | `SDCDIGI` |
| 看板 | `543` |
| 状态 | 中文名（`待启动`、`进行中`、`已完成`/`Done`、`Closed` 等） |
| 优先级 | `priority.name`（如 `P2`） |
| 截止日 | `duedate` |
| Sprint 列表 | `GET /rest/agile/1.0/board/543/sprint` |
| Sprint 内 issue | JQL：`project = SDCDIGI AND sprint = <sprintId>` |

> Sprint 命名历史：`WK2612`（旧，无分隔符）、`WK26-47`（新）、`WK26-39~40`（跨周，两周合并）。核对逻辑应按 **sprintId** 比对，不依赖名称解析。

---

## 3. 整体架构

```
┌────────────────┐   HTTP/JSON    ┌──────────────────┐   JIRA REST    ┌────────────────┐
│ Vue Vapor 前端  │ ─────────────▶ │   Go 后端 (Gin)   │ ─────────────▶ │  JIRA Server   │
│ (Vite dev)     │ ◀───────────── │ JIRA 客户端+API   │ ◀───────────── │ idv-jira.tcl   │
└────────────────┘                └────────┬─────────┘                └────────────────┘
                                           │ CRUD / 快照
                                           ▼
                                    ┌──────────────┐
                                    │   MongoDB    │
                                    │  baselines   │
                                    └──────────────┘
```

- 前端**不持有** JIRA 凭证；所有 JIRA 访问经 Go 后端。
- Go 后端凭证读取 `~/.codebuddy/config/jira.json`（复用现有 sdc-jira 配置），亦可用 `.env` 覆盖。

---

## 4. 同步策略（混合）

| 数据 | 来源 | 缓存 |
|---|---|---|
| **当前态**（某 Sprint 现在的 issue 列表） | Go 实时调 JIRA | 内存缓存 5 分钟（降低 JIRA 压力、避免重复请求） |
| **基线 / 历史快照** | 用户周初「生成基线」时落库 | 永久存 MongoDB，可多条 |

理由：基线核对本质就是「过去某刻的快照」与「现在」的对比，因此当前态实时取、基线持久化，二者结合最自然。

---

## 5. MongoDB 数据模型

仅一个核心集合 `baselines`：

```json
{
  "_id": "ObjectId",
  "sprintId": 575,
  "sprintName": "WK26-47",
  "capturedAt": "2026-11-16T08:30:00+08:00",
  "issueCount": 12,
  "issues": [
    {
      "key": "SDCDIGI-1023",
      "summary": "MNT需求UI表头部信息固定",
      "type": "故事",
      "status": "待启动",
      "priority": "P2",
      "assignee": "刘韬SE",
      "duedate": "2026-11-19",
      "epicKey": "SDCDIGI-1020",
      "sprintId": 575
    }
  ]
}
```

- 索引：`{ sprintId: 1, capturedAt: -1 }`，便于取「某 Sprint 最新基线」。
- Sprint 元数据（名称/起止/状态）无需持久化，走后端内存缓存即可。

另设 `focus_tasks` 集合（单用户「重点关注」标记，与基线解耦，跨周持续有效）：

```json
{
  "_id": "ObjectId",
  "key": "SDCDIGI-1023",
  "note": "阻塞项，需每周跟进",
  "createdAt": "2026-11-16T09:00:00+08:00"
}
```

- 索引：`{ key: 1 }`（唯一），便于快速判断某 issue 是否被标记重点关注。
- 标记只存 issue key，不绑定具体 Sprint，因此任务被移到别的周后仍保持「重点关注」。

---

## 6. Go 后端

### 6.1 JIRA 客户端
- 封装：
  - `GET /rest/agile/1.0/board/543/sprint?state=active,future,closed` → 列出所有周 Sprint（内存缓存，按需刷新）。
  - `GET /rest/api/2/search?jql=project=SDCDIGI AND sprint=<id>&maxResults=...` → 该 Sprint 当前 issue（内存缓存 5 分钟）。
  - 字段提取：`key, summary, issuetype.name, status.name, status.statusCategory.key, priority.name, assignee.displayName, duedate, customfield_10107(epicKey), customfield_10108.sprintId`。
- 认证：Bearer Token，从 `~/.codebuddy/config/jira.json` 读取。
- **请求细节**：务必复刻 Python `urllib` 的 header/TLS 行为（`idv-jira` 对 curl 稳定 403，urllib 稳定 200）。详见 §8 风险。

### 6.2 REST API
| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/sprints` | 列出 SDCDIGI 周 Sprint（内存缓存）；每项带 `isCurrent` 标记 |
| GET | `/api/sprints/:id/issues` | 当前态 issue 列表（实时 + 5min 缓存） |
| POST | `/api/sprints/:id/baseline` | 生成基线快照（写入 MongoDB） |
| GET | `/api/sprints/:id/baseline` | 取该 Sprint 最新基线 |
| GET | `/api/sprints/:id/reconcile` | 基线 vs 当前态核对，返回分组结果 |
| GET | `/api/focus` | 列出当前用户标记「重点关注」的 issue key 集合 |
| POST | `/api/focus/:key` | 标记某 issue 为「重点关注」（可带可选 `note`） |
| DELETE | `/api/focus/:key` | 取消「重点关注」标记 |

**当前周 Sprint 判定（`isCurrent`）**：对 `GET /api/sprints` 的每一项计算——优先取 `startDate <= 今天 <= endDate` 的 Sprint；若今天落在 Sprint 间隙，则取「今天之后最近开始的 future Sprint」；再无则取「最近结束的 closed Sprint」。前端据此默认选中该 Sprint。

### 6.3 核对算法（reconcile）
输入：基线 issue 集合 `B`（按 key 建索引，记录当时 sprintId/status）、当前态 issue 集合 `C`（按 key 建索引，含当前 sprintId/status）。

判定「完成」统一用 JIRA 的 `status.statusCategory.key == "done"`（语言无关，避免猜中文状态名如「待启动/已完成」）。

输出分组：
- `completed`：`key ∈ B` 且 `C[key]` 的 statusCategory 为 `done`（基线时未完成、现已完成）。
- `undone`：`key ∈ B` 且 `key ∈ C` 且 statusCategory 仍非 `done`。
- `moved`：`key ∈ B` 且 `key ∈ C` 且 `C[key].sprintId != B[key].sprintId`（被移到别的周）→ 返回 `原 sprintId → 现 sprintId`。
- `added`：`key ∈ C` 且 `key ∉ B`（周中新增）。
- `removed`：`key ∈ B` 且 `key ∉ C`（基线有、当前消失；JIRA 一般不删 issue，多为极端情况，列出即可）。
- `overdue`（逾期，基于**当前态** `C` 实时计算，不限于基线）：`key ∈ C` 且 `duedate < 今天` 且 statusCategory 非 `done`。

同时输出 KPI：
- `total` = 计划总数 = `len(B)`（基线 issue 数）
- `completedCount` = 完成数
- `undoneCount` = 未完成数
- `overdueCount` = 逾期数（来自 `overdue` 分组）
- `movedCount` = 移走数
- `addedCount` = 新增数
- `completionRate` = `completedCount / total`（无基线时为 `null`）

---

## 7. 前端（Vue Vapor Mode）

### 7.1 技术
- Vite + Vue 3.5+（启用 **Vapor Mode** 编译，无运行时虚拟 DOM）。
- 通过 dev server 代理 `/api` 到 Go 后端（或 Go 开 CORS）；本期本地开发用代理。
- 轻量状态管理即可（如 `ref`/`reactive` + 组合式函数封装 API 调用），不引入重型框架。

### 7.2 页面与组件
- `WeekPlanPage`（主页面）：
  - **Sprint 选择器**：下拉 `GET /api/sprints`（显示 `WK26-47` 等 + 起止日期 + 状态）；**默认选中 `isCurrent=true` 的当前周 Sprint**（§6.2 判定逻辑）。
  - **KPI 卡片行**：计划总数 / 完成数 / 未完成数 / 逾期数 / 移走数 / 新增数 / 完成率（逾期数红色高亮，完成率进度条）。
  - **「生成本周基线」按钮**：无基线时高亮提示「请先生成基线」。
  - **核对结果区**：分组列表 `已完成` / `未完成` / `移走(原周→现周)` / `新增` / `逾期`；每条 issue 的 key 渲染为可点击链接 `<base_url>/browse/<key>`（base_url 取自配置或前端常量 `https://idv-jira.tcl.com`）。
  - **计划清单**：按 Epic（`epicKey`）或状态分组，显示截止日、优先级；同样 key 可点击跳 JIRA。
  - **重点关注标记**：每条 issue 行带「★ 重点关注」开关（调用 `POST/DELETE /api/focus/:key`）；被标记的 issue 在列表中显示 ★ 标识并默认置顶/独立「重点关注」区块；`GET /api/focus` 拉取当前标记集合用于初始化高亮。标记跨周持续，任务被移走后仍保留。
- 交互流程：进入页面默认加载当前周 →（首次）点「生成基线」→ 自动 `reconcile` 展示对比 → 随时刷新看漂移 → 对重点风险任务点 ★ 标记持续跟进。

---

## 8. 关键风险与验证

### 8.1 JIRA 403（必须第一时间验证）
已知 `idv-jira.tcl.com` 在 **curl/subprocess 下稳定 403**，而 **Python urllib 直连稳定 200**。Go 的 `net/http` 行为更接近 urllib，理论上可用，但**不能假设**。
- **验证动作**：实现最小 Go 请求（带 `Authorization: Bearer <token>` + `Accept: application/json`）打到 `/rest/api/2/myself`，确认返回 200。
- **若仍 403**，回退方案（二选一）：
  1. Go 后端通过 `os/exec` 调用已有的 `jira_query.py`（已验证可用）获取 JSON；
  2. 精确复刻 urllib 的请求细节（header 顺序、TLS、HTTP 版本）。

### 8.2 其他
- 无基线时 `reconcile` 返回明确提示，前端引导先生成基线。
- Sprint 内 0 issue、JIRA 不可达（后端 502）、Token 失效（401 提示更新配置）均需前端友好报错。

---

## 9. 本地运行与项目结构

### 9.1 项目结构（建议）
```
my-amin/
├── docs/superpowers/specs/        # 本文档
├── server/                        # Go 后端
│   ├── cmd/server/main.go
│   ├── internal/jira/             # JIRA 客户端
│   ├── internal/store/            # MongoDB 访问（baselines）
│   ├── internal/api/              # REST 路由与 handler
│   └── go.mod
└── web/                           # Vue Vapor 前端
    ├── index.html
    ├── vite.config.ts             # 代理 /api → Go
    ├── src/
    │   ├── App.vue
    │   ├── api/client.ts          # 封装 /api 调用
    │   └── components/WeekPlanPage.vue
    └── package.json
```

### 9.2 运行
- MongoDB：本地 `mongod` 或 `docker run -d -p 27017:27017 mongo:7`。
- Go：`cd server && go run ./cmd/server`（默认 `:8081`，读 JIRA 配置）。
- 前端：`cd web && npm install && npm run dev`（Vite 默认 `:5173`，代理 `/api` 到 `:8081`）。
- 浏览器打开 `http://localhost:5173` 使用面板。

---

## 10. 验收标准
1. 面板能列出 SDCDIGI 全部周 Sprint，并可选择（如 `WK26-47`）；**进入页面默认选中当前周 Sprint**（`isCurrent`）。
2. 点「生成基线」后，MongoDB `baselines` 出现一条该 Sprint 的快照。
3. 修改/移动该 Sprint 内若干 issue 后，点「核对」能正确分类：已完成 / 未完成 / 移走（显示原周→现周）/ 新增 / 逾期。
4. **KPI 卡片**展示：计划总数 / 完成数 / 未完成数 / 逾期数 / 移走数 / 新增数 / 完成率，且与分组一致；每条 issue key 可点击跳转 JIRA。
5. 对任意 issue 点「★ 重点关注」后，`focus_tasks` 写入该 key；刷新后标记仍在（跨周保留），列表置顶/高亮显示。
6. Go `net/http` 调 JIRA 验证通过（或已落地回退方案）。
