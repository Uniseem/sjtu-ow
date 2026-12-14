# 开发与验收

运行检查、构建、浏览器验收、截图或变异验证前读对应小节。机器连接与操作边界见 [operations.md](operations.md)，新栈前台的完成标准见 [frontend-migration.md](frontend-migration.md)。

## 验收纪律

所有编译和测试先走测试机，单条 Go 命令也一样；只有测试机连不上才可本机兜底，报告写明原因。所有检查放助手工具的后台任务，日志写文件；等候时继续独立工作，不用 sleep 循环轮询。测试机同一时间只跑一组，对拍别连续重复排队。报告只引用真实输出，没跑的写「未验证」。

**新加的每条规则都要有「拆掉它就会红」的测试。** 039–042 轮的变异测试发现，绿灯的测试经常根本没测到它该测的东西。写完测试，把对应的检查改坏跑一遍，确认会红，再改回来。批量检查可以用 `handoff/rounds/181-soft-guards/mutate_guards.py`（042 那份加上了 `comments`、`search`，181 起 `--soft` 只跑「`messages.error` / `add_error`」式的软拒绝；全部 254 个硬拒绝 3 个并行约 70 分钟，在测试机上单独开一个工作树后台跑，别占 `remote-check.sh` 的锁；软拒绝 26 个约 20 分钟，可以直接 `remote-check.sh run`）

## 工具链与整组内容

**新栈的命令和检查**：在 `server/` 目录里 `gofmt -l .`（应为空）、`go vet ./...`、`staticcheck ./...`、`govulncheck ./...`、`go test ./...`；已并进 `scripts/check.sh`，由编译 VPS 上的整组执行。不用 `golangci-lint`（GPL-3.0，AGENTS.md 的依赖限制）。当前最低 Go **1.26.11**。308 的 CI 在 1.26.10 检出 GO-2026-6859，最低版本与镜像编译阶段一并升级。1.26.9 和 1.26.10 的验证记录保留在历史轮次。项目工具链在 worker 的 `/srv/build/sjtu-ow/`：`go/`、`node24/`（302 为 24.22.2）、`gobin/`（staticcheck v0.8.1、govulncheck v1.8.0）、`gopath/ gocache/ gomodcache/`。准备脚本见 [302](../handoff/rounds/302-admin-visual-cleanup/prepare-worker.sh)，机器选择见运维文档。`remote-check.sh` 将这些工具放进 PATH；系统工具链不改。Web 使用 `pnpm install --frozen-lockfile`、`pnpm test`（pnpm 11.20.0），执行事实以 `scripts/check.sh` 和 CI 为准。

整组还运行 `sjtuow apigen` 并比较 `web/packages/api/src/gen/`，命令的执行事实以仓库 [check.sh](../scripts/check.sh) 和 [CI](../.github/workflows/ci.yml) 为准。下列逐项命令用于理解整组，不构成本机执行授权。

## 整组入口

