# 378 轮状态摘要归档

**378（2026-12-16，已随 379 部署）**：针对首屏跨洋加载慢与卡顿问题，从 `input.css` 与 `error.css` 中移除 7 个 `8.1 MB` 中文 `HarmonyOS_SansSC_*.ttf` 公网下发（改为仅 `local(...)` 命中本机已装鸿蒙字体，未装时瞬时回退系统原生黑体，保留 153 KB 轻量原版英文/数字 HarmonyOS Sans）；`CHeroVideoCarousel.vue` 改为 SSR 仅输出 `85 KB` 首屏静态图、水合后再挂载播放 `HOME_HERO_VIDEOS[0]` 并延迟 `3.5s` 预热第二段；移除 `entry-client.ts` 启动期批量预拉五大栏目子页 JS 的 `requestIdleCallback` 循环。`pnpm test` 与双向变异检查全绿。见 [378 报告](../rounds/378-first-load-perf-fix/report.md)。
