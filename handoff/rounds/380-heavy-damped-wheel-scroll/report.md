# 第 380 轮实现报告：全站沉重缓动滚轮引擎与备用视频延迟预载

## 完成内容

1. **零依赖帧率无关「沉重缓动」滚轮引擎（`web/apps/site/src/smooth-scroll.ts`）**：
   - 采用帧率无关指数衰减公式 `current + (target - current) * (1 - Math.exp(-lambda * dt))`（60Hz / 120Hz / 144Hz 屏幕阻尼时间常数一致），直接驱动原生 `window.scrollTo({ top, behavior: "instant" })`，完全保留 `position: sticky`、`.c-curtain` 斜切滑盖与页头 `--head-scroll` 视差。
   - 区分离散鼠标滚轮（`WHEEL_LAMBDA = 3.6`、`WHEEL_MULTIPLIER = 0.90`、单格上限 `260px`，约 `0.85–1.0s` 稳重沉降）与触控板高频细步流（`TRACKPAD_LAMBDA = 7.5`、`TRACKPAD_MULTIPLIER = 0.94`），并在激活态给 `<html>` 挂载 `.ow-smooth-wheel`（临时设置 `scroll-behavior: auto`）避免浏览器自带缓动与每帧 `rAF` 冲突。
   - 自动放行 `Ctrl/Meta` 缩放、横向滚动及尚可滚动的内嵌容器，阻止打开模态框后的背景滚动；监听外部原生滚动偏差（拖拽滚动条、`Space`/`PgDn`/`Ctrl+F`、路由切换）即时让位同步；全面遵守 `prefers-reduced-motion: reduce`。
   - 将站内 `#anchor` 跳转（`entry-client.ts`）与「回到顶部」悬浮按钮（`back-to-top.ts`）统一接入同一阻尼引擎。
2. **备用背景视频彻底延迟预载（`web/packages/ui/src/CHeroVideoCarousel.vue`）**：
   - `slotBSrc` 与 `slotBPoster` 初始置为空，`<video ref="videoB">` 仅在 `3.5s` 延迟预热 `preloadStandby` 运行时绑定第二段备用视频，避免首屏加载第 `1.2s` 即并发发出备用视频 `206` 请求抢占首屏带宽。

## 验证结果

- `cd web && pnpm test`（含 `vue-tsc --noEmit`、全量 Vitest 含新增 `smooth-scroll.test.ts` 与生产构建）全部通过。
- 双向变异测试（破坏 `dampScroll` 指数阻尼因子、破坏 `inspectWheelTarget` 模态框放行守卫）均被 `smooth-scroll.test.ts` 准确拦截，恢复后全绿。
- 本地真实 Go + Node SSR + 无头 Chrome 端到端实测：首页启动后前 `1s` 零 `hero-02.mp4` 请求；`/about/` 鼠标滚轮实测呈典型重质缓动单调滑行曲线，点击「回到顶部」同样平稳滑回 `0px`。
