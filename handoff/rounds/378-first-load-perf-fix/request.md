# 第 378 轮任务说明：彻底解决首屏加载慢与跨洋链路卡顿

## 用户需求

2026-12-16 用户反馈「为什么我进去之后总是很慢，页面加载半天然后卡住」，并在确认根因与方案后授权「都修复吧」。

## 根因与修复措施

1. **移除公网下发 8 MB 完整中文 `.ttf`**：
   - `web/packages/styles/input.css` 与 `web/packages/styles/error.css` 中 7 个 `HarmonyOS Sans SC` `@font-face` 去掉 `url("/assets/fonts/harmonyos/HarmonyOS_SansSC_*.ttf")`，改为仅 `local(...)`；英文与数字保留轻量未修改原版 `HarmonyOS_Sans_*.ttf`（153 KB/字重），中文回退系统原生黑体栈，消除冷访问并发拉取 `32.2 MB` 字体堵死 HTTP/2 连接的问题。
2. **首页背景视频延后至水合后挂载与错峰预热**：
   - `web/packages/ui/src/CHeroVideoCarousel.vue` 在 SSR 仅输出 `85 KB` 静态首屏图，客户端水合完成后再挂载并自动播放 `hero-01.mp4`，下一段备用视频延迟 `3.5s` 再预热。
3. **精简启动期批量预加载**：
   - 移除 `web/apps/site/src/entry-client.ts` 启动期一次性预拉五大栏目 10+ JS chunk 的 `requestIdleCallback` 循环，保留既有的悬停/聚焦/触控预热与按下预取。
