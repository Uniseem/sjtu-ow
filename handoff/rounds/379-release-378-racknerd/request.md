# 第 379 轮任务说明：部署 379-88b375b 至 RackNerd 正式站并实测对比首屏加载提速效果

## 任务目标

1. 从干净源码树（`88b375b`）在 GitHub Actions 构建并校验 `379-88b375b` `linux/amd64` 生产镜像。
2. 在 RackNerd 建立升级前快照备份后平滑滚动升级 `web`、`server`、`worker` 至 `379-88b375b`。
3. 经双域名六路径 `/healthz`、`reconcile`、新 `worker` 租约接管以及 `10 Mbps / 120 ms RTT` 节流无头 Chrome 实测对比优化前后首屏水合、完整 `load` 与字体传输体积。
4. 同步 `machine-management` 与 `syntrofic/secret`。
