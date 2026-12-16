# 第 377 轮任务说明：部署 377-8619b06 至 RackNerd 正式站、重载网关图标路由并发布新版「关于站点」

## 任务目标

按用户「搞完直接发版部署即可」授权，将第 376 轮提交（`8619b06`）构建为 `377-8619b06` `linux/amd64` 生产镜像并滚动升级至 Syntrofic RackNerd 正式站：

1. 建立完整升级前快照备份（`current-data-media.tar.gz`、`rollback.compose.json`、`Caddyfile.bak`、`maintenance.html.bak`、`previous-images.txt`）。
2. 同步更新宿主机维护页 `maintenance.html` 与 `/opt/syntrofic/sjtu-ow/deploy/Caddyfile`（`/favicon.ico` 与 `/apple-touch-icon.png` `302` 跳转至 `/assets/ow/crest-*`），校验并平滑重载 `sjtu-ow-next-proxy-1`。
3. 滚动更新 `web`、`server`、`worker` 至 `377-8619b06`，确认 `reconcile` 与新 `worker` 租约接管。
4. 通过部署机管理密钥（`admin-api-key`）将线上 `/about/` 页面更新并发布为新版「关于站点」（含三节正文与两张 Excalidraw 架构图）。
5. 经双域名六路径 `/healthz` 及国内 NetLab（`38.58.57.247`）边缘节点无头 Chrome 全链路实测验收，并同步 `machine-management` 与 `syntrofic/secret`。
