# 337 正式发版并整库清空报告

## 结论

完成，自查通过。2026-12-15 北京时间 15:27:42 起正式站运行 `337-f82c387`（`main` `f82c3874feedf4ce8bd2465740b648841892b481`，含 333–336），数据库为全新 schema 41 + 空骨架；旧库与媒体已备份并**移走**（未删除）。停机约 63 秒（15:26:39 停 worker → 15:27:42 首页 200）。

## 构建

- 临时分支 `release-build/337-f82c387`（只加工作流，构建用父提交 `git archive` 源码树）Run [`49487332475`](https://github.com/Uniseem/sjtu-ow/actions/runs/49487332475) 成功，构建后删除远端与本地分支（另：先为 `71c07bd` 建的 `release-build/335-71c07bd` 构建成功但因需要 `bootstrap` 弃用，分支已删）。
- 制品 `images.tar.gz` 163,850,395 字节，SHA256 校验 OK：
  - `sjtu-ow-next-server:337-f82c387` `sha256:b52f7a9906e12211fd9268a06b6c5de978a6859c39f3c5c6a6aeabda64511b76`（amd64，`10001:10001`，Go 1.26.12）
  - `sjtu-ow-next-web:337-f82c387` `sha256:104eb98a5f27c73e7211f1337fd707d91864ad1c633a4b4d5cd8e607b4c8e18b`（amd64，`10001:10001`）
- 探针：非 root 资产复制、14 个字体哈希与仓库一致、全新库迁移到 41、`bootstrap` 新增 12 项且再跑 0 项、`admin-key` 生成 600/UID 10001 文件。
- `main` `f82c387` CI Run `49487289830` 成功。

## 生产（BeroHost-DE，`sjtu-ow-next`）

- 登录：`bero-de`，主机键指纹与记录一致，隔离 known_hosts 严格校验。
- 升级前：现行 Compose 与机器管理仓库副本 SHA256 相同（`f6fd7e43…`）；332 镜像运行、健康四项 ok。
- 备份：旧镜像 `backup --no-upload --out -` → `/root/sjtu-ow-backups/release-337-20261215-072440/current-data.tar.gz`（106,404,321 字节；快照 quick_check ok、FK 0、schema 39、users 1、images 479；manifest 850 个媒体文件）；`rollback.compose.json` 与 `SHA256SUMS` 同目录（700/600）；332 镜像另打 `pre-337-20261215-072440`。
- 镜像传入并 `docker load`，ID/架构/用户/source 与清单一致；传输包核对后删除。Compose 只改三处镜像（深比较），`config` 通过后安装。
- 清空（UTC）：07:26:39–42 逐个 `stop -t 30` worker、server、web（proxy 继续提供维护页），确认三者已停；数据卷内容（`sjtuow.sqlite3`、`-wal/-shm/.wlock`、`originals/`、`fontuploads/`，旧库 SHA256 前缀 `712be12f`）移到 `old-data/`（106M），媒体卷内容（`fonts/ images/ r/`，249 个文件）移到 `old-media/`（3.6M），两卷确认为空。
- 新库：`compose run --rm --no-deps server migrate` → 版本 41；`bootstrap` → 新增 12 项；`admin-key` 输出丢弃（明文未离开部署机），文件 600、UID 10001、52 字节。
- 启动：07:27:28 server（07:27:35 healthy）→ worker → web，07:27:42 首页 200。
- 升级后：reconcile 三项 PASS；schema 41；非空表只有迁移默认数据与骨架（`article_categories 4`、`pages 4`、`site_pages 3`、`news_index 1`、`site_settings/backup_settings/typography_*` 默认行、`image_collections 5` 默认图集、`schedule_runs`、worker 锁/状态），`users` 只有首次使用管理密钥时创建的「站务」；worker `started_at=07:27:36Z` 且心跳更新；管理密钥调 `/api/admin/settings` 200、无密钥与伪造密钥 401；MCP `initialize` 协商 2025-06-18、身份「站务（管理密钥）」、`tools/list` 99 个、无密钥 401；资产卷 14 个字体与后台 SPA 就位；服务日志无 error/panic；proxy 容器 ID 不变；根分区可用 56G。
- 公网复验（无头 Chrome，1440×900 与 390×844 各 11 个地址）：`/`、`/news/`、`/news/?category=blizzard`、`/members/`、`/tournaments/`、`/teams/`、`/about/`、`/terms/`、`/privacy/`、`/accounts/login/` 均 200、`js-ready`、无内联样式、无横向溢出、无 CSP 违规与脚本错误；新闻页分类「全部/公告/战报/攻略/暴雪官方」；未知地址 404；访客访问 `/admin/` 转登录。

## 回退

旧数据未删：停新服务 → 把卷内新内容移开 → 从 `old-data/`、`old-media/` 移回 → 装回 `rollback.compose.json` → 启动 `pre-337-*`（即 332）镜像。

## 待用户

- 关于/协议/隐私三页正文与新闻栏目介绍为空，用管理密钥经 MCP 填写（`patch_admin_pages_id` → `post_admin_pages_id_publish`，`patch_admin_news_intro` → `post_admin_news_intro_publish`）。
- 管理密钥在部署机数据卷 `admin-api-key`，用户自行 SSH 读取。
- 维护页仍是旧样式（proxy 未改，同 332）。
- 用户本人重新登录会得到新账号；个人 API 密钥需登录后在后台生成（未代做第三方登录，未实测）。

## 改动文件

- 本仓库：`handoff/rounds/337-release-wipe/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-334.md`
- 机器管理仓库：`服务/sjtu-ow/配置/sjtu-ow-next.compose.json`、`服务/sjtu-ow/README.md`、`变更记录.md`（已推 GitHub 与 GitLab）
- 生产：`/etc/contabo-apps/sjtu-ow-next.compose.json`（三处镜像）、数据卷与媒体卷（新库）、`/root/sjtu-ow-backups/release-337-20261215-072440/`、`/srv/sjtu-ow/release-337/`（清单与校验文件）
