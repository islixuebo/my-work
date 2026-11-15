# SDD Progress — jira-weekly-baseline

Plan: docs/superpowers/plans/2026-11-15-jira-weekly-baseline.md

## Environment notes
- Go 1.23.4 installed at ~/.local/go/bin/go (aarch64) — not on default PATH; use `export PATH="$HOME/.local/go/bin:$PATH"`
- JIRA probe (Task 1 spike) DONE: Go net/http -> /rest/api/2/myself returns 200, user 李雪波. NO 403. Use net/http directly, no Python fallback.
- Node v24, Docker 29.9 available.
- Base commit before Task 1 implementer: 67e1f4d

## Execution mode
- 子代理驱动不可行（环境只有只读 code-explorer 子代理）；改用内联执行（用户继续提需求=默许推进）。

## Tasks（全部完成，内联执行）
- [x] Task 1: JIRA 可达性验证 → Go net/http 直连 200
- [x] Task 2: Go 骨架 + 配置 + JIRA 客户端（含热更新 SetCredentials）
- [x] Task 3: MongoDB 存储层（baselines/focus_tasks/app_config）
- [x] Task 4: 核对算法 + 单测（go test PASS，含时区修复）
- [x] Task 5: REST handlers + 路由 + 内存缓存 + 配置 handlers
- [x] Task 6/7: Vue 前端看板 + 配置管理页（Vite build PASS；Vapor 工具链未稳定→createApp）
- [x] Task 8: 联调 → 真实 JIRA 验证 Sprint/当前周/29条issue字段映射；修复 Sprint 字段字符串数组解析(sprintId正则)。MongoDB 端到端未验证（无可用 Mongo）
- [x] Task 9: 配置管理模块（地址/PAT 可配置 + 测试连接 + 热更新 + 脱敏）

## DeepSeek AI 接入（2026-11-15，内联执行，全部完成）
- Plan: docs/superpowers/plans/2026-11-15-deepseek-ai-weekly-report.md
- [x] 设计+计划文档（commit 69f42b8）
- [x] 后端：store.AIConfig(_id=deepseek) + internal/ai(client/report/httptest单测) + 4 个 API（commit 56c1a26）
- [x] 前端：types/api + ConfigPage DeepSeek 卡片 + WeekPlanPage 生成周报(可复制)（commit 8e55c5d）
- 验证：go build/test PASS、ai 包 httptest PASS、npm run build PASS
- 未验证：DeepSeek 真实连通/周报（无用户 Key）；MongoDB 端到端（无可用 Mongo）

## 遗留
- ~~MongoDB 持久化端到端未跑~~ 已解决（2026-11-15）：podman rootless 运行 mongo:9.0 容器（jira-mongo，端口 27017）；配置保存/读取、AI 配置、focus 均验证通过；重启环境后需 `podman start jira-mongo`。
- Vue Vapor Mode 未启用（官方 npm 工具链未稳定），已在 main.ts 留升级点。
- DeepSeek 真实调用待用户在「设置」页填 Key 后验证。
- 2026-11-15 晚间 JIRA /rest/api/2/search 端点超时（直连 40s 无响应），基线生成暂时受阻；agile 端点(/sprints)正常。属外部波动，需稍后重试。
