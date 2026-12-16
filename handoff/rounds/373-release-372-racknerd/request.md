# 373：部署 373-787b88d 至 Syntrofic RackNerd 正式站并完成线上验收

## 目标与授权

依据用户「全程自主决策、搞完直接发版部署正式站」的明确授权，从第 372 轮已通过 CI（Run `49780107606`）的干净源码提交 `787b88d` 构建 `linux/amd64` 生产镜像 `sjtu-ow-next-{server,web}:373-787b88d`，在 Syntrofic RackNerd 执行升级前完整快照备份、SQLite schema `44 → 45` 迁移与平滑滚动升级，同步更新宿主机 `error_pages/maintenance.html` 与线上 `/about/`「关于我们」页面（加入 HarmonyOS Sans 字体说明并精简声明），通过双域名六路径 `/healthz`、`sjtuow reconcile`、`worker` 租约接管与国内 NetLab（`38.58.57.247`）无头 Chrome 线上实测后，同步归档 `machine-management` 与 `syntrofic/secret`。
