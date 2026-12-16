# 386 实现报告：架构文档与实现现状对齐

## 结论

**完成**（仅文档改动；未改代码、生成物、部署和发版）。本机没有 Go 工具链，未运行 `go test`、`apigen` 或 `scripts/check.sh`，相关项在「未验证」中说明。

## 逐条结果

| # | 任务 | 结果 |
|---|---|---|
| 1 | 4 节选型表按实际依赖更正 | 完成：Go 版本 1.26.12；sqlc、fernet-go、go-mail、minio-go 标注未采用；字段加密/邮件/对象存储指向 `platform/crypto`、`platform/mail`；变异器标为未实现 |
| 2 | 5.1 树与子命令按实际更正 | 完成：在 5.1 开头追加「386 实现核对」，列出实际 8 个领域包 + 9 个 platform 包、单文件聚合、缺失包和子命令（`migrate serve worker apigen verify-email backup restore admin-key bootstrap reconcile seed session`，无 `import`/`createsuperuser`/`rulecheck`） |
| 3 | 5.2/5.3/5.6 补核对 | 完成：129 条注册路由（media.go 7 条也计入）+ 14 处 `api.Raw`、门分布、`Verified` 0 / `Feature` 1、`api.Budget` 无路由使用、`db.Counter` 无调用方、无查询预算测试；`api-reference.md` 头部文案问题记为待后端轮次修 apigen 文案后重生成 |
| 4 | 5.8/5.9/5.11/5.13/5.16 路径与环境变量 | 完成：`roles.go` → `accounts.go`；`platform/ratelimit/limits.go` → `platform/api/api.go` 的 `RL*` 常量；`djsign` → `platform/crypto`（含 `testdata/djsign_golden.json`）；信件集中在 `platform/mail`；图片管线在 `platform/media`；SSR 用 `API_BASE=http://server:8080`，Go 读 `API_INTERNAL_URL` 但未使用；Compose 服务名 `server`/`worker`/`web`/`proxy` |
| 5 | 9 节测试与质量更正 | 完成：无生成守门矩阵/乱填/限流对照测试、无 `rulecheck` 实现（`deploy/rehearse.sh:55` 仍调用它）、无 `tools/mutate`、无查询预算测试；CI 只有 `go` 与 `web` 两个任务，无镜像构建和迁移检查步骤 |
| 6 | 新增 5.17 汇总 | 完成：实际包地图、规格未写的 OIDC/API 密钥/MCP/迁移 00040–00045、声明未实现项表、未核对项说明 |
| 7 | `docs/README.md` 导航与代码地图 | 完成：新栈实现行与代码地图行指向 5.17 |
| 8 | `docs/development.md` Go 最低版本 | 完成：1.26.11 → 1.26.12（311 起 `go.mod` 要求） |
| 9 | STATUS 更新与归档 | 完成：新增 386 摘要，最近轮次保留 386、385/384、383；382–379 摘要原文移入 `handoff/archive/status-recent-382-to-379.md` 并加链接；`round`/`updated` 更新为 386 / 2026-12-17 |
| 10 | 提交并推送 | 见本报告提交后的推送记录（`origin` 与 `gitlab` 同时推送；CI 结果待推送后查看） |

## 验收输出

```text
$ sed -n '1,3p' server/go.mod
module github.com/Uniseem/sjtu-ow/server

go 1.26.12

$ ls server/internal/platform
api auth clock crypto db jobs mail markdown media

$ ls server/internal
accounts apikeys app backoffice content mcp platform tournaments

$ sed -n '111,113p' server/cmd/sjtuow/main.go
	cmds := map[string]func() error{
		"migrate": runMigrate, "serve": runServe, "worker": runWorker, "apigen": runApigen, "verify-email": runVerifyEmail,
		"backup": runBackup, "restore": runRestore, "admin-key": runAdminKey, "bootstrap": runBootstrap, "reconcile": runReconcile, "seed": runSeed, "session": runSession,

$ ls server/db/migrations | wc -l
45
$ ls -A server/tools | wc -l
0
$ grep -rn 'rulecheck' server web deploy scripts .github | head -1
deploy/rehearse.sh:55:step rulecheck "$SJTUOW_BIN" rulecheck --repo "$REPO_DIR"
$ grep -rn 'api\.Budget(' server --include='*.go' | wc -l
1        # 仅 cmd/sjtuow/main.go:886 apigen 生成的文档文案，不是路由调用
$ grep -rn 'Counter' server/internal --include='*.go' | grep -v 'platform/db' | wc -l
0
$ grep -n '^  [a-z-]*:$' .github/workflows/ci.yml
4:  push:
10:  go:
40:  web:
$ grep -n 'API_BASE' deploy/docker-compose.new.yml web/apps/site/server.ts
deploy/docker-compose.new.yml:77:      - API_BASE=http://server:8080
web/apps/site/server.ts:243:  const apiBase = process.env.API_BASE ?? "http://127.0.0.1:8080"
$ grep -rn 'API_INTERNAL_URL' server deploy web
server/cmd/sjtuow/main.go:97: (仅赋值，无其他引用)
$ grep -rhoE '^func Test[A-Za-z0-9_]+' server --include='*_test.go' | wc -l
61
```

