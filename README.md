# 个人工作台

面向 JIRA `SDCDIGI`（Sprint 周计划）与 `SDCDN`（数字化需求）两项目的**个人工作台**：周初锁定基线，周内随时核出「已完成 / 未完成 / 移走 / 新增 / 逾期」，并提供首页总览、数字化项目/数字化需求视图、重点关注、DeepSeek AI 周报与面板内配置管理。

完整功能设计见 `docs/superpowers/specs/2026-11-16-personal-workbench-feature-design.md`。

## 技术栈

- 前端：Vue 3.5 + Vite + TypeScript（目标 Vapor Mode，因官方工具链未稳定暂用 `createApp`；组件与 Vapor 兼容）
- 后端：Go 1.23 + Gin + mongo-driver
- 数据库：MongoDB（podman rootless 容器 `jira-mongo`，mongo:9.0，端口 27017）
- 数据源：JIRA Server REST（`/rest/api/2`、`/rest/agile/1.0`，Bearer PAT）
- AI：DeepSeek（OpenAI 兼容接口）

## 功能

- **首页**：当前周 KPI + 「与我相关」清单（按配置聚合）+ 重点关注任务聚合（状态/截止日/逾期标红）
- **我的任务**：当前用户经办或报告的全部任务（跨项目，含 SDCDIGI/SDCDN 之外的所有项目），按项目分组，默认只看未完结，类型/状态多选过滤 + 搜索 + 关注标记
- **项目管理 → 周计划**：Sprint 选择（默认当前周，日期显示为 年-月-日（周几））、基线生成、核对分组、KPI、★ 重点关注、AI 周报生成与复制
- **项目管理 → 数字化项目**：SDCDIGI 全部任务按 Epic 分组，默认只看「与我相关」（配置驱动），类型/状态**多选**过滤 + 全表头排序（按周查看用周计划）
- **项目管理 → 数字化需求**：SDCDN 全部需求（看板项目，无 Sprint）按 Epic 分组，同样的多选过滤与排序，默认只看未完结
- **SINE 访问统计**：SINE 管理端接口取数 + 每日快照，按所室/功能/矩阵/读写结构多维看板与 AI 风险分析（原模块保留）
- **SINE DB 访问统计**：独立模块，直连只读 MySQL 访问日志与组织表，按任意日期区间聚合出同结构看板；数据库不可达时仅该模块报错
- **配置管理**：JIRA 地址/PAT 与 DeepSeek 地址/Key/模型（模型从官方 `/v1/models` 拉取下拉），测试连接、脱敏展示、保存即时生效
- **任务大表**：`issue_cache` 存全量任务，同步范围 = `SDCDIGI`/`SDCDN` 两项目 + 当前用户经办/报告的所有其他项目；首次全量、之后按 `updated >= 上次同步-60s` 增量同步，所有功能引用同一张表

## 本地运行

### 前置
- Go 1.23+（本环境在 `~/.local/go/bin/go`，需 `export PATH="$HOME/.local/go/bin:$PATH"`）
- Node.js 18+（本环境 v24）
- MongoDB（podman rootless：`podman run -d --name jira-mongo -p 27017:27017 docker.io/library/mongo:9.0`；环境重启后 `podman start jira-mongo`）
- 程序配置源是隐藏文件 `.config.yaml`（`app.encryption_key` / `mongo.user` / `mongo.password` 两级结构；从 `config.example.yaml` 复制填写，已加入 .gitignore）；运行 `python3 scripts/config-to-env.py` 生成 Compose 需要的 `.env`，真实值不提交。SINE DB 直连统计的只读账号在「配置管理 → SINE DB 统计」页维护，不写入配置文件。
- 镜像架构是构建参数，不属于程序配置：`./build.sh arm64 --local` 的第一个参数决定镜像 tag（Compose 里用 `${ARCH:-amd64}` 读取），本地直接 `compose up` 时需先 `export ARCH=arm64`。容器化部署用 `compose.yaml`，MongoDB 认证来自 `mongo.user` / `mongo.password`。若 `mongo-data` 卷已存在且无认证，需先手工创建同名 root 用户再启用认证：

```bash
podman run --rm -v my-amin_mongo-data:/data/db --entrypoint mongosh \
  docker.io/library/mongo:9.0 --quiet --eval \
  'db.getSiblingDB("admin").createUser({user:"myamin",pwd:"<密码>",roles:[{role:"root",db:"admin"}]})'
```

### 1. 启动后端
```bash
cd server
export PATH="$HOME/.local/go/bin:$PATH"
go mod tidy
go run ./cmd/server          # 默认监听 :8081
```
- 首次启动从 `~/.codebuddy/config/jira.json` 读取 `base_url`/`token` 播种到 MongoDB `app_config`，之后以面板「配置管理」页为准。
- 环境变量：`MONGO_URI`（默认 `mongodb://localhost:27017`；启用认证时填 `mongodb://user:password@host:27017/?authSource=admin`）、`ADDR`（默认 `:8081`）、`AI_ACCOUNT_KEY`（应用数据加密主密钥）。本地 `go run` 前可执行 `set -a && source ../.env && set +a` 载入生成的环境变量。

