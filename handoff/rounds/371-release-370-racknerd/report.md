# 371 报告：构建 371-1f09319 镜像并滚动升级至 Syntrofic RackNerd 正式站

## 做了什么

1. **生产镜像构建（GitHub Actions Run `49771917883`）**：
   - 从第 370 轮已通过 CI（Run `49771301349`）的提交 `1f09319fe51ae61ce9fb0946ad6b71719f99fba1` 干净 `git archive` 树构建 `linux/amd64` 镜像：
     - `sjtu-ow-next-server:371-1f09319`（`sha256:37e4ca0da97e62789c41b697b4c8753766af4ee141d3f6e4d8e961a7330253df`）
     - `sjtu-ow-next-web:371-1f09319`（`sha256:5b83ffae19240313ddd5d2f221c94897a355a7def9d74bbf92aadbf5b167d1bf`）
   - `images.tar.gz` SHA-256：`635968dbb85404647c7d8f5bfde00d65d66d4f7193312ec3bae8ec194715d7d5`，构建完成后临时分支 `release-build/371-1f09319` 已自动删除。
2. **RackNerd 升级前完整快照备份与平滑滚动升级**：
   - 校验 SHA-256 并预加载新镜像，按序 `docker stop -t 30` 优雅停止 `sjtu-ow-next-worker-1` 与 `sjtu-ow-next-server-1`。
   - 将 `sjtu-ow-next-data`、`sjtu-ow-next-media`、`rollback.compose.json` 与 `previous-images.txt`（`369-943f1ec`）完整快照至 `/root/sjtu-ow-backups/release-371-before-upgrade-20261216-101339Z/`（`current-data-media.tar.gz` SHA-256 `70242fe6c80da043047813f61fecfe8027fb6c71503ee688003b70526c7c65b3`）。
   - 更新 `/opt/syntrofic/sjtu-ow/docker-compose.json` 至 `371-1f09319`，确认 SQLite schema `44` 后启动 `web`、`server`、`worker` 并清理临时目录，保留线上既有全部用户与文章数据。
3. **三仓运维台账同步**：
   - 同步更新 `machine-management`（`服务/sjtu-ow/README.md`、`变更记录.md`）与 `syntrofic/secret`（`services/sjtu-ow/README.md`、`servers/racknerd.md`、`push-log/2026-12-16-006.md`）。

## 验证结果

1. **双域名六路径 `/healthz`、`reconcile` 与 `worker` 租约**：
   - `sjtu.ow-shanghaiuniversity.com` 与 `sjtu-ow.syntrofic.com` 经 RackNerd 源站、国内 NetLab（`38.58.57.247`）、境外 Cloudflare for SaaS 共 6 条 HTTPS `/healthz` 全部返回 `200` `{"status":"ok"}`（四项全绿），`sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`），新 `worker` 正常接管租约并刷新心跳。
2. **国内 NetLab 线上 `80ms` 高频景深拉焦平滑度实测**（`verify-live-371.mjs`）：
   - 经国内 NetLab（`38.58.57.247`）无头 Chrome 访问 `https://sjtu.ow-shanghaiuniversity.com/news/`，对 `.c-stage-carousel__slide.is-racking` 连续 30 次采样 `0..2357ms` 轨迹：`blur` 自 `15px` 一路单调平滑收敛至 `0px`，`scale` 自 `1.14` 沿单一连续曲线平滑衰减至 `1.025`，离场层全程 `blur(0px)`，速度导数全程单调衰减、**零中段刹停与二次加速顿挫**（`ALL_LIVE_371_CHECKS_PASSED`）。