路由计数（Python 扫描 `server/internal/**/*.go` 非测试、非 `platform/api` 文件中的 `api.Get/Post/Patch/Delete` 调用，按第 3 个参数统计门）：

```text
总数 129
accounts/accounts.go 46；content/content.go 28；tournaments/tournaments.go 19；
backoffice/backoffice.go 17；accounts/teams.go 9；platform/media/media.go 7；apikeys/apikeys.go 3
门：api.Member 31、api.Public 21、api.Superuser 19、
    cap 30、pagesCap 10、adminEnter 5、catsCap 4、api.Cap(...) 8、reg(=api.Feature) 1
    api.Verified 0
```

`git status --short`（提交前）：

```text
 M docs/README.md
 M docs/development.md
 M docs/rewrite-research/12-architecture.md
 M handoff/STATUS.md
?? handoff/archive/status-recent-382-to-379.md
?? handoff/rounds/386-architecture-doc-sync/
```

## 设计偏差

- 本轮按用户授权跨路径修改了 GPT 归属的 `docs/rewrite-research/12-architecture.md`；只追加「386 实现核对」段落/新 5.17 和修订记录，原规划文字保留，没有重写历史章节。
- 没有改 `docs/api-reference.md` 与 `web/packages/api/src/gen/`：前者是 `apigen` 生成物且头部仍宣称查询预算，需要改 `server/cmd/sjtuow/main.go` 的生成文案后用 Go 工具链重新生成；后者本轮内容不受影响，未手改。
- 没有改 `docs/design.md`、`docs/design-next.md`、调研 00–11。

## 未完成 / 顺带发现 / 需要确认

- **未验证**：本机无 `go` 命令，未运行 `go test ./...`、`sjtuow apigen`、`scripts/check.sh`、跨容器 `flock` 压测；本轮只有静态阅读与 grep/Python 文本计数。文档改动不涉及可编译代码，预计不影响 CI，但 CI 结果以推送后的 GitHub Actions 为准。
- **顺带发现（未修，留待后端轮次）**：
  1. `docs/api-reference.md` 头部声称「关键列表接口显式声明 `api.Budget(n)` 查询上限」，实际 0 条路由调用 `api.Budget`；应在 `cmd/sjtuow/main.go` 改文案并重生成。
  2. `deploy/rehearse.sh:55` 调用 `sjtuow rulecheck --repo`，当前二进制没有 `rulecheck` 子命令，演练脚本这一步会失败。
  3. `server/tools/` 是空目录，变异测试与 `rulecheck` 都未实现。
  4. 15 节 245/246 记录了历史上用过 `sjtuow import` 做存量迁移，但当前子命令表无 `import`；本轮未追查移除经过，只在 5.1/5.17 记录现状。
  5. `API_INTERNAL_URL` 在 Go 配置中读入但未使用；SSR 实际读 `API_BASE`。

## 改动文件

- `docs/rewrite-research/12-architecture.md`
- `docs/README.md`
- `docs/development.md`
- `handoff/STATUS.md`
- `handoff/archive/status-recent-382-to-379.md`
- `handoff/rounds/386-architecture-doc-sync/request.md`
- `handoff/rounds/386-architecture-doc-sync/report.md`
- `handoff/rounds/386-architecture-doc-sync/review.md`
