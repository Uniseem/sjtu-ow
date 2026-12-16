# 第 380 轮任务说明：全站沉重缓动滚轮引擎与备用视频延迟预载

## 用户需求

2026-12-16 用户反馈：「然后就是那个，现在滚轮滚动的时候，感觉太轻快了，不符合我们这种沉重缓动的风格，你看看网上有没有相关的解决方案」。

## 调研与设计

1. **调研结论**：业界（如 Lenis `lerp: 0.05` + `smoothWheel` 模式）通过拦截原生 `wheel`、采用帧率无关的指数阻尼衰减驱动原生 `window.scrollTo` 来实现高惯性「沉重缓动」，同时必须解决 CSS `html { scroll-behavior: smooth }` 冲突、内嵌滚动容器与打开模态框屏蔽、触控板与鼠标滚轮手感区分、`position: sticky` 兼容性以及滚动条拖拽/键盘翻页/锚点联动等问题。
2. **零依赖自研实现**：遵循 `AGENTS.md` 不擅自引入新三方包约束，实现 `web/apps/site/src/smooth-scroll.ts`（约 210 行，无三方运行时依赖），接入 `entry-client.ts`、页内 `#anchor` 锚点跳转与 `BackToTop`「回到顶部」按钮；并在 `CHeroVideoCarousel.vue` 让 `slotBSrc` 保持空值直到水合 `3.5s` 后 `preloadStandby` 再挂载第二段备用视频（`HOME_HERO_VIDEOS[1]`）。
