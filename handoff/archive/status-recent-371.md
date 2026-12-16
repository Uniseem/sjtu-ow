# 371 轮次摘要归档

**371（2026-12-16，已部署）**：构建并校验 `371-1f09319` `linux/amd64` 生产镜像（Run `49771917883`），在 Syntrofic RackNerd 完成升级前快照备份（`/root/sjtu-ow-backups/release-371-before-upgrade-20261216-101339Z/`）后平滑滚动升级容器，双域名六路径 `/healthz`、`reconcile` 与新 `worker` 租约接管全绿。经国内 NetLab（`38.58.57.247`）无头 Chrome 对线上 `/news/` 页头景深拉焦连续 `80ms` 步进采样，确认 `blur` 与 `scale` 全程沿单段连续曲线平滑收敛，彻底消除「中间卡两次」顿挫，已同步 `machine-management` 与 `syntrofic/secret`。见 [371 报告](../rounds/371-release-370-racknerd/report.md)。
