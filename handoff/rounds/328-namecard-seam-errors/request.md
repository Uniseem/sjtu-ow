# 328 收敛接缝台阶、错误页换新视觉、成员自选名片背景

## 背景

用户看过 327 后反馈（附截图为页头底部的斜切台阶接缝）：「这个东西太泛滥了，然后错误也你也改了吧，然后成员那个名片背景可以加」。

## 用户要求（2026-12-14，本聊天）

1. 斜切台阶接缝用得太多，收敛。
2. 错误页也改成新视觉（用户授权）。
3. 加上成员自选名片背景（326/327 报告里的待决项，用户同意加）。

## 本轮范围与做法

1. **接缝**：全站只保留首页首屏与「活动」舞台交界这一处，其余页头、紧凑页头、文章与活动页头、成员主页、首页其余舞台交界一律改为平直边界。
2. **错误页**（403/404/429/500/503 由前台 SSR、Go `LegacyErrorPage`、后台三处生成，统一引用 `/static/css/error.css`；502–504 维护页为 `deploy/error_pages/maintenance.html`）：
   - 不改旧站冻结的 `static/css/error.css` 与旧站共用的 `deploy/error_pages/maintenance.html`。
   - 新增新栈自己的错误页样式 `web/packages/styles/error.css`，新栈镜像（`deploy/Dockerfile.web`）把它放到 `/app/static/css/error.css`，地址 `/static/css/error.css` 不变，三处生成方不用改地址；本地独立运行的 SSR 优先读新文件。
   - 新增新栈专用维护页 `deploy/error_pages_new/maintenance.html`，`docker-compose.new.yml` 挂载它；旧站 compose 不变。
   - 错误页文案不变，页脚的间隔号「·」按 324 规则改为两段文字（TS 与 Go 两处同步）。
3. **成员自选名片背景**（游戏里名片是从收藏里选，不是上传；本轮做「从官方英雄横幅中选择」，不做上传）：
   - 收录官网 41 位英雄页的英雄横幅（1200 宽名片图、400 宽缩略图）。
   - 后端：迁移 `00039_namecard.sql` 给 `users` 加 `namecard`（空字符串表示按编号自动分配）；个人资料读取/保存（版本化 PATCH）支持 `namecard` 并按白名单校验；成员列表与成员主页的名片投影、文章作者投影带上 `namecard`；`sjtuow apigen` 重新生成类型与接口文档。
   - 前台：个人资料页新增「名片背景」分区（当前名片预览 + 41 张缩略图单选，含「自动分配」），保存走现有版本化 PATCH；名片、成员主页页头、文章作者名片使用成员选择的背景。
4. 先改 `docs/design-next.md` 记录三项变化。

不做：上传自定义名片图；后台视觉；部署。

## 验收标准

- `cd web && pnpm test` 全绿；Go 段 `gofmt`/`go vet`/`staticcheck`/`go test ./...` 全绿；`sjtuow apigen` 生成物与提交一致。
- `browser-check.mjs` 输出 `BROWSER-CHECK-OK`（含 404 页样式检查）。
- 本地实测：选择名片背景后刷新、成员页与成员主页显示所选背景；非法值被拒；错误页、维护页截图目检。
