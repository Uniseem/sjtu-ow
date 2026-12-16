# 第 381 轮任务说明：部署 381-0d04933 至 RackNerd 正式站并实测滚轮沉重缓动与双路加载耗时

## 任务目标

1. 从干净源码树（`0d04933`）构建并校验 `381-0d04933` `linux/amd64` 生产镜像。
2. 在 RackNerd 建立升级前快照备份后平滑滚动升级至 `381-0d04933`。
3. 验证双域名六路径 `/healthz`、`reconcile`、新 `worker` 租约接管，并在公网正式站经无头 Chrome 实测 `.ow-smooth-wheel` 滚轮缓动轨迹与首页零抢跑预载。
4. 同步 `machine-management` 与 `syntrofic/secret`。