从仓库根目录在助手后台任务运行 `bash scripts/remote-check.sh`，这是每轮提交前的入口。先按 [运维文档](operations.md#测试机) 和机器管理仓库选择当前编译 worker，设置 `CHECK_HOST` 为其 SSH 别名、`CHECK_DIR=/srv/build/sjtu-ow`；脚本的旧默认别名不再可用。它同步工作区后执行 worker 上的 `scripts/check.sh`。Django 本地启动见 [旧站手册](legacy-guide.md)「本地开发」，不属于当前整组。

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

## 前台浏览器

Web整组的 `pnpm test` 先执行 `pnpm typecheck`（`vue-tsc --noEmit`），统一 `web/tsconfig.json` 的strict/strictTemplates覆盖site、UI/shared/API和TS配置/测试；只有node_modules及构建产物不作源文件入口。`vue-tsc 3.3.12`/TypeScript 6.0.3/Node开发类型固定在锁文件；保留pnpm发布保护，不加最低发布时间豁免。单独验类型仍经 `remote-check.sh run bash -c 'cd web && pnpm typecheck'` 后台运行。

**前台 SSR 在真浏览器里过一遍**（233 起）：`bash scripts/remote-check.sh run bash -c 'cd web/apps/site && node browser-check.mjs /usr/bin/chromium'`（本机 Chrome 就把路径换成 `/Applications/Google Chrome.app/...`）。它起桩 API 和生产 SSR 服务（`STRICT_CSP=1` 时服务自己加 CSP 响应头）、用 CDP 驱动无头 Chromium 走激活、严格 CSP 零违规、SPA 换页、主题、右键菜单、无脚本横幅、404；要在跑它的前一步先构建（整组里 `pnpm test` 就构建了）。改了前台入口、壳或这些行为后跑一次；截图落在仓库检出里（gitignore 了）。

## 新旧对拍与 Caddy

截图在字体就绪并经过绘制帧后采集，避免长中文页字体切换造成仅一个组合的字形/行距差异；282有真实延迟字体探针，删掉等待会失败。单次截图异常与专项复验分别记录，保留原始失败结果，不能把多次执行合称同一次全绿。

**和旧站逐页对拍**（264 起，`docs/frontend-migration.md` 9.2）：`bash scripts/remote-check.sh run bash e2e/parity/run.sh [--only=前缀,…] [--wide] [--strict]`。旧站用 `scripts/screens.py` 的种子数据建临时库，新站 `sjtuow import` 同一个库、`import-media` 同一个媒体目录、`session` 发会话，按正式站的样子跑（Go + SSR 生产构建 + 真 Caddy 容器），逐个「地址 × 身份」比状态、标题、正文、链接、表单、坏图、截图像素差；报告在测试机 `/tmp/sjtu-ow-parity/out/`。约 6 分钟，不进整组；做完一组页面时用 `--only=那一组 --strict` 证明「对拍通过」。改了 Caddy 跑 `e2e/caddy/smoke.sh`（263）。

账号专项加 `--accounts --wide --strict`：14 地址 × 访客、成员、队长、三类非超管干部、超管。验证码/重置的视觉上下文逐页新建，旧站截图限流桶逐页重置，不能算真实收信或限流旅程。200 页跑四组合并收集浏览器异常/CSP/500；工具在正式比较前用真实浏览器负向探针验证异常收集器。跳转核对状态和实际 Location（查询编码等价可，外部源/next 改变不可），不跟去尚未验的目标页；设密码入口仅允许 frontend-migration.md 第10节第5件已批准的精确301差异并在报告列明。上一临时目录移到同级 `sjtu-ow-parity-prev-*` 保留数据库和报告。

**这组检查在测试机上跑**（2026-10-04 起，见 [机器与运维](operations.md)）：

```bash
bash scripts/remote-check.sh                  # 整组，和 CI 一样（scripts/check.sh）：只跑新栈
bash scripts/remote-check.sh run uv run python handoff/rounds/NNN-名字/mutate.py
bash scripts/remote-check.sh attach           # 本机这边断了，接着看最近一次
```

## 旧站截图与旅程

**登录后的页面截图**（146 起）：`bash scripts/remote-check.sh run uv run python scripts/screens.py 375`（宽度可换，比如 1280）。在测试机上用临时数据库建一套测试数据（成员、队长、战队、个人赛、整队赛、内战），起开发服务器，在服务器里直接给测试用户生成会话（不输入任何密码），用无头 Chromium 截个人中心、战队、赛事、内战等页面的整页图到 `/tmp/sjtu-ow-screens/out/`，再 `scp "sjtu-ow-test:/tmp/sjtu-ow-screens/out/*.png" 本机目录` 拿回来看（`sjtu-ow-test` 是本机 SSH 别名，见 [机器与运维](operations.md)）。测试机上装了 `chromium` 和 `fonts-noto-cjk`；截图里文件选择框写「Choose File」是无头浏览器的语言，不是网站的问题。要加页面就改脚本里的 `PAGES`

**在真浏览器里走一遍新人的第一晚**（168 起）：`bash scripts/remote-check.sh run uv run python scripts/journey.py`。同样在测试机上建临时站点（用 `screens.py` 的种子数据），起开发服务器和 worker，用无头 Chromium 真的填注册表单（只在这个临时站点上用测试值）、从 worker 打到控制台的邮件里读验证码、验证、加游戏 ID 和联系方式、报内战、申请战队，最后看首页「我的安排」。浏览器报的错误、未捕获的异常、内容安全策略的拦截都打印出来并算失败，有一步没走通就退出码 1。测试直接调 Django 看不到的东西（脚本被拦、按钮没反应、区块没填上）靠它发现；改了这几个页面的表单或脚本后跑一次。**`journey.py pages`**（169 起）把项目自己的每个地址以访客、成员、站长（后台只用站长）在浏览器里打开一遍，报出浏览器报错和 500 的页面；后台拖拽编队、拖拽分队这类脚本多的页面只有它看得到。改了前端脚本或后台页面后跑一次。**`journey.py admin`**（170 起）走干部那一晚：再报 10 个人，在分队页勾满 10 人、生成分队、用卡片按钮把一人移到缓冲区再移回、保存；在队伍编排页用卡片按钮把 3 个散人编进新队伍、起名、保存。改了 `static/js/scrim-split.js`、`tournament-teams.js` 或这两个页面后跑一次

它把工作区（**包括没提交的改动**，不碰暂存区）做成一个提交、打成 git bundle 传上去，测试机检出的就是本机现在的样子（换行是 LF）。检查在服务器上脱离连接跑，本机每 3 秒取一次日志，退出码就是检查的结果；同一时间只跑一个，后来的排队。整组内容以 `scripts/check.sh` 为准；旧站 pytest 分片和 Docker 构建不在当前整组里。**所有编译、测试和检查只在编译 VPS 上运行**（用户 2026-11-09 重申并更新 AGENTS）：新栈单条 `go test`、`go build` 和格式检查也走 `remote-check.sh run`。旧入口失效时按机器管理仓库查当前编译 worker，不在本机兜底。

**所有测试和检查都放到后台跑，别让对话卡住**（用户 2026-10-07：「所有的测试都后台运行，不要被卡住」）：`remote-check.sh` 整组、单条 `run`、变异脚本、`journey.py`、截图、真环境演练，一律用助手工具的后台运行（Claude Code 的 `run_in_background`），输出写到文件，跑完等完成通知再读结果；等的时候接着做不依赖结果的事（写报告、改文档、准备下一步）。不要前台阻塞地等，也不要用 `sleep` 循环轮询。几个检查有先后依赖时，串成一条后台命令按顺序跑（测试机同一时间只跑一个，后来的本来就排队）

## 旧站生成资源

改了错误页模板或 `static/css/error.css` 后跑 `uv run python manage.py render_error_pages` 并提交 `deploy/error_pages/`。改了 `core/placeholders.py`（占位图的画法和动画）后跑 `uv run python manage.py render_placeholders` 并提交 `static/img/placeholders/`。换了校徽文件 `static/img/sjtu-emblem.svg` 后跑 `uv run python manage.py render_emblem_layers` 并提交两张图层。改了网站图标的画法（`core/icons.py`，171 起，照 `static/img/favicon.svg` 的形状）后跑 `uv run python manage.py render_icons` 并提交 `static/img/` 下的 `favicon.ico`、`apple-touch-icon.png`、`icon-192.png`、`icon-512.png`；只改 SVG 不会自动跟着变。改了邮件页头的图（`core/email_art.py`，200 起：站点标志反色、两道山脊，照站点的地平线和图标的数字画）或者它借用的地平线、图标数字后跑 `uv run python manage.py render_email_art` 并提交 `static/img/email/`；信里的图是随信内嵌的（`core.mail.LetterMessage`），邮箱不显示 SVG。改了 `locale/` 下的 `.po`（后台中文，117 起）后跑 `uv run python manage.py compile_translations` 并提交 `.mo`。

新栈的错误页样式（328 起）是 `web/packages/styles/error.css`（镜像里放到 `/static/css/error.css`），新栈维护页是 `deploy/error_pages_new/maintenance.html`，其中的内联样式是 `error.css` 去掉字体声明后的副本；改了 `error.css` 要同步维护页，`web/styles.test.mjs` 会比对两者。上面那条旧站命令只管旧站。

## 旧站分层

仅用于获用户授权的旧站修复，旧站冻结范围见 [OWNERSHIP](../handoff/OWNERSHIP.md)。

**分层**（设计 17.3）：业务逻辑写在各应用的 `services.py`；状态字段只能通过 service 函数改；邮件用 `transaction.on_commit` 入队；功能权限统一走 `accounts.permissions.can_use()`

## 收尾批次检查去重（295）

同一源码快照整组只跑一次，预算已由 site test 执行，不另跑；只有源码修复后才重跑受影响专项与最终整组。根级 Web 测试复用 site test 构建的样式后再验样式断言，不重复构建。历史全域变异按本轮改动风险选择，不例行重放所有轮次；权限、隐私、并发与数据恢复回归仍保留。完整对拍、账号边界、两引擎旅程和真实旧库演练各自覆盖不同风险，不能以单测替代。

后台视觉矩阵按收尾规格的访客、错标签干部、有权限干部、超管四类选择适用身份；超管专属页三类。本人数据、文章字段及手册按角色变化的页保留七身份，前台七身份不缩，Go完整权限回归不缩。仅去掉相同403文档的重复截图。

## 本批剩余验收范围（299 用户决定）

2026-10-14 用户连续要求减少剩余验证至约一成、进一步取消非必要项，最后明确本轮「不用执行，只要改文档和状态然后 push 即可」。本节覆盖本批收尾与295去重规则中冲突的要求，不改变后续新功能的长期验收规则。当前执行状态和已有证据只维护在 [STATUS](../handoff/STATUS.md)。

剩余只保留**一次 WebKit 操作检查**，直接准备虚构测试数据，不重走注册十人或完整后台旅程：

1. 分队结果可以复制，或完整选中文字供手动复制。
2. 保存编队后能进入待发信页，确认后返回，保存结果仍在。
3. 新文章自动保存并更新网址后，正文和并排预览保持，再编辑仍能保存并发布。

以下追加验收取消，不再作为本批收口或割接前置条件：完整前后台对拍矩阵、后台42行逐页复拍、双引擎完整旅程、额外颜色/尺寸/身份组合、Web离页变异、零散页面补证、第二次真实旧库演练，以及多真实邮箱、外部网络、新机器恢复与外部监控专项。不为执行保留的操作检查重新运行已通过的账号、新人、组件、接口、Caddy、预算或全域变异。

已通过的证据沿用；未跑、未复验的内容保留原结论，不改成通过。本批完成只能描述为「按用户缩减范围完成」，不能称全部页面/全量验收通过。保留操作检查发现的实际失败仍须修复；如后续改业务代码，只验受影响操作并核对改后精确SHA的自动CI，不另排重复整组。

本轮只改文档与状态，不启动上述保留检查，不运行编译、测试、截图、变异或演练，不访问服务器；提交前不另跑整组。推送后读取自动CI状态，不手动触发工作流。以后执行保留检查仍须按本文件在测试机后台运行、日志落文件。

正式站部署授权、磁盘安全门、真实数据保护，以及实际割接时的导入、对账和健康检查保留。当前上线阻塞见 STATUS，减少验收不等于获得部署授权或放宽数据安全要求。
