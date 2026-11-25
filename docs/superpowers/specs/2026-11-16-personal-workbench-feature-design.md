# 个人工作台 — 功能设计文档

- 日期：2026-11-16
- 状态：当前系统全量功能设计（已实现功能的权威说明）
- 前身：2026-11-15-jira-weekly-baseline-design.md（周计划基线核对）、2026-11-15-deepseek-ai-weekly-report-design.md（AI 接入）

## 0. 系统与全局原则

**定位**：本地运行的单用户工作台，覆盖 JIRA `SDCDIGI`（Sprint 周计划）与 `SDCDN`（数字化需求，看板项目）两个项目。核心是 SDCDIGI 的「周计划基线核对」——周初锁定计划快照，周内随时核出已完成/未完成/移走/新增/逾期；辅以重点关注、任务总览、数字化需求视图与 DeepSeek AI 周报。周计划核对仅针对 SDCDIGI（周维度）。

**全局设计原则 —— 一张任务大表 + 功能引用**：所有 JIRA 任务统一存于 `issue_cache`（每 key 一文档，全字段），其余功能全部直接引用该表，不再各自实时请求 JIRA；数据新鲜度由统一的增量同步保证（见模块一）。

**技术栈**：前端 Vue 3.5 + Vite + TypeScript（目标 Vapor Mode，因工具链未稳定暂用 `createApp`）；后端 Go 1.23 + Gin + mongo-driver；MongoDB（podman rootless `jira-mongo`，mongo:9.0，:27017，无认证）；数据源 JIRA Server REST（`/rest/api/2`、`/rest/agile/1.0`，Bearer PAT）；AI DeepSeek（OpenAI 兼容接口）。

**菜单与页面**：

```
顶部头部：个人工作台 | 右侧当前 JIRA 地址
左侧菜单：首页 / 项目管理 ▾（周计划、数字化项目、数字化需求）/ 配置管理
```

| 模块 | 页面 | 一句话 |
|---|---|---|
| 一、任务数据 | （无独立页面） | 大表 + 增量同步，所有功能的数据底座 |
| 二、首页总览 | 首页 | 本周 KPI + 重点关注聚合 |
| 三、周计划 | 项目管理 → 周计划 | 基线核对 + 重点关注 + AI 周报（SDCDIGI） |
| 四、数字化项目 | 项目管理 → 数字化项目 | SDCDIGI 全部任务按 Epic 分组 + 过滤器（按周看用周计划） |
| 五、数字化需求 | 项目管理 → 数字化需求 | SDCDN 全部需求按 Epic 分组 + 过滤器 |
| 六、配置管理 | 配置管理 | JIRA 与 DeepSeek 凭证配置 |

---

## 模块一：任务数据（数据底座）

**定位**：把 JIRA 任务收敛到一张本地大表，一次同步、处处引用，避免各功能重复请求 JIRA。

**界面**：无独立页面；每次前端页面 load 前自动触发同步（失败降级用快照）。

**数据流**：
1. `POST /api/sync` 触发同步。
2. 首次（水位为空）：JQL `project IN (SDCDIGI, SDCDN) ORDER BY key ASC` 全量分页拉取（实测 1151 条：SDCDIGI 885 + SDCDN 266）。
3. 后续：JQL `project IN (SDCDIGI, SDCDN) AND updated >= "<上次同步-60s>"` 只拉变更任务（实测每次 12 条）。回退 60s 防边界漏单，重叠 upsert 幂等。
4. 按 key 逐条 upsert 进 `issue_cache`；`project` 字段从 issue key 前缀提取（SDCDN-6 → SDCDN）；水位写 `app_config` 的 `_id=issue_sync`；生成基线前强制同步一次。
5. 任务移走时 sprintId 随 upsert 更新，自动从旧 Sprint 视图消失，无需删除逻辑。

**接口**：`POST /api/sync`（返回 `{ok, updated, full, syncedAt}`）

**数据**：`issue_cache` 集合，`_id=key`，字段 project/summary/type/status/statusCategory/priority/assignee/duedate/epicKey/sprintId；水位 `app_config:_id=issue_sync`。

