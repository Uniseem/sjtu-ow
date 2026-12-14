# 327 实现报告

## 结论

完成（本轮范围；错误页按冻结约束未改，见下）。自查通过，未部署；正式站仍为 312-e19ec16。

## 逐条结果

1. **设计文档先行**：`docs/design-next.md` 加 327 变更记录与「详情页、账号页与个人中心（327）」7 条。开工后核查发现错误页用的是旧站冻结目录的 `static/css/error.css`，已把第 7 条改为「本节不改」，request 同步注明。
2. **文章详情**（`pages/ArticleDetail.vue`）：旧弧形封面改为舞台——封面在右、左侧与底部渐隐、左对齐标题、黄牌分类、信息行去掉胶囊改为浅色线性图标加文字、底部接缝（新增接缝元素）；正文与目录放在白色版面；作者卡改为名片（作者的英雄横幅、白框头像、「作者」称号加文章数、昵称、宣言）；上一篇/下一篇改为白色版块，悬停边框加深、箭头移动。原有类名与测试断言的结构（`c-cover__title`、`c-cover__summary`、`c-article__author`）保留。
3. **活动详情**（`pages/TournamentDetail.vue`）：页头改为舞台并加接缝；状态改为黄牌/墨牌（去掉黄牌里的圆点）；关键事实改为生涯页式数据条；报名名单每人一块（白框方形头像、昵称、官方位置图标，读屏读出位置名），不再使用自绘位置图标组件。
4. **紧凑页头**：前台所有不带美术图的 `.c-pagehead`（活动报名、个人中心、关于页）改为海军蓝紧凑页头，接缝由页头自身边框和两个伪元素画出；关于/协议/隐私（`pages/StandardPage.vue`）结构调整为紧凑页头 + 白色版面（`c-sheet`），标签、标题、更新时间左对齐。
5. **账号页**：纯样式改动，不动 `AuthLayout` 结构——整页以首页主视觉压暗作底，表单为白色版面加较重投影；注册页侧栏改为深色半透明面板，彩色图标块改为海军蓝方块。
6. **个人中心**：`MeLayout` 内容列加 `c-me__main` 钩子（`ui.test.ts` 夹具同步替换该类名），每个分区一块白色版面；侧边导航当前项为白色版块加交大红字；头像分区去掉 `max-w-xl` 与其他分区等宽；位置选择（`ProfileFields.vue`、`TournamentSignup.vue`）改用官方位置图标；游戏 ID 卡（`GameAccountCard.vue`）三个位置改为官方图标 + 官方段位徽章。
7. **表单控件**（`.ow-front`）：输入框/下拉 44px、2px 圆角、聚焦交大红边框加浅红光圈；文件选择按钮与次按钮同款；位置选择、提示框、头像（2px 方形）、版块圆角统一。
8. 删除不再使用的 `.c-live-dot` 样式。

## 验收输出

本机运行，Node v22.24.0，Go 1.26.12。

- `cd web && pnpm test`：退出码 0。站点 `Tests 198 passed (198)`；`首页壳 gzip：HTML 2837 + CSS 25070 + JS 68349 = 96256 字节`；根 `Tests 20 passed (20)`；后台 `Tests 9 passed (9)`。
- `node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：退出码 0，`BROWSER-CHECK-OK`。
- Go 段（服务端未改）：`gofmt -l .` 为空，`go vet ./...`、`staticcheck ./...` 通过，`go test ./...` 15 个包 ok；`govulncheck` 未重跑（CI 覆盖）。
- `impeccable detect --json --changed`：`[]`；`/news/cup-2026-open/`、`/tournaments/2/`、`/about/`、`/accounts/login/`、`/accounts/signup/` 在 1440×900 与 390×844 实时扫描均 `0 findings`。个人中心页需要登录，检测工具无法带会话扫描，未验证；改为 Playwright 带会话截图目检。
- 截图目检（Playwright 本机 Chrome，访客与成员会话）：1440×900 文章详情、活动详情（含 4 人演示报名）、关于页、登录、注册、个人资料、我的报名与账号、活动报名；390×844 文章详情、登录、关于页、个人资料、活动详情。目检中修正：关于页更新时间仍居中、头像分区比其他分区窄。

## 设计偏差

- 错误页未改（冻结样式），已写入设计文档。

## 未完成 / 顺带发现 / 需要确认

- 文章封面在没有上传图时用 960 宽的官方海报，铺满页头时略软（已压暗，影响不大）；后台为文章上传大图即可。
- 演示库补了 4 条活动报名用于检查报名名单，只在本地临时库。
- 成员自选名片背景仍待用户决定（需后端字段）。

## 改动文件

- 设计：`docs/design-next.md`
- 页面与组件：`web/apps/site/src/pages/{ArticleDetail,TournamentDetail,StandardPage,TournamentSignup}.vue`、`web/apps/site/src/components/{ProfileFields,GameAccountCard,AvatarPanel}.vue`、`web/packages/ui/src/MeLayout.vue`
- 样式：`web/packages/styles/input.css`
- 测试：`web/apps/site/src/ui.test.ts`
- 轮次：`handoff/rounds/327-f-detail-account-pages/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-316.md`
