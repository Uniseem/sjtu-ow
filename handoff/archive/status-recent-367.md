# 367 最近轮次归档摘要

**367（2026-12-16，已部署）**：构建并校验 `367-63ff55e` `linux/amd64` 生产镜像（Run `49752280624`），在 Syntrofic RackNerd 完成升级前快照备份（`/root/sjtu-ow-backups/release-367-before-upgrade-20261216-082329Z/`）后平滑滚动升级容器，双域名六路径 `/healthz` 与 `reconcile` 全绿。经国内 NetLab（`38.58.57.247`）冷缓存无头 Chrome 瀑布实测，首屏全部 7 个传递 JS 模块与首段视频 `hero-02.mp4` 均在中文字重 TTF 启动前拉完，`jsReady` 与视频起播从 `>18s` 降至 `<4.2s` 且 `.c-nojs` 误报警彻底消除；同时捕获冷缓存 ~12.6MB 中文字体下载窗口内首段视频播完（`4.92s`）切第 2 段时的缓冲等待停顿，紧接在 368/369 轮补齐无缝重播保护。见 [367 报告](../rounds/367-release-366-racknerd/report.md)。
