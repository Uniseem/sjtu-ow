# 362 近期状态归档

**362（2026-12-16，已部署）**：构建并校验 `362-46fe21f` `linux/amd64` 生产镜像（Run `49640869280`），在 Syntrofic RackNerd 完成升级前快照备份（`/root/sjtu-ow-backups/release-362-before-upgrade-20261215-203409Z/`）后按序优雅停止写进程，将线上 SQLite 平滑迁移至 schema `44`（`00044_squad_kind`）并滚动拉起新容器，完整保留线上既有真实用户（`#2 星河`）与两条已发布暴雪官方《守望先锋》资讯；通过管理密钥同步更新线上 `site_settings.site_description` SEO 描述。双域名三路径 `/healthz`、`reconcile`、视频 HTTP `206` Range、`/sitemap.xml`、`/robots.txt` 与公网双视口无头 Chrome E2E 验收全部通过，已同步 `machine-management` 与 `syntrofic/secret`。见 [362 报告](../rounds/362-release-361-racknerd/report.md)。
