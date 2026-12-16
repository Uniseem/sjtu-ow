# 375：部署 375-7b0ae63 至 Syntrofic RackNerd 正式站并验证国内边缘图标缓存穿透

## 目标与授权

从第 374 轮已通过 CI（Run `49782485150`）的干净源码提交 `7b0ae63` 构建 `linux/amd64` 生产镜像 `sjtu-ow-next-{server,web}:375-7b0ae63`，在 Syntrofic RackNerd 建立升级前快照备份并滚动升级，经国内 NetLab（`38.58.57.247`）无头 Chrome 实测验证线上全量交付物（含 `<link rel="icon" href="/static/img/favicon.svg?v=374">` 穿透边缘缓存命中新矢量校徽）后，同步更新 `machine-management` 与 `syntrofic/secret` 运维台账。
