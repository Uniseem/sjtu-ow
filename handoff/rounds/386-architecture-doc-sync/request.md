# 386 架构文档与实现现状对齐

## 背景

用户 2026-12-16 在评审新栈架构后，要求「根据现状改文档，改完推送，无需发版」。

`docs/rewrite-research/12-architecture.md` 是新栈的实现规格，`docs/README.md` 把读者指向它来了解「怎么做」。但 385 轮之后，多处描述与 `server/` 实际代码不一致，最明显的是：

- 5.1 的目录树列了 `db/queries/`、`store/`、`platform/ratelimit/`、`platform/djsign/` 等实际不存在的包，领域包的多文件结构也没有落地；
- 4 节技术选型表里的 sqlc、go-mail、fernet-go、minio-go 都没有引入；
- 5.3 与 9 节声称由注册表生成守门矩阵、乱填测试和查询预算测试，实际 `api.Budget` 0 条路由使用，`db.Counter` 没有调用方；
- 5.8/5.9/5.11 里的文件路径（`roles.go`、`ratelimit/limits.go`、`djsign/`）与实际不符；
- 9 节写的 `sjtuow rulecheck` 子命令、变异器、CI 镜像构建任务都不存在。

按该仓库「设计文档与实现不一致时先查权威出处、把事实写在拥有它的文档」的规矩，本轮只修文档事实，不改业务代码，不发版。

## 本轮范围

**做**

1. 更正 `docs/rewrite-research/12-architecture.md` 中与代码不符的事实，并在每处标「386 实现核对」，保留原设计意图。
2. 新增 5.17「实现现状与未实现项（386 轮核对）」，作为规格与实际差异的汇总入口。
3. 在 15 节修订记录补一行。
4. 更新 `docs/README.md` 的文档导航与代码地图，指向 5.17。
5. 更新 `docs/development.md` 的 Go 最低版本（1.26.11 → 1.26.12，311 起 `go.mod` 已要求）。
6. 更新 `handoff/STATUS.md` 并归档最旧的一条「最近轮次」摘要。
7. 写本轮 request / report / review。

**明确不做**

- 不改任何业务代码、测试、迁移、部署文件、CI 和脚本；不新增依赖。
- 不手改 `web/packages/api/src/gen/` 和 `docs/api-reference.md`（生成物；其头部关于查询预算的文案需要改 apigen 源文案后重新生成，本轮只记录问题）。
- 不改 `design.md` / `design-next.md` / 调研 00–11（设计目标与当时记录，需要用户拍板才能改）。
- 不部署、不构建镜像、不发版。
- 不声称「自查」等于独立复核。

## 任务

| # | 任务 | 验证方式 | 期望结果 |
|---|---|---|---|
| 1 | 4 节选型表按 `go.mod` 与 `server/` 实际依赖更正 | 对照 `server/go.mod`、`ls server/internal/platform` | sqlc/go-mail/fernet-go/minio-go 行注明未采用，Go 版本为 1.26.12 |
| 2 | 5.1 目录树替换为实际结构，并说明与原计划的差异 | `find server -maxdepth 3 -type f`、`ls server/internal/*` | 树中每一项都能在仓库里找到 |
| 3 | 5.2/5.3/5.6 补实现核对：分层保留但同文件、129 条路由、查询预算未落地 | `grep -c api.Get/Post/...`、`grep api.Budget` | 数字与命令输出一致 |
| 4 | 5.8/5.9/5.11/5.13/5.16 的包路径与环境变量按实际更正 | `grep` 对应符号 | 路径存在，`API_BASE` 与 `API_INTERNAL_URL` 的说明与实际一致 |
| 5 | 9 节测试与质量按实际更正（无 rulecheck、无变异器、CI 只有 go/web 两个任务） | `ls server/tools`、`.github/workflows/ci.yml` | 与仓库一致 |
| 6 | 新增 5.17 汇总：实际包地图、规格未描述但已存在的子系统、已声明未实现项 | 逐条对照代码与 STATUS | 每条都能复现 |
| 7 | `docs/README.md` 导航与代码地图指向 5.17 | 阅读 | 不复制事实，只链接 |
| 8 | `docs/development.md` Go 最低版本改为 1.26.12 | `grep '^go ' server/go.mod` | 两处一致 |
| 9 | STATUS 增加 386 摘要，最旧一条移入 archive | 阅读 | 最近轮次数量不增加 |
| 10 | 提交并推送 `origin` 与 `gitlab` | `git push` | 两边 SHA 一致，记录 CI 结果 |

## 验收标准

- 本轮 `git diff` 只包含 `docs/`、`handoff/STATUS.md`、`handoff/archive/` 和 `handoff/rounds/386-architecture-doc-sync/`。
- 每条「386 实现核对」都能用 report 里的命令复现。
- 生成物（`web/packages/api/src/gen/`、`docs/api-reference.md`）没有手改。
- 提交标题为 `386: ...`，正文写真实验证；署名如实。
- 推送后检查该提交 SHA 对应的 CI；未跑或未绿如实记录。