**依赖**：JIRA `/rest/api/2/search`（唯一实时数据源）；本模块被模块二/三/四/五全部依赖。

---

## 模块二：首页总览

**定位**：一屏掌握本周任务数量、待跟进的需求未就绪清单与重点关注任务的实时状态。

**界面**：
- 当前周信息：`WK26-47（2026-11-16（周一） ~ 2026-11-20（周五））`，ISO 时间戳统一格式化为「年-月-日（周几）」
- 本周 KPI 卡片：计划总数 / 完成 / 未完成 / 逾期 / 完成率（无基线时提示去「周计划」生成）
- 📋 与我相关表：按「配置管理 → 与我相关」的各项目配置（状态集合 / 报告人 / 经办人，任一命中）从大表聚合（Key/项目/标题/状态/经办人/截止日），无论有无当前周都展示
- ★ 重点关注任务表：Key（跳 JIRA）/标题/状态/截止日（逾期标红）/所属 Sprint/取消关注

**数据流**：`sync` → `GET /api/home/summary` → 后端从大表算当前周 KPI（复用核对算法）+ 按 focus key 批量读大表取关注任务详情（逾期判断：due < 今天且未完成）+ 按相关配置（`$or` 聚合各项目条件）查大表取「与我相关」清单。

**接口**：`GET /api/home/summary`（返回 `{currentSprint, kpi, focusTasks, focusCount, relatedTasks}`）

**数据**：读 `issue_cache`、`focus_tasks`、`baselines`、`app_config:issue_sync`；不写。

**依赖**：模块一（大表）、模块三的核对算法与关注标记。

---

## 模块三：周计划

**定位**：核心业务模块——锁定周初基线，随时核对进展，并一键生成 AI 周报。

### 3.1 Sprint 列表与当前周判定

**界面**：Sprint 下拉（格式化日期），默认选中当前周；列表标注「· 本周」。

**数据流**：`GET /api/sprints` 实时调 JIRA agile 端点 → `CurrentSprint` 判定（区间覆盖今天 → 回退 future → 回退最近 closed；日期归一化到 UTC 日历日避免时区偏移）。

**接口**：`GET /api/sprints`

**数据**：不落库（唯一仍实时的读接口）。

### 3.2 基线管理

**界面**：「生成本周基线」按钮。

**数据流**：先强制增量同步 → 从大表取该 Sprint 任务 → 写 `baselines` 快照（含 statusCategory，语言无关）。

**接口**：`POST /api/sprints/:id/baseline`、`GET /api/sprints/:id/baseline`

**数据**：写/读 `baselines`。

### 3.3 核对与 KPI

**界面**：KPI 卡片（计划/完成/未完成/逾期/移走/新增/完成率）；核对分组表：已完成 / 未完成 / 移走(原周→现周) / 新增 / 逾期，每行可跳 JIRA、打 ★。

**数据流**：`GET /api/sprints/:id/reconcile` = 基线 vs 大表当前态：
- 完成：`statusCategory == "done"`；逾期：due < 今天且未完成
- 移走：同 key 的 sprintId 变化；新增/移除：集合差
- 返回 JSON 全小写字段，空分组返回 `[]` 而非 `null`

**接口**：`GET /api/sprints/:id/reconcile`

**数据**：读 `baselines` + `issue_cache`。

### 3.4 重点关注

**界面**：核对页与首页的 ★ 按钮 / ★ 列表，跨 Sprint 保留。

**接口**：`GET /api/focus`、`POST /api/focus/:key`、`DELETE /api/focus/:key`

**数据**：读写 `focus_tasks`（`{key, note, createdAt}`，key 唯一）；任务详情引用大表。

### 3.5 AI 周报

**界面**：周计划页「生成周报」按钮（需先有基线且已配 Key）→ 三段式中文周报 `<pre>` 展示 + 「复制」按钮。

**数据流**：核对结果 → 组装 prompt（KPI + 各组任务 key/标题/截止日，移走标注 原周→现周，**不含凭证**）→ DeepSeek `/v1/chat/completions` → 本周进展 / 风险与问题 / 下周计划 → 展示复制。

