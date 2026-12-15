# 历史近期摘要：351

**351（2026-12-16，已完成未部署）**：修 350 的回归：`<main>` 的 `overflow: clip` 把页头拉到顶栏下面那一截裁掉了，顶栏后面露出白带；改成只裁横向（`overflow-x: clip`）。`cd web && pnpm test` 退出 0。见 [351 报告](../rounds/351-fix-head-top-clip/report.md)。

这是 354 轮从 STATUS「最近轮次」移出的历史摘要，不是当前进度。
