# 373 轮状态摘要归档

**373（2026-12-16，已部署）**：构建并校验 `373-787b88d` `linux/amd64` 生产镜像（Run `49780497033`），在 Syntrofic RackNerd 建立升级前快照备份（`/root/sjtu-ow-backups/release-373-before-upgrade-20261216-110056Z/`）后平滑迁移 SQLite 至 schema `45`（`00045_user_heroes`）、同步更新维护页 `maintenance.html` 并通过管理密钥将线上 `/about/` 发布至 version `5`（迁入 HarmonyOS Sans 字体说明并精简声明）。双域名六路径 `/healthz`、`reconcile`、`11:03:35Z` 新 `worker` 租约接管及线上首页标题/徽标/页脚/`/about/`/`/api/members` 验收通过；同时实测发现国内 NetLab 边缘对裸 `/static/img/favicon.*` 持有 24h 旧缓存，紧接由 374/375 补齐图标链接 `?v=374` 版本指纹。见 [373 报告](../rounds/373-release-372-racknerd/report.md)。
