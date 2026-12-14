# 329 实现报告

## 结论

完成。自查通过，未部署；正式站仍为 312-e19ec16。

## 逐条结果

1. **实测 OW 海外官网**（`overwatch.blizzard.com/en-us/`，整页截图、分界处 1:1 裁图、读取 `home.*.css`）：分隔是 `divider-wings`/`divider-solid` 两种，`mask-border` 九宫格遮罩（`slice 20 350 fill`）加 `margin-top:-19px` 叠层，外层着中间色、内层同形下移露出细边；只用在重点带与新闻区；所有区块都有光照底图；手机取消翼形边。结论与用户的两项选择写入 request。
2. **设计文档**：`docs/design-next.md` 新增「区块过渡与舞台光照（329）」，中间梯形接缝作废。
3. **翼形边**：删除 `.c-seam` 全部样式与 `--seam-rim`，首页活动带改为 `l-stage is-night c-wings`。≥768px 时区块上下各叠入邻区 18px，`clip-path` 多边形画出两端抬高（≥1024px 外侧 240px 平 + 60px 斜坡，768–1023px 为 120px + 50px）、中段平直的轮廓；细边层（`::before`，上半近海军蓝 `#34406a`、下半灰紫 `#757fa5`）与受光面层（`::after`，同形内缩 5px）分开，区块自身底色仍为海军蓝。<768px 不出现翼形边。没用 `mask-border` 是因为 Firefox 不支持；`clip-path` 多边形各浏览器一致。
4. **舞台光照**（纯 CSS）：新增 `--light-night`、`--light-steel`、`--light-page`，都是从左上方斜照的线性渐变（左上提亮、右下压暗、上浅下深）；首页深色区、紧凑页头、页脚、浅色舞台和页面主体（`#main`）都换成受光底；有美术图的页头不变。第一版用了径向光晕，设计检测判为「聚光灯光晕」套路，改为斜向线性渐变后归零。
5. **测试**：守护测试改为「模板里不再出现 `c-seam`，`c-wings` 只在首页活动带」；样式测试检查 `.c-wings` 的规则全部位于 `min-width: 768px/1024px` 媒体查询里。

## 验收输出

本机运行，Node v22.24.0。

- `cd web && pnpm test`：退出码 0。站点 `Tests 201 passed (201)`；`首页壳 gzip：HTML 2820 + CSS 25590 + JS 68297 = 96707 字节`；根 `Tests 22 passed (22)`；后台 `Tests 9 passed (9)`。
- `node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：退出码 0，`BROWSER-CHECK-OK`。
- 变异：给新闻区加 `c-wings` → 守护测试失败，已还原。
- `impeccable detect --json --changed`：`[]`；`/`、`/news/`、`/members/`、`/about/`、`/news/cup-2026-open/`、`/accounts/login/` 在 1440×900 与 390×844 实时扫描均 `0 findings`（中途修掉 2 类：径向聚光灯光晕、活动带内灰字背景被识别为细边色）。
- 截图目检（滚动加载懒图后整页截取）：首页 1440 三处交界 1:1（上沿近海军蓝细边、下沿灰紫细边、新闻→战队直线受光相接）、首页 390（全部直线）、新闻/成员/文章/关于/登录/个人资料页的受光底。
- Go 段：服务端未改，未重跑（CI 覆盖）。

## 未完成 / 需要确认

- 无。用户已授权后续前台视觉自行取舍、做完汇报。

## 改动文件

- `docs/design-next.md`
- `web/packages/styles/input.css`、`web/apps/site/src/pages/Home.vue`
- `web/apps/site/src/guards.test.ts`、`web/styles.test.mjs`
- `handoff/rounds/329-f-stage-joins-lighting/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-326.md`
