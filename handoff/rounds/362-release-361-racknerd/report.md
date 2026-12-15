# 362 报告：部署 361 轮正式镜像（`362-46fe21f`）至 RackNerd 并同步线上 SEO 站点描述

## 1. 远端镜像构建与校验

- **构建流水线**：基于 `main` `46fe21faf5638f6dc558ca5f645a0d0a030de2d5` 在 GitHub Actions 临时构建分支运行（Run [`49640869280`](https://github.com/Uniseem/sjtu-ow/actions/runs/49640869280)，状态 `success`），构建完成后已立即删除远端临时分支 `release-build/362-46fe21f` 与本地临时 worktree。
- **构建产物与摘要**：
  - `images.tar.gz` SHA256：`73cecc23d23b4e767877c3290cdb8fc350ec4fcfd6a09f6c786542510cd8ac27`
  - `sjtu-ow-next-server:362-46fe21f`：`sha256:cd89a32ac2350afba617e56a14d44043eb65075eddee9a425338da0514fa484b`（`linux/amd64`）
  - `sjtu-ow-next-web:362-46fe21f`：`sha256:7ea510da49360ed1bc453f7e23f8a8170ece69c32d259bb9618088eebfb254e6`（`linux/amd64`）
- **流水线内置探针**：校验容器非 root（UID `10001`）、4 段官网压缩视频 `hero-01..04.mp4` + 首帧海报 `hero-01..04.webp` + 34 张 `2400w` 高清横幅随镜像完整打包、全新 schema `44` `migrate`、`bootstrap`、`reconcile` 三项全绿。

## 2. RackNerd 升级前备份与平滑滚动部署（schema `43 -> 44`）

- **升级前快照备份**：在 RackNerd（`104.223.113.108`）建立备份目录 `/root/sjtu-ow-backups/release-362-before-upgrade-20261215-203409Z/`：
  - `current-data-media.tar.gz`（含 `sjtu-ow-next-data` 与 `sjtu-ow-next-media`）：SHA256 `a8bffb5776b279d6ebf94e2cefad353ac6bc10725827ef272c6b15e0b885c945`
  - `rollback.compose.json`：SHA256 `b8ef8907a1ae130bc4c079971c23a06450c97f59eca5c845e86ad74fe06ec5dd`
  - `previous-images.txt`（记录 `360-966a68d` 镜像 ID）：SHA256 `a01d25aa2825940c34a54d358b2c36c5af16efff7998e5a9c13e0f1732ba1150`
- **滚动切换与迁移**：
  - 通过一次性签名 URL 在 RackNerd 下载并校验 `images.tar.gz` SHA256 一致后 `docker load`，立即清理 `/tmp/release-362` 临时目录（未在 RackNerd 本机执行任何编译，未传输任何 GitHub 凭据）。
  - 更新 `/opt/syntrofic/sjtu-ow/docker-compose.json` 中 `web`、`server`、`worker` 镜像标签为 `362-46fe21f`。
  - 按 `worker` → `server` 顺序逐个 `stop -t 30` 优雅停止写进程，以一次性容器执行 `/srv/sjtuow/sjtuow migrate` 将线上 SQLite 数据库平滑迁移至 **version 44**（`00044_squad_kind`），随后 `up -d` 拉起新容器（`proxy` 无需重建，未中断 TLS 入口）。

## 3. 线上 SEO 站点描述同步与全链路验收

- **线上 SEO 站点描述同步**：通过数据卷管理密钥调用 `PATCH /api/admin/settings`（乐观锁 `base_version`）将线上 `site_settings.site_description` 更新为覆盖「SJTU-OW / 上海交通大学守望先锋社区 / 上海交大守望先锋社团 / 校队战队 / 教练组 / 高校电竞活动报名 / 成员名片展示」的完整 SEO 描述（全程内存态调用，零明文落盘或回显）。
- **双域名三路径 `/healthz`、`reconcile` 与 Range 视频流校验**：
  - `sjtu.ow-shanghaiuniversity.com` 与 `sjtu-ow.syntrofic.com` 分别经 RackNerd 源站（`104.223.113.108`）、国内 NetLab（`38.58.57.247`）、境外 Cloudflare for SaaS（`portal-origin.chrono-well.top`）共 6 条 HTTPS `/healthz` 请求均返回 HTTP `200` `{"status":"ok"}`（数据库、媒体卷、worker 心跳、静态资产四项全绿）。
  - 容器内 `/srv/sjtuow/sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`，无孤儿媒体）。
  - `curl -r 0-1023 -I https://sjtu.ow-shanghaiuniversity.com/assets/ow/videos/hero-02.mp4` 返回 `HTTP/2 206`、`content-type: video/mp4`、`accept-ranges: bytes`。
  - `/sitemap.xml` 包含 `/`、`/news/`、`/tournaments/`、`/teams/`、`/members/`、`/about/`、`/terms/`、`/privacy/` 及两条已发布暴雪官方新闻（且不包含任何 `/members/<id>/` 个人详情页）；`/robots.txt` 返回 `Allow: /` 与 `Sitemap: https://sjtu.ow-shanghaiuniversity.com/sitemap.xml`。
- **线上既有数据无损校验与公网无头 Chrome 双视口 E2E**：
  - 既有真实用户 `#2 星河`（`avatar_image_id=1` 及三位置翡翠段位）与两条暴雪官方《守望先锋》资讯完整保留。
  - 无头 Chrome 在 `1440×900` 与 `390×844` 双视口实测公网 `https://sjtu.ow-shanghaiuniversity.com`（`ALL_LIVE_362_CHECKS_PASSED`）：
    1. 首页首屏自动播放官网无字幕实机压缩视频 `/assets/ow/videos/hero-02.mp4` 并按序交叉淡入轮换，旧静态 `heroes-lineup` 图已移除；`<title>`、`<meta name="description">`、`<meta name="keywords">` 与 Schema.org `Organization` + `WebSite` JSON-LD 完整生效。
    2. `/teams/` 渲染 `2400w` 官方英雄横幅与 `全部 / 代表战队 / 教练组` 三组别切换胶囊，点击「教练组」即时切换至 `?group=coach` 空态提示。
    3. `/news/` 与 `/members/` 渲染 `2400w` 官方英雄横幅、两条暴雪官方资讯卡片及用户 `#2 星河` 名片。
    4. 全站各路由横向溢出 `<= 1px`、内联 `style` 为 `0`、`document.getAnimations()` 中 `backgroundPosition` / `filter` 耗能动画数为 `0`、浏览器控制台错误为 `0`。
- **三仓台账同步**：已同步更新 `Uniseem/machine-management`（`服务/sjtu-ow/README.md`、`变更记录.md`）与 `syntrofic/secret`（`services/sjtu-ow/README.md`、`servers/racknerd.md`、`push-log/2026-12-16-003.md`）。
