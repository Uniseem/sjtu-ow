# 312 实现报告

## 结论

已完成推送、远端 CI 校验、Linux `amd64` 生产镜像构建与 BeroHost-DE 正式发版，公网及生产健康复验全部通过（自查通过）。

## 上线

1. **GitHub Actions CI 与镜像构建**：
   - `main` 提交 `e19ec16d68a3491b62e42a0bafbfd3705506d09a` 的 `CI`（Run [`48951281278`](https://github.com/Uniseem/sjtu-ow/actions/runs/48951281278)）`go` 与 `web` 全作业通过。
   - 临时发布构建分支（已删除）Run [`48951528442`](https://github.com/Uniseem/sjtu-ow/actions/runs/48951528442) 通过 Go 门禁、`apigen`、`pnpm test`、Linux Chrome 前台 `browser-check.mjs` 与后台 `apps/admin/browser-check.mjs` 以及 `amd64` 镜像构建，制品 `sjtu-ow-312-e19ec16.tar.gz` 校验和 `OK`：
     - `sjtu-ow-next-server:312-e19ec16`：`sha256:cb83284d224eb5070761b822ba340d6546655125ba8cc7aae758ff2caff3a63b`（`amd64`，`sjtuow.source=8b465bfd3c7e036d76d1fc037ee0f8b0373e5c1c`）
     - `sjtu-ow-next-web:312-e19ec16`：`sha256:81039f0f5e253cad18f0a8cc805a8cb16757421a170455f57400ea5ea0c3ef61`（`amd64`，`sjtuow.source=dbc3bf92ae99f348a8308b128b9aa3017c7ced50`）
2. **BeroHost-DE 备份与升级**：
   - 核对真实 Compose `/etc/contabo-apps/sjtu-ow-next.compose.json`、`proxy` 容器 ID `2fb2f365aed14bdd0f9a0ff927b25febc09f2b3350836b4f054df178e191bc86`、DB inode `524564` 与升级前 schema `37`。
   - 备份现行生产库与媒体至 `/root/sjtu-ow-backups/release-312-20261212-082216/current-data.tar.gz`（`106,388,293` 字节，SHA256 `132926c6c4f913e0f86c30baf1d2081abcffc2f7579ff08f05eb6d64ee19f360`，851 条目）及 `rollback.compose.json`，原 `310-7ca773f` 镜像补打 `pre-312-20261212-082216` 标签保留。
   - 于 UTC `2026-12-12T08:24:16Z`（北京时间 `16:24:16`）仅替换 `web`、`server`、`worker` 三处镜像引用并先 `SIGTERM` 停止旧 worker；等待 120s 租约自然过期后，新 worker（`6c5ef0dad38018e5`）于 UTC `2026-12-12T08:26:21.890304Z`（北京时间 `16:26:21`）接管心跳（随后持续更新至 `08:26:49Z`）。
   - `reconcile` 全部 `[PASS]`（`integrity_check` / `foreign_key_check` 通过），`http://127.0.0.1:22887/healthz` 四项全 `ok`，数据库升至 schema `38`（`00038_show_contacts`），DB inode `524564` 与业务计数（`users: 1, game_accounts: 1, contacts: 1, site_pages: 3, images: 479, member_groups: 1`）完全保留，`proxy` 容器未重建，`/` 可用空间 `58G`（使用率 `70%`）。
3. **公网复验（`https://sjtu.ow-shanghaiuniversity.com`）**：
   - `/`、`/tournaments/`、`/news/`、`/teams/`、`/members/`、`/api/members`、`/admin/` 均返回 `200`，`/scrims/` 返回 `301 -> /tournaments/`；`/members/` HTML 含 `c-mgrid` 与 `c-tone-hue-`。
   - 无头 Chrome 1280px 桌面端与 375px 移动端访问 `/members/` 均确认 `js-ready`、1 张横向渐变宽卡、`inlineStyles: 0`、`overflow: false`、`csp: []`、`err: []`。未代做真实账号第三方 OAuth 登录。

## 逐条结果

1. **设计文档先行更新**：
   - 更新 `docs/design-next.md` 与 `docs/design-details.md`（4.2、4.4、4.6、4.7 节），明确成员展示与个人页页头采用「全幅背景图 + 边缘自动取色深邃电影感暗调渐变」与多选位置/段位新规则。
2. **CSP 安全的自动取色与 CSSOM 引擎**：
   - 新增 `web/apps/site/src/card-tone.ts`：客户端通过 `48×48` 离屏 Canvas 按区域（`bottom` / `left` / `all`）加权采样图像边缘主色，`normalizeDeepTone` 统一压深至 WCAG 高对比暗色阶（相对亮度 `≤ 0.055`），再经同源外部样式表 `sheet.insertRule` 注入 `[data-tone="..."] { --tone-bg: rgb(...); }`，全程零内联 `style` / `:style`，兼容 `style-src 'self'`；首屏 SSR 及无头像成员由 `hue-1`–`hue-5` 预置 `.c-tone-hue-*` 零闪烁兜底。
3. **混合构图卡片与个人主页横幅**：
   - `web/packages/styles/input.css` 新增 `.c-mgrid--poster` / `--wide`、`.c-mcard--poster`（4:5 竖向海报卡自下而上 6 段渐变）、`.c-mcard--wide`（X/Twitter 文章式左文右图 7 段横向渐变卡 + 右上角磨砂编号角标）与 `.c-stage.c-stage--member:not(.c-stage--plain)`（桌面头像偏右并双向渐变融于背景，保留双层山脊天际线）。未修改 `.c-roster`、`.c-person` 与 `@theme` 色板。
   - 重构 `MemberCard.vue`、`Members.vue`、`MemberDetail.vue` 并新增 `MemberWideCard.vue`：分组用竖向海报卡、全部成员用横向宽卡；去除 `compact` 限制以完整展示全部所选位置；无分组或筛选态隐藏冗余/死锚点导航；锚点升级 `scroll-mt-24` 避让 64px 顶栏；位置筛选、卡片及面包屑均改用 `<SLink>`。
4. **段位与后端口径修复**：
   - `web/apps/site/src/team-domain.ts` 补齐 `rankStrength()`（对齐 Go 端翡翠分值顺序），无 `main_role` 时多选位置平权并自动选取已选/全局最高有效段位。
   - `server/internal/accounts/accounts.go` `MemberDetail` 分组查询补齐 `AND g.name<>''` 与列表口径对齐（非测试 Go 代码总计 `17,643` 行 ≤ `17,644` 行上限）。
5. **单测补充**：
   - 新增 `web/apps/site/src/member-showcase.test.ts`，覆盖 `memberPlay()` 翡翠/回退规则、`card-tone.ts` 亮度钳制与边缘采样区分，以及 `/members/` 与 `/members/<id>/` SSR 渲染与零内联样式。

## 本地验收输出

- **Go 整组**：`gofmt -l .` 为空、`go vet ./...`、`staticcheck ./...`、`govulncheck ./...`（0 漏洞）、`go test ./...`、`go run ./cmd/sjtuow apigen` + `git diff --exit-code -- ../web/packages/api/src/gen` 全部退出 `0`。
- **Web 整组**：
  - `vue-tsc --noEmit` 通过；
  - `pnpm --filter @sjtu-ow/styles build` 通过；
  - `pnpm --filter @sjtu-ow/site exec vitest run --maxWorkers=2` 17/17 文件通过（含 `guards.test.ts` 10/10 与 `member-showcase.test.ts`；注：本机重负载下默认高并发曾使 `handle.test.ts`/`personal.test.ts` 出现 5s 冷导入超时，`--maxWorkers=2` 下全部通过）；
  - `pnpm --filter @sjtu-ow/site build` 与 `node budget.mjs` 通过（`BUDGET-OK`：HTML `3268` + CSS `21822` + JS `72617` = `97707` 字节 ≤ 300KB/120KB）；
  - 根级 `vitest run`（`styles.test.mjs` 7/7 + `client.test.ts` 13/13）与 `@sjtu-ow/admin test` 通过。
- **浏览器回归与视觉实测**：
  - `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` 通过（`COMMENTS-BROWSER-CHECK 23/23`、`BROWSER-CHECK-OK`，零 CSP 违规、水合零替换）。
  - 在 `STRICT_CSP=1` 生产构建下以无头 Chrome 分别对接本地 Go 服务（`127.0.0.1:49493`）与含分组/彩色头像桩数据实测 `/members/`（桌面 1280px 浅深色、手机 375px、位置筛选 SPA）及 `/members/<id>/`：动态取色 `--tone-bg` 正常更新（如 `mp-101` `rgb(88, 35, 25)`、`mp-102` `rgb(21, 66, 74)`、`mp-103` `rgb(41, 25, 88)`），`inlineStyles: 0`、`csp: []`、`errors: []`、`overflow: false`。

## 改动文件

- `docs/design-next.md`、`docs/design-details.md`
- `server/internal/accounts/accounts.go`
- `web/packages/styles/input.css`
- `web/apps/site/src/card-tone.ts`
- `web/apps/site/src/components/MemberCard.vue`、`web/apps/site/src/components/MemberWideCard.vue`
- `web/apps/site/src/pages/Members.vue`、`web/apps/site/src/pages/MemberDetail.vue`
- `web/apps/site/src/team-domain.ts`、`web/apps/site/src/member-showcase.test.ts`
- `handoff/rounds/312-f-member-showcase-redesign/{request,report,review}.md`、`handoff/STATUS.md`
