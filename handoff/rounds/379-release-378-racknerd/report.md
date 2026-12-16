# 第 379 轮发版报告：部署 379-88b375b 至 RackNerd 正式站并验证首屏提速至 1.5s 级

## 构建与升级快照

- **干净源码树镜像构建**：从 `88b375b` 归档构建 `linux/amd64` 生产镜像（GitHub Actions Run `49798466775`，临时分支已自动清理）：
  - `sjtu-ow-next-server:379-88b375b`：`sha256:1055315610230035eb39fe5ced5d863af47c5c4409d53ce202a5931ff69af951`
  - `sjtu-ow-next-web:379-88b375b`：`sha256:35a1e9433c3aa35d9a4547e3f86338ed8715a00f1b60ccaf413d3bdfd03d0a20`
  - `images.tar.gz` SHA-256：`344d1f7b3f7eaf1ba155d470029ba71814c456f9893ebf9a76b01c4acd01e0a6`
- **升级前快照备份**：保存在 RackNerd `/root/sjtu-ow-backups/release-379-before-upgrade-20261216-124106Z/`（权限 `0700`）：
  - `current-data-media.tar.gz`（停写后打包）：`83af15566f24ad56bfbb69f1d766acca619c4456a9dd560b3bacb0d62814ab2b`
  - `rollback.compose.json`：`807919633a5b60700b858eb6dd9a8d703a55b98acf876ef5cb8504a11316e88b`
  - `previous-images.txt`（`377-8619b06`）：`d5d8ff8efb822be636438275559df90837e6d3a03c8788dfacfb7a0eb5f1729b`

## 滚动升级与线上全链路验收

- **服务与租约接管**：`web`、`server`、`worker` 平滑滚动升级至 `379-88b375b`（SQLite schema `45`）；`sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`）；`120s` 旧租约过期后新 `worker` 于 `2026-12-16T12:43:28Z` 稳定接管；双域名六路径 `/healthz` 全部返回 `{"status":"ok",...}`；磁盘可用约 `64.1 GiB`（`50%`）。
- **线上冷缓存首屏性能对比（Chrome DevTools 网络瀑布实测）**：
  - **10 Mbps / 120 ms RTT 弱网节流（模拟国内晚高峰跨境）**：水合 `js-ready` 从 `5498ms` 降至 **`926ms`**，整页 `load` 从超过 `11.5s` 仍未完成（`interactive`）提升为 **`1528ms` 完整就绪（`complete`）**；
  - **国内 NetLab（`38.58.57.247` 直连）**：`DOMContentLoaded: 1224ms`、水合 `1377ms`、整页 `loadEventEnd: 1580ms`；
  - **境外 Cloudflare for SaaS（`198.18.8.60` 直连）**：`DOMContentLoaded: 1375ms`、水合 `1427ms`、整页 `loadEventEnd: 1637ms`。