**接口**：`POST /api/sprints/:id/report`（无基线 `no_baseline`、未配 Key `not_configured`）

**数据**：读 `baselines` + `issue_cache` + `app_config:deepseek`；周报文本不落库（YAGNI）。

**依赖**：模块一 + 模块五（DeepSeek 配置）。

---

## 模块四：数字化项目

**定位**：SDCDIGI 项目**全部任务**按数字化项目（Epic）聚合，支持多维过滤，快速定位某类任务。按周查看是模块三（周计划）的职责，本页不做周切片。

**界面**：
- 标题：`SDCDIGI 项目全部任务 · 共 N 条 · 与我相关 M` + 提示「按周查看请用周计划」+「刷新」按钮（先同步再拉数据）
- 过滤栏：任务类型**多选**下拉 / 状态**多选**下拉（均自动从数据去重，可勾选多项） / 「只看与我相关」勾选（**默认开启**，按「配置管理 → 与我相关」的配置匹配：状态命中/报告人/经办人任一命中）/「只看关注」勾选 / Key+标题关键字搜索 / 一键「清除」（恢复默认：只看与我相关）
- 分组列表：按 Epic 分组，每组标题+任务数；组内表格 Key（跳 JIRA）/标题/类型/状态（完成绿色）/截止日/★ 关注，所有表头可点击排序（升/降序切换）；无 Epic 归入「未关联数字化项目」

**数据流**：`sync` → `GET /api/digital-projects`（后端按 `project=SDCDIGI` 读大表）→ 前端过滤 + 排序 + 按 epicKey 分组。行内「✎」弹出编辑对话框（标题/状态流转/经办人/截止日/优先级），`PUT /api/issues/:key` 反传 JIRA 成功后重拉该任务更新大表并局部刷新行。

**接口**：`GET /api/digital-projects`、复用 `GET/POST/DELETE /api/focus`

**数据**：读 `issue_cache`（project=SDCDIGI，实测 885 条 / 89 个 Epic）、`focus_tasks`。

**依赖**：模块一（大表）、关注标记。

**新增任务（2026-11-17 增补）**：

- 工具栏「新增任务」按钮，弹窗字段按 JIRA 创建要求：任务类型（默认「任务」）、标题（必填）、经办人、优先级、所属 Epic、截止日、交付日、系统、描述；项目固定 SDCDIGI
- 提交后后端组装 JIRA fields 调用创建接口，成功后重拉该任务写入 `issue_cache`，并自动写入 `focus_tasks`（关注该问题进展）
- 创建失败时不写关注与本地快照，错误信息回显弹窗；前端刷新列表显示新任务

---

## 模块五：数字化需求

**定位**：SDCDN（看板项目，无 Sprint）全部需求按数字化项目（Epic）聚合展示，功能与模块四一致。与模块四的区别仅在数据源：SDCDN 全量 vs SDCDIGI 全量；SDCDN 无 Sprint/周维度。

**界面**：
- 标题：`SDCDN 项目 · 未完结 N / 全部 M 条` + 「刷新」按钮（先同步再拉数据）
- 过滤栏：任务类型**多选**下拉 / 状态**多选**下拉 / 「只看未完结」勾选（**默认开启**，只看 `statusCategory != done`）/「只看关注」勾选 / Key+标题关键字搜索 / 一键「清除」，条件叠加生效
- 分组列表：按 Epic 分组，每组标题+任务数；组内表格 Key（跳 JIRA）/标题/类型/状态（完成绿色）/负责人/截止日/★ 关注，所有表头可点击排序；无 Epic 归入「未关联数字化项目」

**数据流**：`sync` → `GET /api/requirements`（后端按 `project=SDCDN` 读大表）→ 前端过滤 + 按 epicKey 分组；行内「✎」编辑反传 JIRA（同模块四）。

**接口**：`GET /api/requirements`、复用 `GET/POST/DELETE /api/focus`

**数据**：读 `issue_cache`（project=SDCDN，实测 266 条 / 5 个 Epic）、`focus_tasks`。

**依赖**：模块一（大表）、关注标记。

**发布版本（2026-11-17 增补）**：

