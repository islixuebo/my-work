# JIRA 个人工作面板

针对 JIRA `SDCDIGI` 项目的**周计划基线核对**面板：查看每周 Sprint 计划，周初锁定基线，随时核对出「已完成 / 未完成 / 移走 / 新增 / 逾期」，并支持标记重点关注任务。可在「设置」页配置 JIRA 地址与 PAT。

## 技术栈

- 前端：Vue 3.5 + Vite + TypeScript（目标为 Vue Vapor Mode，当前因官方 Vapor 工具链未稳定，暂用 `createApp`；组件与 Vapor 兼容）
- 后端：Go 1.23 + Gin
- 数据库：MongoDB 7
- 数据源：JIRA Server REST（`/rest/api/2`、`/rest/agile/1.0`）

## 功能

- **周计划**：列出 SDCDIGI 全部周 Sprint，进入页面默认选中当前周
- **基线核对**：生成基线快照 → 对比当前态 → 分「已完成/未完成/移走(原周→现周)/新增/逾期」展示
- **KPI**：计划总数 / 完成数 / 未完成 / 逾期数 / 移走数 / 新增数 / 完成率
- **重点关注**：给任意任务打 ★，跨周保留、置顶展示
- **配置管理**：面板内配置 JIRA 地址与 PAT，测试连接，保存即时生效（热更新，无需重启）
- **AI 周报**：配置 DeepSeek（地址/Key/模型）后可一键把核对结果生成「本周进展 / 风险与问题 / 下周计划」三段式中文周报，可复制

## 本地运行

### 前置
- Go 1.23+（本环境在 `~/.local/go/bin/go`，需 `export PATH="$HOME/.local/go/bin:$PATH"`）
- Node.js 18+（本环境 v24）
- MongoDB 7（本地 `mongod` 或 Docker）

### 1. 启动 MongoDB
```bash
# Docker（需要能运行 docker）
docker run -d -p 27017:27017 --name jira-mongo mongo:7
# 或本地 mongod
mongod --dbpath /path/to/db --port 27017
```

### 2. 启动后端
```bash
cd server
export PATH="$HOME/.local/go/bin:$PATH"
go mod tidy
go run ./cmd/server          # 默认监听 :8081
```
- 首次启动会从 `~/.codebuddy/config/jira.json` 读取 `base_url`/`token` 作为初始配置写入 MongoDB `app_config`；之后以面板「设置」页的配置为准。
- 可用环境变量：`MONGO_URI`（默认 `mongodb://localhost:27017`）、`ADDR`（默认 `:8081`）。

### 3. 启动前端
```bash
cd web
npm install
npm run dev                  # 默认 http://localhost:5173，/api 代理到 :8081
```

浏览器打开 `http://localhost:5173`。首次进入若未配置 PAT 会自动跳到「设置」页。

## API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/sprints` | Sprint 列表（带 `isCurrent`） |
| GET | `/api/sprints/:id/issues` | Sprint 当前 issue（5min 缓存） |
| POST | `/api/sprints/:id/baseline` | 生成基线 |
| GET | `/api/sprints/:id/baseline` | 最新基线 |
| GET | `/api/sprints/:id/reconcile` | 核对结果 |
| GET/POST | `/api/focus` , `/api/focus/:key` | 重点关注 |
| GET/PUT | `/api/config` | 读取/更新 JIRA 配置（PAT 脱敏） |
| POST | `/api/config/test` | 测试 JIRA 连接 |
| GET/PUT | `/api/ai/config` | 读取/更新 DeepSeek 配置（Key 脱敏） |
| POST | `/api/ai/config/test` | 测试 DeepSeek 连接 |
| POST | `/api/sprints/:id/report` | 基于核对结果生成 AI 周报 |

## 数据模型（MongoDB `jira_panel`）

- `baselines`：基线快照（含每 issue 的 `statusCategory`）
- `focus_tasks`：重点关注标记（`{key, note, createdAt}`）
- `app_config`：JIRA 配置（`_id=jira`，PAT 明文仅存本地库）+ DeepSeek 配置（`_id=deepseek`，API Key 明文仅存本地库）

## 验证状态

- ✅ Go 后端 `go build ./...`、`go test ./...` 通过
- ✅ 真实 JIRA 联调：Sprint 列表、当前周判定、29 条 issue 字段映射（sprintId/epic/due/statusCategory）正常
- ✅ DeepSeek 客户端单测：`httptest` 覆盖连通成功/401/API error/空 choices/错误 JSON、prompt 三段式与脱敏断言
- ✅ 前端 `vue-tsc` 类型检查 + `vite build` 通过
- ⚠️ MongoDB 持久化链路端到端未在本环境验证（本环境 Docker daemon 需 sudo 密码、无本地 mongod）；代码为标准 mongo-driver CRUD
- ⚠️ DeepSeek 真实连通/周报生成需你在「设置」页填入 Key 后验证（本环境无你的 Key，不假设）
- ℹ️ Go 直连 JIRA 实测 200（无 curl 场景的 403 问题）
