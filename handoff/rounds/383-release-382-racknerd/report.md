# 第 383 轮发版报告：部署 383-8e4a2a2 至 RackNerd 正式站

## 构建与升级快照

- **干净源码树镜像构建**：从 `8e4a2a2` 归档构建 `linux/amd64` 生产镜像（GitHub Actions Run `49809194057`，临时分支 `release-build-383` 已清理；同提交 CI Run `49809070868` 全绿）：
  - `sjtu-ow-next-server:383-8e4a2a2`：`sha256:73171591b6010abbd1762de7e2493c4e2e0f0c438a18bb6db745e7d03738bb25`
  - `sjtu-ow-next-web:383-8e4a2a2`：`sha256:5811ca31b1e72c058c8cb2b25df752aadee95e176ecdc6ea474fdbdcb05e0f36`
  - `images.tar.gz` SHA-256：`188a801328dd0a31bd544992b5f043a7252ba42864e1c87525958a1457b143b7`
- **升级前快照备份**：保存在 RackNerd `/root/sjtu-ow-backups/release-383-before-upgrade-20261216-133822Z/`（权限 `0700`）：
  - `current-data-media.tar.gz`（逐个停止 `worker`、`server` 后打包）：`62b7ed263f5f90a6f17d8a9d3bc313943f916235319c4535a29cc394ea21914e`
  - `rollback.compose.json`：`50f057a40d5395ff09db3a0a869c46b14e4eee3afa2654e874f5a204f1dc05e3`
  - `previous-images.txt`（`381-0d04933`）：`c9d6fa34b8e05176a0a3abcdec8778c9235e843e46dd98c4ac1e9a4638d81afe`

## 滚动升级与线上实测

- **服务与健康检查**：`server`、`web`、`worker` 升级至 `383-8e4a2a2`（SQLite schema `45`）；`sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`）；公网 `https://sjtu.ow-shanghaiuniversity.com/healthz` 返回 `{"status":"ok",...}`；磁盘可用约 `65G`（`50%`）。
- **管理密钥邮箱隐私实测**：内存读取容器内 `admin-api-key` 调用同源管理接口：
  - `GET /api/admin/users/search`：`users_total=3`，`non_empty_emails=0`；
  - `GET /api/admin/users/search?q=%40`：`at_search_total=0`（无法按邮箱探测）；
  - `GET /api/admin/users/3`：`email_len=0`，`email_norm_len=0`。
- **页脚 GitHub 入口实测**：公网首页 `https://sjtu.ow-shanghaiuniversity.com/` HTML 已包含 `https://github.com/Uniseem/sjtu-ow` 链接与图标。
