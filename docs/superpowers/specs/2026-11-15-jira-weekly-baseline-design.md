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
- 模块：**周计划基线核对** + **配置管理**（在面板内配置 JIRA 地址与 PAT）。
- **不做**月维度（用户确认：本期只做周，月聚合以后再说）。
- 形态：本地（WSL）运行的**单用户**个人面板。

### 1.3 未来可扩展（"会有很多模块"）
架构需为后续模块预留空间，例如：我的工单清单、冲刺燃尽图、个人效能 KPI、到期/逾期提醒、月维度聚合等。本期只落地周计划基线核对与配置管理，但后端 API 与数据层按可扩展结构设计。

---

## 2. 技术栈

| 层 | 技术 | 说明 |
|---|---|---|
| 前端 | **Vue 3.5+ Vapor Mode** | 编译期优化、无虚拟 DOM 运行时；Vite 构建 |
| 后端 | **Go** | HTTP 服务（推荐 Gin），封装 JIRA REST 客户端 |
| 数据库 | **MongoDB** | 持久化基线快照、重点关注标记、应用配置（JIRA 地址/PAT） |
| 数据源 | JIRA Server REST API | `/rest/api/2/*` 与 `/rest/agile/1.0/*`，Bearer Token（PAT）认证 |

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
                                           │ CRUD / 快照 / 配置
                                           ▼
                                    ┌────────────────────┐
                                    │     MongoDB         │
                                    │ baselines / focus / │
                                    │ app_config          │
                                    └────────────────────┘
