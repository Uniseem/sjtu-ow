# 开发与验收

运行检查、构建或变异验证前读对应小节。机器连接与操作边界见 [operations.md](operations.md)。

## 验收纪律

所有编译和测试先走测试机，单条 Go 命令也一样；只有测试机连不上才可本机兜底，报告写明原因。所有检查放助手工具的后台任务，日志写文件；等候时继续独立工作，不用 sleep 循环轮询。测试机同一时间只跑一组。报告只引用真实输出，没跑的写「未验证」。

**新加的每条规则都要有「拆掉它就会红」的测试。** 039–042 轮的变异测试发现，绿灯的测试经常根本没测到它该测的东西。写完测试，把对应的检查改坏跑一遍，确认会红，再改回来。批量检查（旧站守卫，脚本在 `old` 分支）可以用 `handoff/rounds/181-soft-guards/mutate_guards.py`（042 那份加上了 `comments`、`search`，181 起 `--soft` 只跑「`messages.error` / `add_error`」式的软拒绝；全部 254 个硬拒绝 3 个并行约 70 分钟，在测试机上单独开一个工作树后台跑，别占 `remote-check.sh` 的锁；软拒绝 26 个约 20 分钟，可以直接 `remote-check.sh run`）

## 工具链与整组内容

**新栈的命令和检查**：在 `server/` 目录里 `gofmt -l .`（应为空）、`go vet ./...`、`staticcheck ./...`、`govulncheck ./...`、`go test ./...`；已并进 `scripts/check.sh`，由编译 VPS 上的整组执行。不用 `golangci-lint`（GPL-3.0，AGENTS.md 的依赖限制）。当前最低 Go **1.26.12**（311 起 `server/go.mod` 要求）。308 的 CI 在 1.26.10 检出 GO-2026-6859，最低版本与镜像编译阶段一并升级；311 升级到 1.26.12，1.26.8–1.26.11 的验证记录保留在历史轮次。项目工具链在 worker 的 `/srv/build/sjtu-ow/`：`go/`、`node24/`（302 为 24.22.2）、`gobin/`（staticcheck v0.8.1、govulncheck v1.8.0）、`gopath/ gocache/ gomodcache/`。准备脚本见 [302](../handoff/rounds/302-admin-visual-cleanup/prepare-worker.sh)，机器选择见运维文档。`remote-check.sh` 将这些工具放进 PATH；系统工具链不改。Web 使用 `pnpm install --frozen-lockfile`、`pnpm test`（pnpm 11.20.0），执行事实以 `scripts/check.sh` 和 CI 为准。

整组还运行 `sjtuow apigen` 并比较 `web/packages/api/src/gen/`，命令的执行事实以仓库 [check.sh](../scripts/check.sh) 和 [CI](../.github/workflows/ci.yml) 为准。下列逐项命令用于理解整组，不构成本机执行授权。

## 整组入口

从仓库根目录在助手后台任务运行 `bash scripts/remote-check.sh`，这是每轮提交前的入口。先按 [运维文档](operations.md#测试机) 和机器管理仓库选择当前编译 worker，设置 `CHECK_HOST` 为其 SSH 别名、`CHECK_DIR=/srv/build/sjtu-ow`；脚本的旧默认别名不再可用。它同步工作区后执行 worker 上的 `scripts/check.sh`。Django 本地启动见 [旧站手册](legacy-guide.md)「本地开发」（旧站代码在 `old` 分支），不属于当前整组。

每轮提交前必须全绿（和 CI 一致，229 起只跑新栈）：

```bash
cd server
test -z "$(gofmt -l .)"
go vet ./...
staticcheck ./...
govulncheck ./...
go test ./...
cd ../web
pnpm install --frozen-lockfile
pnpm test
```

现行站冻结。pytest、ruff、迁移、生产配置、错误页、Docker 镜像不进每次推送，测试机上的整组也不跑。前端这一段要先有 `node24/bin` 在 PATH 最前。

## 本地管理密钥与 MCP（335 起）

本地预览要用管理功能：`sjtuow admin-key` 在 `DATA_DIR` 下写 `admin-api-key`，之后带 `Authorization: Bearer <该文件内容>` 调用接口或连 `http://127.0.0.1:3000/api/mcp`（3000 端口的 SSR 会把 `/api/*` 原样转给 Go）。个人密钥在后台「API 密钥」页生成（后台 SPA 本地要经模拟 Caddy 的转发访问）。MCP 是无状态 JSON-RPC：`initialize` → `tools/list` → `tools/call`；测试见 `server/internal/mcp/mcp_test.go`。

## 测试机与 Caddy

**检查在测试机上跑**（2026-10-04 起，见 [机器与运维](operations.md)）：

```bash
bash scripts/remote-check.sh                  # 整组，和 CI 一样（scripts/check.sh）：只跑新栈
bash scripts/remote-check.sh run bash e2e/caddy/smoke.sh   # 改了 Caddy（263）
bash scripts/remote-check.sh run bash e2e/caddy/smoke.sh   # 改了 Caddy（263）
bash scripts/remote-check.sh attach           # 本机这边断了，接着看最近一次
```

## 旧站生成资源（旧站代码在 `old` 分支）

改了错误页模板或 `static/css/error.css` 后跑 `uv run python manage.py render_error_pages` 并提交 `deploy/error_pages/`。改了 `core/placeholders.py`（占位图的画法和动画）后跑 `uv run python manage.py render_placeholders` 并提交 `static/img/placeholders/`。换了校徽文件 `static/img/sjtu-emblem.svg` 后跑 `uv run python manage.py render_emblem_layers` 并提交两张图层。改了网站图标的画法（`core/icons.py`，171 起，照 `static/img/favicon.svg` 的形状）后跑 `uv run python manage.py render_icons` 并提交 `static/img/` 下的 `favicon.ico`、`apple-touch-icon.png`、`icon-192.png`、`icon-512.png`；只改 SVG 不会自动跟着变。改了邮件页头的图（`core/email_art.py`，200 起：站点标志反色、两道山脊，照站点的地平线和图标的数字画）或者它借用的地平线、图标数字后跑 `uv run python manage.py render_email_art` 并提交 `static/img/email/`；信里的图是随信内嵌的（`core.mail.LetterMessage`），邮箱不显示 SVG。改了 `locale/` 下的 `.po`（后台中文，117 起）后跑 `uv run python manage.py compile_translations` 并提交 `.mo`。

## 旧站分层（旧站代码在 `old` 分支）

仅用于获用户授权的旧站修复，旧站冻结范围见 [OWNERSHIP](../handoff/OWNERSHIP.md)。

**分层**（设计 17.3）：业务逻辑写在各应用的 `services.py`；状态字段只能通过 service 函数改；邮件用 `transaction.on_commit` 入队；功能权限统一走 `accounts.permissions.can_use()`