- 操作入口：页面工具栏「发布版本」按钮，打开发布弹窗
- 候选任务：仅 `statusCategory === 'done'` 的已完成需求，默认全部勾选，可取消；未完成需求不可发布
- 发布内容：输入版本号 → 确认 → 后端校验所有选中项仍为已完成 → 在 JIRA 中创建（若不存在）同名版本并回写 `fixVersions` → 本地 `releases` 集合留发布记录（版本号、项目、需求清单、发布时间）
- 发布成功后需求大表刷新，「版本」列显示该需求已关联的 fixVersions（多个用「、」连接）；发布历史在弹窗内展示最近 10 条
- JIRA 写入失败时不生成本地记录，并明确提示失败的需求 Key

---

## 模块六：配置管理

**定位**：面板内管理 JIRA 与 DeepSeek 凭证，保存即时生效。

### 5.1 JIRA 配置

**界面**：地址 / PAT（密码框）/ 浏览链接前缀（可选）+「测试连接」「保存」；展示脱敏 PAT，留空表示不修改。

**数据流**：`PUT /api/config` → 写 `app_config:_id=jira` → 调用 `jira.Client.SetCredentials` 热更新并清空旧内存缓存（无需重启）。首次启动从 `~/.codebuddy/config/jira.json` 播种。`GET /api/config` 只返回脱敏值。

**接口**：`GET/PUT /api/config`、`POST /api/config/test`

**数据**：`app_config:_id=jira`（baseUrl/pat/browseBaseUrl）。

### 5.2 DeepSeek 配置

**界面**：地址 / API Key（密码框）/ 模型（datalist 下拉 + 手动输入）+「获取模型」「测试连接」「保存」；展示脱敏 Key。已配置时打开页面自动从官方 `/v1/models` 拉取模型列表（实测 deepseek-flash / deepseek-v4-pro）。

**数据流**：模型列表 `POST /api/ai/models`（用提交或已存凭证调上游 `/v1/models`）；连通测试 `POST /api/ai/config/test`（发一句「请只回复 ok」并展示回复）。baseUrl 自动标准化：去尾 `/`，无 `/v1` 则补，兼容官方与 OpenAI 格式中转。

**接口**：`GET/PUT /api/ai/config`、`POST /api/ai/config/test`、`POST /api/ai/models`

**数据**：`app_config:_id=deepseek`（baseUrl/apiKey/model，默认 `https://api.deepseek.com` / `deepseek-chat`）。

**安全**：PAT / API Key 明文仅存本地 MongoDB，所有 API 返回脱敏值（前3后3），留空保留原值，不入 git。

### 5.3 与我相关配置

**界面**：每个项目一行卡片：项目 Key / 状态（逗号分隔多值）/ 报告人 / 经办人 +「添加项目」「删除」「保存」。语义：**任一条件命中即算与我相关**（状态用 `$in`、报告人/经办人精确匹配，`$or` 聚合），留空不启用该条件。未配置时的默认值为 SDCDIGI + 状态「需求未就绪」。

**数据流**：`PUT /api/related/config` 写 `app_config:_id=related`；首页（relatedTasks）与数字化项目页（只看与我相关）按此过滤，保存即时生效。

**接口**：`GET/PUT /api/related/config`

**数据**：`app_config:_id=related`（`projects[]: {project, statuses[], reporter, assignee}`）。

**依赖**：无（为模块二/三/四/五提供凭证）。模块内 5.1 为各模块提供 JIRA 凭证、5.2 为 AI 周报提供凭证、5.3 为首页与数字化项目页提供相关过滤配置。

---

## 附录 A：数据模型总表（MongoDB `personal_workbench`）

| 集合/记录 | 内容 | 使用模块 |
|---|---|---|
| `issue_cache` | 任务大表，每 key 一文档，含 `project`（区分 SDCDIGI/SDCDN）与 `reporter`（报告人） | 一/二/三/四/五 |
| `baselines` | 基线快照 `{sprintId, sprintName, capturedAt, issueCount, issues[]}` | 二/三 |
| `focus_tasks` | 重点关注 `{key, note, createdAt}`，key 唯一 | 二/三/四/五 |
| `app_config:_id=jira` | JIRA 地址/PAT/浏览前缀 | 六 |
| `app_config:_id=deepseek` | DeepSeek 地址/Key/模型 | 六 |
| `app_config:_id=related` | 与我相关配置 `projects[]: {project, statuses[], reporter, assignee}` | 二/四/六 |
| `app_config:_id=issue_sync` | 增量同步水位 `lastSyncedAt` | 一 |

