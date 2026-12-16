# 第 378 轮实现报告：消除首屏 32 MB 字体阻塞、延后背景视频挂载与精简启动预加载

## 根因定位

针对用户反馈「首次进入很慢，页面加载半天然后卡住」，通过无头 Chrome 在 `10 Mbps / 120 ms RTT`（模拟晚高峰国内跨境链路）下抓包实测发现：

1. 首页同时用到 `400 / 600 / 700 / 900` 四个字重，CSS 解析后浏览器立即在同一 HTTP/2 连接上并发拉取 4 个未裁剪的 `8.1 MB` 中文 `HarmonyOS_SansSC_*.ttf`（合计 `32.2 MB`，压缩后仍约 `23 MB`）；且国内 NetLab 反代为纯透传无本地静态缓存，23 MB 字体流直接打满跨境连接，把 JS 水合拖至 `5.5s+`、`11.5s` 后 `load` 事件仍未结束（`readyState=interactive`）。
2. SSR 直出的 `<video preload="auto">` 与水合后立刻并发预热第二段视频、叠加 `entry-client.ts` 启动期一次性预拉 10+ 个子页 JS chunk，进一步挤占首屏带宽。

## 修复内容

1. **移除公网下发 8 MB 中文 TTF（首屏字体流量降幅 99%）**：
   - `web/packages/styles/input.css` 与 `web/packages/styles/error.css` 中 7 个 `HarmonyOS Sans SC` `@font-face` 移除 `url("/assets/fonts/harmonyos/HarmonyOS_SansSC_*.ttf")`，改为仅 `local(...)`（本机已装鸿蒙字体时零流量直接命中，未装时瞬时回退 `PingFang SC` / `Microsoft YaHei` / `Noto Sans SC` 系统原生黑体）。
   - 英文与数字仍保留轻量未修改原版 `HarmonyOS_Sans_*.ttf`（单字重 ~153 KB）。
2. **首页背景视频延后至水合后挂载与错峰预热**：
   - `web/packages/ui/src/CHeroVideoCarousel.vue` 在 SSR 仅输出 `85 KB` 的 `hero-01.webp` 封面图；待客户端水合完成后再挂载并播放 `hero-01.mp4`（`preload="metadata"`），并将备用第二段视频预热延迟 `3.5s`（切换后延迟 `1.2s`），确保首屏 HTML/CSS/JS 与主图零竞争。
3. **移除启动期批量预拉全站子页 JS**：
   - 移除 `web/apps/site/src/entry-client.ts` 中启动期 `requestIdleCallback` 一次性预拉五大栏目全部 chunk 的逻辑，保留悬停/聚焦/触控块预热与按下预取。
4. **单测护栏**：
   - `web/apps/site/src/ui.test.ts` 新增防回归单测，断言 `input.css` 与 `error.css` 均不得再引用 `HarmonyOS_SansSC_` 公网地址，且 `CHeroVideoCarousel` SSR 输出不含 `<video>`。

## 验证结果

- `cd web && pnpm test`（含 `vue-tsc --noEmit`、前台/共享包/后台全量 Vitest 与生产构建）全绿。
- 双向变异测试（向 `input.css` 重新注入 `HarmonyOS_SansSC_Regular.ttf`、向 `CHeroVideoCarousel.vue` 恢复 SSR `<video>`）均被 `ui.test.ts` 准确拦截，恢复后全绿。