### 2. 启动前端
```bash
cd web
npm install
npm run dev                  # 默认 http://localhost:5173，/api 代理到 :8081
```

浏览器打开 `http://localhost:5173`。首次进入若未配置 PAT 会自动跳到「配置管理」页。

## 部署目录

`deploy/` 是离线部署产物目录，与源码分开：

- `deploy/compose.yaml`、`deploy/config.example.yaml`：部署配置模板（可提交）
- `deploy/images/`：离线镜像 tar，由 `./build.sh amd64` 生成（已 gitignore）
- `deploy/backup/`：MongoDB `mongodump` 归档（已 gitignore）

线上部署时把整个 `deploy/` 拷过去，在仓库根目录填好 `.config.yaml` 并运行生成脚本，再 `docker compose -f deploy/compose.yaml up -d`。

## API

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/sync` | 增量同步任务大表（首次全量） |
| GET | `/api/home/summary` | 首页总览（KPI + 需求未就绪 + 关注任务详情） |
| GET | `/api/sprints` | Sprint 列表（当前周判定，实时 JIRA） |
| GET | `/api/sprints/:id/issues` | Sprint 任务（读大表） |
| GET | `/api/digital-projects` | SDCDIGI 全部任务（读大表） |
| GET | `/api/my-issues` | 我的任务：当前用户经办/报告的全部任务（跨项目，读大表） |
| GET | `/api/requirements` | SDCDN 全部需求（读大表） |
| GET | `/api/issues/:key/transitions` | 任务可用状态流转 |
| PUT | `/api/issues/:key` | 修改任务并反传 JIRA（标题/状态/经办人/截止日/优先级） |
| POST/GET | `/api/sprints/:id/baseline` | 生成/读取基线 |
| GET | `/api/sprints/:id/reconcile` | 核对结果 |
| GET/POST/DELETE | `/api/focus` , `/api/focus/:key` | 重点关注 |
| GET/PUT | `/api/config` | JIRA 配置（PAT 脱敏） |
| POST | `/api/config/test` | 测试 JIRA 连接 |
| GET/PUT | `/api/ai/config` | DeepSeek 配置（Key 脱敏） |
| POST | `/api/ai/config/test` | 测试 DeepSeek 连接 |
| POST | `/api/ai/models` | 从官方拉取模型列表 |
| GET/PUT | `/api/related/config` | 「与我相关」配置（各项目状态/报告人/经办人） |
| POST | `/api/sprints/:id/report` | 生成 AI 周报 |
| GET | `/api/sine/config` , `/api/sine/access-stats` , `/api/sine/history` | 原 SINE 接口统计配置、缓存与区间快照 |
| GET/PUT | `/api/sinedb/config` | SINE DB 直连统计凭证（密码加密存储、接口脱敏；留空保留原值） |
| GET | `/api/sinedb/stats?start=YYYY-MM-DD&end=YYYY-MM-DD` | 直连 MySQL 按日期区间聚合 SINE 访问统计 |

## 数据模型（MongoDB `personal_workbench`）

- `issue_cache`：任务大表，每 key 一文档（project/summary/type/status/statusCategory/priority/assignee/reporter/duedate/epicKey/sprintId），`project` 区分 SDCDIGI/SDCDN
- `baselines`：基线快照（含每 issue 的 `statusCategory`）
- `focus_tasks`：重点关注标记（`{key, note, createdAt}`）
- `app_config`：`_id=jira`（JIRA 配置）、`_id=deepseek`（DeepSeek 配置）、`_id=related`（与我相关配置）、`_id=issue_sync`（同步水位）、`_id=sprints_cache`（Sprint 兜底缓存）
- PAT / API Key 明文仅存本地 MongoDB，API 返回脱敏值，不入 git

## 验证状态

- ✅ Go 后端 `go build ./...`、`go test ./...` 通过
- ✅ 真实 JIRA 联调：Sprint 列表、当前周判定、29 条 issue 字段映射正常
- ✅ DeepSeek 客户端单测：`httptest` 覆盖连通成功/401/API error/空 choices/错误 JSON、prompt 三段式与脱敏断言
- ✅ 前端 `vue-tsc` 类型检查 + `vite build` 通过
- ✅ MongoDB 端到端：配置保存、基线、核对、首页、885 条全量 + 12 条增量同步、双项目全量 1151 条（SDCDIGI 885 + SDCDN 266）
- ⚠️ DeepSeek 真实周报生成待在「配置管理」页填 Key 后验证
- ⚠️ SINE DB 直连统计：当前 MySQL 网络不可达，已完成编译/构建验证，真实取数待连通后执行
- ⚠️ WSL 内网路由：当前 WSL 未继承 Windows 企业准入路由，实时 JIRA 接口可能 502（大表快照功能不受影响）；重连准入后 `wsl --shutdown` 再重开 WSL