```

- 前端提供「配置管理」页面设置 JIRA 地址与 PAT；PAT 只在保存时提交给后端，读取时脱敏返回，前端不长期持有完整 PAT。
- 所有 JIRA 访问经 Go 后端；后端用配置管理模块持有的地址/PAT 构造客户端。
- 配置优先从 MongoDB `app_config` 读取；首次为空时用 `~/.codebuddy/config/jira.json` 作为种子初始化（兼容现有环境）。
- 配置变更即时生效（热更新 JIRA 客户端），无需重启后端。

---

## 4. 同步策略（混合）

| 数据 | 来源 | 缓存 |
|---|---|---|
| **当前态**（某 Sprint 现在的 issue 列表） | Go 实时调 JIRA | 内存缓存 5 分钟（降低 JIRA 压力、避免重复请求） |
| **基线 / 历史快照** | 用户周初「生成基线」时落库 | 永久存 MongoDB，可多条 |
| **应用配置**（JIRA 地址/PAT） | 用户在配置页设置 | 存 MongoDB `app_config`，内存持有并支持热更新 |

理由：基线核对本质就是「过去某刻的快照」与「现在」的对比，因此当前态实时取、基线持久化，二者结合最自然。配置属低频写、高频读，存库 + 内存缓存 + 热更新最合适。

---

## 5. MongoDB 数据模型

核心集合 `baselines`：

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
      "statusCategory": "new",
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
- `issues[].statusCategory` 保存 JIRA 的 `status.statusCategory.key`（语言无关），核对时直接用它判断完成，避免猜中文状态名。
- Sprint 元数据（名称/起止/状态）无需持久化，走后端内存缓存即可。

`focus_tasks` 集合（单用户「重点关注」标记，与基线解耦，跨周持续有效）：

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

`app_config` 集合（单条记录，JIRA 连接配置）：

```json
{
  "_id": "jira",
  "baseUrl": "https://idv-jira.tcl.com",
  "pat": "<用户配置的 PAT>",
  "browseBaseUrl": "https://idv-jira.tcl.com/browse/",
  "updatedAt": "2026-11-15T10:00:00+08:00"
}
```

- `_id` 固定为 `jira`，单条记录。
- `pat` 以明文存本地 MongoDB（本地单用户工具，安全级别等同原 `jira.json`）；对外 API 一律脱敏返回。
- `browseBaseUrl` 可选，空则由 `baseUrl + "/browse/"` 推导，供前端生成 issue 跳转链接。
- 配置变更需能热更新 JIRA 客户端（不重启服务）。

---

## 6. Go 后端

### 6.1 JIRA 客户端
- 封装：
  - `GET /rest/agile/1.0/board/543/sprint?state=active,future,closed` → 列出所有周 Sprint（内存缓存，按需刷新）。
  - `GET /rest/api/2/search?jql=project=SDCDIGI AND sprint=<id>&maxResults=...` → 该 Sprint 当前 issue（内存缓存 5 分钟）。
  - 字段提取：`key, summary, issuetype.name, status.name, status.statusCategory.key, priority.name, assignee.displayName, duedate, customfield_10107(epicKey), customfield_10108.sprintId`。
- 认证：Bearer Token（PAT），从配置管理模块读取（`app_config` 优先，`jira.json` 作种子）；客户端内部用 `sync.RWMutex` 保护 `baseUrl`/`pat`，提供 `SetCredentials(base, pat)` 支持**运行时热更新**。
- **请求细节**：务必复刻 Python `urllib` 的 header/TLS 行为（`idv-jira` 对 curl 稳定 403，urllib 稳定 200）。详见 §8 风险。（实测 Go `net/http` 直连返回 200，风险已排除。）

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
| GET | `/api/config` | 读取 JIRA 配置：`{ baseUrl, browseUrl, patMasked, configured, updatedAt }` |
| PUT | `/api/config` | 更新配置（body：`baseUrl`、`pat?`、`browseBaseUrl?`；`pat` 留空保留原值），保存后热更新客户端 |
| POST | `/api/config/test` | 用给定（或当前）地址/PAT 调 `/rest/api/2/myself` 验证，返回 `{ ok, displayName?, error? }` |

**当前周 Sprint 判定（`isCurrent`）**：对 `GET /api/sprints` 的每一项计算——优先取 `startDate <= 今天 <= endDate` 的 Sprint；若今天落在 Sprint 间隙，则取「今天之后最近开始的 future Sprint」；再无则取「最近结束的 closed Sprint」。前端据此默认选中该 Sprint。

**配置读取与安全**：`GET /api/config` 的 `patMasked` 形如 `abc***xyz`（PAT 长度 ≤8 时全部 `*`），永不返回完整 PAT；`PUT /api/config` 中 `pat` 为空或省略时保留已存 PAT。更新成功后立即调用 JIRA 客户端热更新，后续请求用新地址/PAT。配置变更时清空 sprint/issues 内存缓存，避免用旧凭证的缓存数据。

### 6.3 核对算法（reconcile）
输入：基线 issue 集合 `B`（按 key 建索引，记录当时 sprintId/statusCategory）、当前态 issue 集合 `C`（按 key 建索引，含当前 sprintId/statusCategory）。

判定「完成」统一用 JIRA 的 `status.statusCategory.key == "done"`（语言无关，避免猜中文状态名如「待启动/已完成」）。基线也存 `statusCategory`，核对时双方都用它。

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
  - **核对结果区**：分组列表 `已完成` / `未完成` / `移走(原周→现周)` / `新增` / `逾期`；每条 issue 的 key 渲染为可点击链接 `<browseUrl>/<key>`（`browseUrl` 从 `GET /api/config` 获取，未配置时默认 `https://idv-jira.tcl.com/browse`）。
  - **计划清单**：按 Epic（`epicKey`）或状态分组，显示截止日、优先级；同样 key 可点击跳 JIRA。
  - **重点关注标记**：每条 issue 行带「★ 重点关注」开关（调用 `POST/DELETE /api/focus/:key`）；被标记的 issue 在列表中显示 ★ 标识并默认置顶/独立「重点关注」区块；`GET /api/focus` 拉取当前标记集合用于初始化高亮。标记跨周持续，任务被移走后仍保留。
- `ConfigPage`（配置管理页，顶部「设置」入口切换）：
  - 表单：JIRA 地址 `baseUrl`、PAT（密码框，留空表示不修改已存 PAT）、浏览链接前缀 `browseBaseUrl`（可选）。
  - 「测试连接」按钮：`POST /api/config/test`，显示成功/失败及账户名。
  - 「保存」按钮：`PUT /api/config`，保存后反馈结果；热更新由后端完成。
  - 页面初始化 `GET /api/config` 回填；若 `configured=false`，首页引导先去设置。