## 附录 B：REST API 全表（24 个）

| 方法 | 路径 | 模块 | 说明 |
|---|---|---|---|
| POST | `/api/sync` | 一 | 增量同步任务大表（首次全量） |
| GET | `/api/home/summary` | 二 | 首页总览（KPI + 与我相关 + 关注任务详情） |
| GET | `/api/sprints` | 三 | Sprint 列表（当前周判定） |
| GET | `/api/sprints/:id/issues` | 三 | Sprint 周任务（读大表） |
| GET | `/api/digital-projects` | 四 | SDCDIGI 全部任务（读大表） |
| GET | `/api/requirements` | 五 | SDCDN 全部需求（读大表） |
| GET | `/api/issues/:key/transitions` | 二/四/五 | 任务可用状态流转 |
| PUT | `/api/issues/:key` | 二/四/五 | 修改任务并反传 JIRA（标题/状态/经办人/截止日/优先级），成功后重拉更新大表 |
| POST | `/api/sprints/:id/baseline` | 三 | 生成基线（先强制同步） |
| GET | `/api/sprints/:id/baseline` | 三 | 最新基线 |
| GET | `/api/sprints/:id/reconcile` | 三 | 核对结果 |
| GET | `/api/focus` | 二/三/四/五 | 关注 key 列表 |
| POST/DELETE | `/api/focus/:key` | 二/三/四/五 | 设置/取消关注 |
| GET/PUT | `/api/config` | 六 | JIRA 配置（PAT 脱敏） |
| POST | `/api/config/test` | 六 | 测试 JIRA 连接 |
| GET/PUT | `/api/ai/config` | 六 | DeepSeek 配置（Key 脱敏） |
| POST | `/api/ai/config/test` | 六 | 测试 DeepSeek 连接 |
| POST | `/api/ai/models` | 六 | 官方模型列表 |
| GET/PUT | `/api/related/config` | 六 | 「与我相关」配置（状态/报告人/经办人） |
| POST | `/api/sprints/:id/report` | 三 | 生成 AI 周报 |

## 附录 C：错误处理与边界

- MongoDB 不可用：2s 快速降级（server-selection 超时），不阻塞启动；配置接口返回 500 而非挂起。
- JIRA 网络：依赖 Windows 企业准入路由；WSL 内到内网 IP 的 TCP 可能不通（DNS 正常、公网正常），表现为 502/30s 超时；大表快照功能不受影响。
- 时区：日期比较归一化到 UTC 日历日，避免偏移误判当天/逾期。
- 无基线 / 未配置 Key：前端明确提示，不阻塞。

## 附录 D：验证状态与遗留

**已验证**：Go build/test（reconcile/ai httptest）、vue-tsc+vite build、真实 JIRA 联调（Sprint/当前周/29 issue 字段映射）、MongoDB 端到端（配置保存/基线/核对/首页/885 条全量+12 条增量）、DeepSeek 模型列表真实拉取、双项目全量同步 1151 条（SDCDIGI 885 + SDCDN 266）、`/api/requirements` 266 条与 `/api/digital-projects` 885 条（89 Epic）返回、三视图数据区分（周计划 29 / 数字化项目 885 / 数字化需求 266）。

**遗留**：
1. DeepSeek 真实周报生成待页面填 Key 后验证（本环境不假设有 Key）。
2. Vue Vapor Mode 未启用（工具链未稳定），main.ts 留升级点。
3. MongoDB 容器无数据卷，删容器丢数据；建议加 `-v ~/mongo-data:/data/db`。
4. WSL 内网路由：未继承 Windows 企业网关 `10.5.139.244` 的 /32 路由，需重连准入后 `wsl --shutdown` 或 sudo 加策略路由。
