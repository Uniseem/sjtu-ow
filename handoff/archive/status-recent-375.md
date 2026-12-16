# 375 轮状态摘要归档

**375（2026-12-16，已部署）**：构建并校验 `375-7b0ae63` `linux/amd64` 生产镜像（Run `49782715448`），在 Syntrofic RackNerd 建立升级前快照备份（`/root/sjtu-ow-backups/release-375-before-upgrade-20261216-111259Z/`）后平滑滚动升级容器，双域名六路径 `/healthz`、`reconcile` 与新 `worker` 租约接管全绿。经国内 NetLab（`38.58.57.247`）无头 Chrome 线上实测确认：首页与页脚新矢量校徽及 `<link rel="icon" href="/static/img/favicon.svg?v=374">` 穿透边缘缓存命中新校徽、首页主标题冰银与暖阳熔金双层金属渐变、无底部免责小字页脚、`/about/` HarmonyOS Sans 字体说明（version `5`）以及既有真实用户与资讯全部正常，已同步 `machine-management` 与 `syntrofic/secret`。见 [375 报告](../rounds/375-release-374-racknerd/report.md)。
