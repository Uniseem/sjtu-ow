# 363 近期状态归档

**363（2026-12-16，已随 364 部署）**：按用户追加反馈完成两项体验增强：① 成员详情页（`/members/<id>/`）每条公开游戏 ID 与联系方式右侧新增一键复制按钮（跨浏览器 Clipboard API + `execCommand` 回退、`✓ 已复制` 状态与吐司提示，窄屏手机端满段位自动折行不挤压 ID，纯文本行取消悬停误变红）；② 文章详情页（`/news/<slug>/`）与标准阅读页（`/about/`、`/terms/`、`/privacy/` 等）新增右下角「回到顶部」悬浮按钮（`scrollY > 360` 时经 `{ passive: true }` + `rAF` 触发 GPU `opacity + translate3d` 浮现，点击平滑滚回顶部并遵循 `prefers-reduced-motion`，与底部 Cookie 确认栏自动避让）。Web 整组测试构建、三组双向变异测试与无头 Chrome 1440/390 E2E 全部通过。见 [363 报告](../rounds/363-copy-id-and-article-backtop/report.md)。
