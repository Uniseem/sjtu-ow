# 322-f-de-ai-quieter-distill · Report

## 概述

按用户「严格按 skill 走一遍去 AI 味，清除各种颜色横条和浮动」与「按你的意思直接改」授权，严格执行 `impeccable` 双代理隔离评审流程（**Assessment A**：设计总监独立视觉审计 `4f3e9fae`，未接触检测器输出；**Assessment B**：`248` 源文件静态扫描 + `36` 组多视口 × 亮/暗双主题 `impeccable detect --cdp` 实时浏览器矩阵扫描 + `live-server` 覆盖层预检 `80b427ea`），先行更新 `docs/design-next.md`，随后通过 `quieter` + `distill` + `polish` 一次性清除全站装饰性彩色横竖条、霓虹发光阴影、卡片常驻投影与悬停弹跳、首屏毛玻璃悬浮框、封面斜切毛玻璃胶囊及英雄额头编号贴纸（`input.css` 净删 450+ 行装饰性 CSS，压缩后全站 CSS gzip 缩减近 2 KB）。

## 具体变更

1. **拔除全站装饰性彩色横竖条（`F1`–`F4`）**：
   - 删除顶栏底红橙渐隐条 `.c-masthead::after`；主导航 `.c-nav a[aria-current="page"]` 删除上扬渐变底洗、`-18deg` 斜切与触发 `dark-glow` 反模式的彩色发光阴影，改为干净利落的平直 `2px` 交大红实线。
   - 删除页脚顶部 `4px` 红/橙/灰蓝三段彩色横条，恢复平直 `1px solid var(--color-night-line)` 结构顶边线（保留零高度隐藏 `ridge.svg` 引用兼容 `styles.test.mjs`）。
   - 删除所有区块头 `.c-sectionhead` 的红橙双色 `//` 斜杠（`h2::before`）与中部延伸渐变线（`::after`），仅靠字重（`700`）、字号与上下留白建立清晰层级。
   - 删除正文 `.c-prose h2` 左侧 `4px` 亮橙竖条，并将 `TournamentDetail.vue` 活动说明正文移出多余外层 `.c-panel` 套盒。
2. **拔除全站卡片浮动阴影、悬停弹跳、毛玻璃浮框与封面/额头贴纸（`F6`–`F9`、`F13`、`F17`）**：
   - 页面级卡片与面板 `--shadow-card` / `--shadow-card-hover` 全部置为 `none`（仅下拉菜单、弹窗与 Toast 保留 `--shadow-float` 浮层阴影），删除所有卡片 `translateY(-2px)` 悬停上跳与 `inset 0 -3px 0` 悬停橙色底条，改为平面内边框色与表面色阶微调响应。
   - 保持首页 `.c-hero` `max(34rem, calc(100svh - 4rem - 1px))` 精确满一屏不变，底部 `.c-stats` 去掉毛玻璃悬浮盒子、圆角外框与 `.c-stats::before` 顶部红橙条，改为贴合首屏底部的平直 `1px` 顶细线数据列。
   - `.c-media__meta` 与 `.c-feature__badge`（`Home.vue`、`Tournaments.vue`）全部移出封面图片，恢复为封面下方/标题上方的静态文字流，彻底清空 16:9 海报上的斜切毛玻璃贴纸、修复 `CTournamentCard` 悬浮白字无遮罩失读问题，并消除活动卡上下重复两次「仅限交大」。
   - `MemberCard.vue`、`MemberWideCard.vue` 与 `Teams.vue` 在完整保留 `1:1` 方形立绘 + 主色渐变蒙版基础上，删除右上角贴在守望英雄额头上的 `#001` / `#01` 悬浮贴纸；去除卡内标签 `backdrop-filter` 模糊与刺眼亮橙段位框，改为融于主色底的半透明白/暗底细框；第 5 组头像兜底色 `.c-tone-hue-5` 由紫罗兰改为冷钢青色；默认封面 `.c-drift` 设为静止。
3. **单一主色克制纪律、平直微锐角几何与全站对比度清零（`F5`、`F10`–`F12`、`F14`、`F16`、`F18`–`F21`）**：
   - 主行动按钮 `.c-btn--primary` 与 `.c-tabs` 选中态统一回归沉稳纯平实心**交大红**（`--color-primary`，去掉亮橙高光渐变、斜向扫光动画与红底嵌橙线，白字对比度浅色 `6.8:1` / 暗色 `5.1:1`，彻底清零全站 42 处 `3.5:1` `low-contrast` 告警）；Hero 标题第二行与统计时长回归前景色 `--color-fg`，整卡可点的 `.c-feature` 内嵌「查看详情 →」降为 `.c-btn--quiet`；守望橙严格收敛至「报名中」等真实实时语义状态。
   - 全站彻底移除文字容器上的 `skewX(-10deg)` 斜切变形与 6 顶点 `clip-path` 伪边框，统一采用 `3–4px` 平直微锐角与真实 `1px` 细边框；`ArticleDetail` 的 `.c-cover` 椭圆弧底拉平为 `1px` 底分割线。
   - 首页 `.c-squad-banner` 改为跟随浅/暗主题的 `--color-surface` + `1px` 细边框卡片（消除浅色模式突兀黑砖）；活动详情 `.c-stage::after` 补齐左侧水平暗化遮罩；加强浅色 Hero 左侧遮罩、底栏承托色与浅色 `is-accent`（`--color-accent-text` `6.7:1`）；`News.vue` 分类标签接入 Vue Router 无刷新切换。

## 验收结果

- `cd web && pnpm test`：通过（`vue-tsc`、`@sjtu-ow/site` 15 个测试文件 / 201 项用例、根 `styles.test.mjs` + `packages/api` 19 项用例、`@sjtu-ow/admin` 测试与构建全绿；首页壳 gzip `HTML 3344 + CSS 23131 + JS 69164 = 95639` 字节，`BUDGET-OK`）。
- `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：通过（`BROWSER-CHECK-OK`）。
- `impeccable detect --json --changed`：通过（`[]`，退出码 `0`）。
- `impeccable detect --cdp` 实时浏览器扫描复验：原 `61` 处主告警中全部 `43` 处 `low-contrast` 与 `14` 处 `dark-glow` 已 **100% 清零**（首页暗/浅色、活动页暗/浅色、活动详情页、新闻页、成员页、登录页全部 `0` 主告警；仅战队页安娜立绘客户端动态采样紫色斗篷命中 1 处图像主色误报）。
- 本地实时预览（`http://127.0.0.1:3000/`）无头 Chrome 暗/浅色全站实机截图目视核验：全部 `inlineStyles: 0`、`overflow: false`、`RealErrors: 0`，`1440×900` 首屏 `mastheadH: 65`、`heroBottom: 900 === innerHeight` 零像素误差。