- 交互流程：进入页面先取配置 → 默认加载当前周 →（首次）点「生成基线」→ 自动 `reconcile` 展示对比 → 随时刷新看漂移 → 对重点风险任务点 ★ 标记持续跟进。

---

## 8. 关键风险与验证

### 8.1 JIRA 403（已验证排除）
已知 `idv-jira.tcl.com` 在 **curl/subprocess 下稳定 403**，而 **Python urllib 直连稳定 200**。
- **验证结果**：已用最小 Go `net/http` 请求（Bearer Token + Accept）打 `/rest/api/2/myself`，返回 **200**（用户「李雪波」）。Go 直连方案可用，无需回退。
- **保留回退**：若将来目标环境仍遇 403，回退方案为 Go 通过 `os/exec` 调 `jira_query.py`，或精确复刻 urllib 请求细节。

### 8.2 其他
- 无基线时 `reconcile` 返回明确提示，前端引导先生成基线。
- Sprint 内 0 issue、JIRA 不可达（后端 502）、Token 失效（401 提示去配置页更新 PAT）均需前端友好报错。
- PAT 仅存本地 MongoDB，不外发；API 读取一律脱敏。

---

## 9. 本地运行与项目结构

### 9.1 项目结构（建议）
```
my-amin/
├── docs/superpowers/specs/        # 本文档
├── server/                        # Go 后端
│   ├── cmd/server/main.go
│   ├── internal/config/           # 配置结构 + 服务（Mongo 读写 + 热更新）
│   ├── internal/jira/             # JIRA 客户端（支持 SetCredentials）
│   ├── internal/store/            # MongoDB 访问（baselines/focus_tasks/app_config）
│   ├── internal/api/              # REST 路由与 handler
│   └── go.mod
└── web/                           # Vue Vapor 前端
    ├── index.html
    ├── vite.config.ts             # 代理 /api → Go
    ├── src/
    │   ├── App.vue                # 顶部 tab：周计划 / 设置
    │   ├── api/client.ts          # 封装 /api 调用
    │   └── components/
    │       ├── WeekPlanPage.vue
    │       └── ConfigPage.vue
    └── package.json
```

### 9.2 运行
- MongoDB：本地 `mongod` 或 `docker run -d -p 27017:27017 mongo:7`。
- Go：`cd server && go run ./cmd/server`（默认 `:8081`，首次从 jira.json 种子初始化配置）。
- 前端：`cd web && npm install && npm run dev`（Vite 默认 `:5173`，代理 `/api` 到 `:8081`）。
- 浏览器打开 `http://localhost:5173`，首次进「设置」确认/修改 JIRA 地址与 PAT。

---

## 10. 验收标准
1. 面板能列出 SDCDIGI 全部周 Sprint，并可选择（如 `WK26-47`）；**进入页面默认选中当前周 Sprint**（`isCurrent`）。
2. 点「生成基线」后，MongoDB `baselines` 出现一条该 Sprint 的快照（含 `statusCategory`）。
3. 修改/移动该 Sprint 内若干 issue 后，点「核对」能正确分类：已完成 / 未完成 / 移走（显示原周→现周）/ 新增 / 逾期。
4. **KPI 卡片**展示：计划总数 / 完成数 / 未完成数 / 逾期数 / 移走数 / 新增数 / 完成率，且与分组一致；每条 issue key 可点击跳转 JIRA。
5. 对任意 issue 点「★ 重点关注」后，`focus_tasks` 写入该 key；刷新后标记仍在（跨周保留），列表置顶/高亮显示。
6. **配置管理**：在「设置」页能查看/修改 JIRA 地址与 PAT；「测试连接」返回账户名；保存后 `app_config` 更新、客户端热更新（无需重启），issue 跳转链接用新地址；`GET /api/config` 不返回完整 PAT（脱敏）；首次为空时用 `jira.json` 种子初始化。
7. Go `net/http` 调 JIRA 验证通过（已完成，200）。
