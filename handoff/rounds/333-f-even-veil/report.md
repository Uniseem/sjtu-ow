# 333 实现报告

## 结论

完成。自查通过，未部署（正式站仍为 332-f65a563，上线需用户授权）。

## 逐条结果

1. `docs/design-next.md` 新增「图上文字：均匀压暗（333）」。
2. `web/packages/styles/input.css`：
   - 新令牌 `--art-veil`、`--card-veil`、`--art-text-shadow`。
   - 栏目页头（含原手机端单独的左右渐变）、成员主页页头、文章页头、活动页头的遮罩改为整图均匀压暗，去掉向下渐隐；成员名片遮罩改为均匀压暗。
   - 图上文字（标题、说明、面包屑、名片名字等）加柔和阴影，自带底色的按钮/标签/数据条/段位条不加；图上的面包屑提亮到 `#dfe4ee`（设计检测曾报文章页「首页」4.3:1，提亮后通过）。
   - 选择器英雄名改为左下角实色小底牌。
3. 测试：`styles.test.mjs` 禁止样式表出现 `90deg/270deg/to left/to right` 方向的线性渐变，并检查三处遮罩使用均匀压暗令牌。

## 验收输出

本机运行，Node v22.24.0。

- `cd web && pnpm test`：退出码 0。站点 `Tests 201 passed (201)`；`首页壳 gzip：HTML 2850 + CSS 26069 + JS 68343 = 97262 字节`；根 `Tests 24 passed (24)`；后台 `Tests 9 passed (9)`。
- `node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：退出码 0，`BROWSER-CHECK-OK`。
- 变异：把页头遮罩改回 `linear-gradient(90deg, …)` → 新测试失败，已还原。
- `impeccable detect --json --changed`：`[]`；`/teams/`、`/members/`、`/members/1/`、`/news/cup-2026-open/`、`/tournaments/1/`、`/tournaments/`、`/news/` 在 1440×900 与 390×844 均 `0 findings`。
- 截图目检：战队/活动栏目页头、文章页头（最亮的海报图）、活动页头、成员主页（桌面与手机）、成员名片。
- 服务端未改，Go 段未重跑（CI 覆盖）。

## 改动文件

- `docs/design-next.md`、`web/packages/styles/input.css`、`web/styles.test.mjs`
- `handoff/rounds/333-f-even-veil/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-330.md`
