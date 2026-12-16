# 369 报告：构建 369-943f1ec 镜像并滚动升级至 Syntrofic RackNerd 正式站

## 做了什么

1. **生产镜像构建（GitHub Actions Run `49755193111`）**：
   - 从第 368 轮已通过 CI（Run `49754637515`）的提交 `943f1ec99a4d13968f7212ed92bf1257a7579020` 干净 `git archive` 树构建 `linux/amd64` 镜像：
     - `sjtu-ow-next-server:369-943f1ec`（`sha256:b1e1627a3286b5d2a79a1440ec24a541b7e4aeea5ab341573b8785d65f9de11b`）
     - `sjtu-ow-next-web:369-943f1ec`（`sha256:b27adffd3bb192a20efaf532433fb665e2803172f7185d8fe45e930de99e29c9`）
   - `images.tar.gz` SHA-256：`b7ceb44cbc8b390703ee18802e874fe0d1fe73afc46202694e1c44f09730ed88`，探针校验通过后临时构建分支 `release-build/369-943f1ec` 已立即删除。
2. **RackNerd 升级前快照备份与滚动升级**：
   - 在 RackNerd 校验 SHA-256 并预导入镜像后，按序 `docker stop -t 30` 优雅停止 `sjtu-ow-next-worker-1` 与 `sjtu-ow-next-server-1`。
   - 将 `sjtu-ow-next-data`、`sjtu-ow-next-media`、`rollback.compose.json` 与 `previous-images.txt`（`367-63ff55e`）完整快照至 `/root/sjtu-ow-backups/release-369-before-upgrade-20261216-084204Z/`（`current-data-media.tar.gz` SHA-256 `ce8caf8c5e400435801bafabb98023a17b49ba2801e9e2b57deaf0ecf5f9f688`）。
   - 更新 `/opt/syntrofic/sjtu-ow/docker-compose.json` 至 `369-943f1ec`，确认 SQLite schema `44` 后启动 `web`、`server`、`worker`，清理临时目录，并确认新 `worker` 容器接管租约持续刷新心跳，线上既有真实用户（`注册成员 1`，`#2 星河`）与两条已发布暴雪官方《守望先锋》资讯完整无损。
3. **三仓运维台账同步**：
   - 同步更新 `machine-management`（`服务/sjtu-ow/README.md`、`变更记录.md`）与 `syntrofic/secret`（`services/sjtu-ow/README.md`、`servers/racknerd.md`、`push-log/2026-12-16-005.md`）。

## 验证结果

1. **双域名六路径 `/healthz` 与 `reconcile`**：
   - `sjtu.ow-shanghaiuniversity.com` 与 `sjtu-ow.syntrofic.com` 经 RackNerd 源站（`104.223.113.108`）、国内 NetLab（`38.58.57.247`）、境外 Cloudflare for SaaS（`198.18.8.60`）共 6 条 HTTPS `/healthz` 全部返回 `200` `{"status":"ok"}`（四项全绿）。
   - `sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`），宿主机根分区可用约 `65.5 GiB`（已用 `49%`）。
2. **国内 NetLab（`38.58.57.247`）全新冷缓存无头 Chrome 全链路实测与截图目视核验**（`verify-live-369.mjs`）：
   - `/` 原始 SSR HTML 在 `<link rel="stylesheet">` 之前输出 `7` 条传递 `modulepreload` 与直出 `<video autoplay>`；冷缓存访问 `jsReady` 耗时 `4430ms`（`< 6s`），首页背景视频起播耗时 `3971ms`，全程无 `.c-nojs` 误报警。
   - **跨越首段边界连续播放实测**：在 12.6MB 中文字重 TTF 仍在后台下载期间，连续 7 秒每秒采样激活 `<video>`（`currentTime`：`2.75s -> 3.75s -> 4.75s -> 0.82s -> 1.82s -> 2.82s -> 3.82s`），7 次采样全部 `paused === false`，实现 **0 停帧无缝循环与轮换**。
   - `/news/`：捕获页头轮播首帧与切第 2 张时的 `.is-racking` 镜头由虚入实景深拉焦（Rack-Focus DOF），以及明亮舞台 `c-gpu-ground-light` 与斜切接缝流光 `c-seam-glint` 合成层动画。
   - `/teams/`：落定 `#0d1322` 深色竞技场，`c-arena-drift` 与 `c-gpu-ground-dark` 双 GPU 动态层正常运转。
   - `/news/overwatch-season-6-chasing-shadows/`：下滑至 `720px` 时右侧 `.c-toc--side` 目录稳固吸顶且右下角「↑ 回到顶部」悬浮按钮正常浮现；`1440×900` 与 `390×844` 双视口零横向溢出、零控制台报错（`ALL_LIVE_369_CHECKS_PASSED`）。
