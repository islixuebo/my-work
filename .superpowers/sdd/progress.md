# SDD Progress — jira-weekly-baseline

Plan: docs/superpowers/plans/2026-11-15-jira-weekly-baseline.md

## Environment notes
- Go 1.23.4 installed at ~/.local/go/bin/go (aarch64) — not on default PATH; use `export PATH="$HOME/.local/go/bin:$PATH"`
- JIRA probe (Task 1 spike) DONE: Go net/http -> /rest/api/2/myself returns 200, user 李雪波. NO 403. Use net/http directly, no Python fallback.
- Node v24, Docker 29.9 available.
- Base commit before Task 1 implementer: 67e1f4d

## Tasks
- [ ] Task 1: JIRA 可达性验证（spike 已由 controller 手动完成=200；implementer 只需将结论固化/保留探针脚本为测试并按需 scaffold go.mod 骨架）
- [ ] Task 2: Go 项目骨架 + 配置 + JIRA 客户端
- [ ] Task 3: MongoDB 存储层
- [ ] Task 4: 核对算法 + 单测
- [ ] Task 5: REST handlers + 路由 + 内存缓存
- [ ] Task 6: 前端脚手架（Vite + Vue Vapor）
- [ ] Task 7: 周计划页面组件
- [ ] Task 8: 本地联调与手动验收
