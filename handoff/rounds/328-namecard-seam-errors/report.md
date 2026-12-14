# 328 实现报告

## 结论

完成。自查通过，未部署；正式站仍为 312-e19ec16。本轮含一个数据库迁移（`00039_namecard`），部署时随 Go 服务自动执行。

## 逐条结果

1. **设计文档先行**：`docs/design-next.md` 加 328 变更记录与「接缝收敛、错误页与自选名片背景（328）」3 条；327 第 7 条注明已由 328 改。
2. **接缝收敛**：删掉栏目页头（活动、新闻、成员、战队）、活动页精选区、文章与活动页头、成员主页、首页活动区底部与战队区顶部的接缝元素，紧凑页头去掉自身边框与两个伪元素画的台阶，删除不再使用的 `c-seam--down` 样式。全站只剩首页首屏与活动舞台交界一处。新增守护测试：模板里 `class="c-seam` 只能出现在 `pages/Home.vue` 一次。
3. **错误页**：
   - 新增 `web/packages/styles/error.css`：与前台同款的浅色悬浮条（品牌）、压暗主视觉作底的海军蓝整页、冷灰数字错误码、白色标题、交大红主按钮与白色次按钮（悬停/按下/白色焦点框）、页脚两段声明。
   - `deploy/Dockerfile.web` 不再拷贝旧站冻结的 `static/css/error.css`，改把新文件放到 `/app/static/css/error.css`；地址 `/static/css/error.css` 不变，SSR、Go、后台三处生成方不改引用；`server.ts` 本地运行时优先读新文件。
   - 新增新栈专用维护页 `deploy/error_pages_new/maintenance.html`（内联的是 `error.css` 去掉字体声明的副本，因维护页策略只放开内联样式与同源图片），`docker-compose.new.yml`、`e2e/caddy/smoke.sh`、`e2e/journeys/rehearsal_pages.py` 改用它；旧站 compose 与 `deploy/error_pages/` 不变。新增测试比对维护页内联样式与 `error.css`，并检查镜像不再拷贝旧文件。
   - 错误文档（`shared/src/error-page.ts` 与 Go `api.LegacyErrorPage`）：页脚「·」改为两段 `<span>`，主题色改为单一海军蓝；文案不变。
   - 目检时把最初「压在标题下的暗色大号背景数字」改为可读的冷灰数字（设计检测报 1.5:1 低对比，也属于套路化的 404 做法）。
4. **自选名片背景**：
   - 素材：收录官网 41 位英雄页的标准英雄横幅（1200 宽名片图、400 宽缩略图；原 10 张按同参数重新转码），`banners/` 合计约 1.0 MB；`THIRD_PARTY_NOTICES.md` 同步。
   - 后端：迁移 `00039_namecard.sql`（`users.namecard TEXT NOT NULL DEFAULT ''`）；`accounts.NamecardBanners` 白名单与 `ValidNamecard`；个人资料读取与版本化保存支持 `namecard`，名单外的值报字段错误「请选择列表中的名片背景。」且不改原值；成员墙、成员主页名片与文章作者投影带 `namecard`；注销匿名化时清空；个人数据导出随 `User` 结构自动包含。`sjtuow apigen` 重新生成（类型文件新增字段，接口手册无字段级变化）。
   - 前台：`pictures.ts` 的 `HERO_BANNERS` 改为与后端同序的 41 个标识，`heroBanner(id, chosen)` 只接受名单内的选择，否则按编号自动分配；个人资料页新增「名片背景」分区（`NamecardPicker.vue`：当前名片实时预览 + 「自动分配」与 41 张缩略图单选，选中项交大红描边，键盘焦点可见），保存走现有自动保存；成员名片、成员主页页头、文章作者名片使用所选背景。
   - 接口变化为兼容添加字段，页面原有字段不变。

## 验收输出

本机运行，Node v22.24.0，Go 1.26.12。

- `cd web && pnpm test`：退出码 0。站点 `Tests 201 passed (201)`；`首页壳 gzip：HTML 2826 + CSS 25259 + JS 68325 = 96410 字节`；根 `Tests 21 passed (21)`；后台 `Tests 9 passed (9)`。改 `error.css` 后单跑 `styles.test.mjs`：`Tests 8 passed (8)`。
- `node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：退出码 0，`BROWSER-CHECK-OK`（含 404 页加载 `error.css` 的检查）。
- Go 段：`gofmt -l .` 为空（修正过一处对齐）；`go vet ./...`、`staticcheck ./...` 通过；`go test -count=1 ./...` 15 个包全部 ok；`govulncheck ./...` 已运行，本轮未加依赖。
- 变异验证：`ValidNamecard` 改为恒真 → `TestNamecardChoiceIsValidatedAndShownOnTheCards` 失败（`../../etc/passwd` 被保存），已还原；在新闻页头加回一处接缝 → 接缝守护测试失败，已还原。
- 本地端到端（临时库迁移到版本 39；本地无 Caddy，用 Playwright 把浏览器的 `/api/` 请求转给 Go）：在个人资料页点选「天使」→ PATCH 200、`saved:["namecard"]`、状态「已保存」；刷新后仍选中；`/members/` 名片与 `/members/1/` 页头都换成天使横幅；再选「自动分配」恢复。
- `impeccable detect --json --changed`：`[]`（修正错误码对比度后）；`/`、`/news/`、`/members/`、`/members/1/` 在 1440×900 与 390×844 实时扫描均 `0 findings`（检测工具对 404 页不出结论）。
- 截图目检：首页、新闻页、文章页、关于页（只剩首页一处接缝）；404、500（带请求编号）、维护页桌面与手机；名片背景选择器与成员主页。

## 未完成 / 需要确认

- 部署：本轮有迁移和镜像改动（错误页样式来源、维护页挂载目录），部署需用户授权，按运维流程执行。
- 名片背景只提供官方横幅选择，不支持上传（与游戏内名片一致，也避免图片审核）。

## 改动文件

- 设计与文档：`docs/design-next.md`、`docs/development.md`、`THIRD_PARTY_NOTICES.md`
- 后端：`server/db/migrations/00039_namecard.sql`、`server/internal/accounts/{accounts.go,profile_test.go}`、`server/internal/content/content.go`、`server/internal/platform/api/api.go`
- 生成物：`web/packages/api/src/gen/index.ts`
- 前台：`web/apps/site/src/pages/{Home,Tournaments,News,Members,Teams,MemberDetail,ArticleDetail,TournamentDetail,Profile}.vue`、`components/{MemberNameCard,NamecardPicker}.vue`、`personal.ts`、`pending-api.ts`、`server.ts`、`web/packages/shared/src/{pictures,error-page}.ts`、`web/packages/styles/{input,error}.css`、`web/apps/site/public/assets/ow/banners/*`
- 测试：`web/apps/site/src/{guards,handle,member-showcase,personal,teams-events,ui}.test.ts`、`web/styles.test.mjs`
- 部署与端到端：`deploy/Dockerfile.web`、`deploy/docker-compose.new.yml`、`deploy/error_pages_new/maintenance.html`、`e2e/caddy/smoke.sh`、`e2e/journeys/rehearsal_pages.py`
- 轮次：`handoff/rounds/328-namecard-seam-errors/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-325.md`
