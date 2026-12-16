# 364 最近轮次归档摘要

**364（2026-12-16，已部署）**：构建并校验 `364-7c12120` `linux/amd64` 生产镜像（Run `49647010279`），在 Syntrofic RackNerd 完成升级前快照备份（`/root/sjtu-ow-backups/release-364-before-upgrade-20261215-210805Z/`）后按序优雅停止写进程滚动升级容器，确认新 `worker` 完成租约接管并持续刷新心跳，完整保留线上既有真实用户（`#2 星河`）与两条已发布暴雪官方《守望先锋》资讯。双域名三路径 `/healthz`、`reconcile` 及公网双视口无头 Chrome 实测（`/members/2/` 点击 `星河#56731` 右侧复制按钮与 `/news/overwatch-season-6-chasing-shadows/`、`/terms/` 下滑回到顶部）全部通过，已同步 `machine-management` 与 `syntrofic/secret`。见 [364 报告](../rounds/364-release-363-racknerd/report.md)。
