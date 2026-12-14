# 332 正式发版报告

## 结论

完成，自查通过。2026-12-14 北京时间 18:44:59 起正式站运行 `332-f65a563`（`main` `f65a563b56846dbc21afa1a0ff37239f48d7e6be`，含 313–331 全部未发布前台改动与迁移 `00039_namecard`）。健康四项、reconcile、新 worker 接管、数据完整性、资产卷和公网 16 视图检查通过；未覆盖数据库或媒体，proxy 未重建，旧镜像、回退配置和备份保留。

## 构建

- 临时发布构建分支 `release-build/332-f65a563`（只在 `f65a563` 上加一个工作流文件，构建用父提交的 `git archive` 源码树）Run [`49266489676`](https://github.com/Uniseem/sjtu-ow/actions/runs/49266489676) 成功；取回制品后已删除远端与本地临时分支、worktree。
- 制品 `images.tar.gz` 163,781,919 字节，SHA256 `56487ab1ac1e4b6577b7f71b245f73c24aa3b2e77be5661b371a41358c739d3d`：
  - `sjtu-ow-next-server:332-f65a563` `sha256:c1106691ad3c3bf37ec517cc8660261232fc357ea8a52601381e71364dc15c9d`（amd64，`10001:10001`，Go `1.26.12`）
  - `sjtu-ow-next-web:332-f65a563` `sha256:70d22fe3f9899eca472a5bbcdaf5f4ac71aee6b9206eea1131535b6fde8a0db3`（amd64，`10001:10001`）
  - 两者 `sjtuow.source` 与 OCI revision 均为 `f65a563b…`。
- 构建内探针：照生产命令以非 root 复制资产成功；资产内 14 个字体文件哈希与仓库钉住值一致，`error.css` 为新栈样式；全新库 `migrate` 到版本 39。
- 上一轮 CI：`f65a563` 的 CI Run `49253763953` go/web 全部通过。

## 生产（BeroHost-DE，`sjtu-ow-next`）

- 登录：机器管理仓库 `bero-de` 入口；`ssh-keyscan` 得到的 ED25519 指纹 `SHA256:JPKWKkSbyM/xWYrMnW60y3eVvzVMMwlMN/6kqnGsE1M` 与仓库记录一致，写入隔离 known_hosts 后 `StrictHostKeyChecking=yes` 登录；主机 `kvm17243`，`/etc/ssh/ssh_host_ed25519_key.pub` 指纹一致。全局 known_hosts 未改。
- 升级前核对：实际容器的 `config_files` 为 `/etc/contabo-apps/sjtu-ow-next.compose.json`，与机器管理仓库副本完全相同；312 镜像 ID 与 312 报告一致；schema 38、库 inode `524564`、计数 `users 1, game_accounts 1, contacts 1, site_pages 3, images 479, member_groups 1, articles 0, tournaments 0, individual_signups 0`；健康四项 ok、reconcile PASS。
- 备份：用运行中的 312 镜像 `backup --no-upload --out -` → `/root/sjtu-ow-backups/release-332-20261214-103925/current-data.tar.gz`（106,403,991 字节，SHA256 `756dfcc1482ee7c636b3cd3543496d8471eca0d4919df2dc330a7743ec06b8f6`，852 条目、850 个媒体文件），快照 quick_check ok、外键违例 0、schema 38；`rollback.compose.json` 同目录（SHA256 `38184e61…`），目录 700、文件 600。312 镜像另打 `pre-332-20261214-103925` 标签。
- 镜像：传入 `/srv/sjtu-ow/release-332/` 后 SHA256 校验 OK，`docker load` 后 ID、架构、用户、source 标签与制品清单逐项一致；核对后删除该传输压缩包。
- Compose：机器管理仓库副本只改 `web`/`server`/`worker` 三处 `image`，上传后与现行配置深比较仅这三项不同，`compose config` 通过后安装为现行配置。
- 切换（UTC）：`10:41:44` TERM 停旧 worker（owner `6c5ef0dad38018e5`，最后心跳 `10:41:43Z`）→ 等 130 秒租约自然过期（未改锁）→ `10:43:54` 起新 worker，`started_at=2026-12-14T10:43:55.168821Z`、新 owner `5640d9b7a41ae06c`，心跳持续更新（至 `10:46:44Z`）；新 worker 启动时迁移到 schema 39（`users.namecard` 已存在）→ `10:44:40` 更新 server，`10:44:46` healthy → `10:44:46` 更新 web，`10:44:59` 首页 200。
- 升级后：reconcile 三项 PASS；schema 39；库 inode `524564` 不变；业务计数与升级前完全相同；全部用户 `namecard=''`（自动分配）；proxy 容器 ID `2fb2f365…` 不变；资产卷 14 个字体文件哈希集合与仓库一致、41 张 400 宽横幅存在、`/static/css/error.css` 为新样式；服务日志 10 分钟内无 error/panic；根分区可用 57G（71%）。
- 本机经 22887 检查：`/`、`/members/`、`/news/`、`/tournaments/`、`/teams/`、`/about/`、`/accounts/login/`、`/admin/`、`/api/members` 200，未知地址 404，字体 `font/ttf` 200，`error.css` 200。

## 公网复验（`https://sjtu.ow-shanghaiuniversity.com`）

无头 Chrome，1440×900 与 390×844 各 8 个地址（`/`、`/members/`、`/news/`、`/tournaments/`、`/teams/`、`/about/`、`/accounts/login/`、未知地址）= 16 视图：
- 7 个页面 200、`js-ready`；未知地址 404（错误页无脚本，唯一的控制台错误是 404 响应本身）。
- 内联样式 0、横向溢出无、CSP 违规 0、脚本错误 0；页脚有「字体使用 HarmonyOS Sans」。
- 字体请求全部 200 且 `content-encoding: zstd`（Caddy 现场压缩生效），HarmonyOS 字体 4–6 个 face 为 loaded。
- 正式库目前没有活动和文章，所以首页只有首屏与战队区，活动带（含翼形边）不出现——数据所致，不是缺陷。
- 未登录真实账号，未代做第三方登录。

## 限制

- 维护页（502–504）仍是旧样式：proxy 挂载的是代码目录里旧站共用的 `deploy/error_pages`，换成 `error_pages_new` 需重建 proxy，本轮按「proxy 不动」未做。
- 未单独测量切换时的中断时长（server、web 各重启一次，均在十几秒内恢复 200）。

## 改动文件

- 本仓库：`handoff/rounds/332-release-328-331/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-329.md`。
- 机器管理仓库（私有）：`服务/sjtu-ow/配置/sjtu-ow-next.compose.json`（三处镜像）、`服务/sjtu-ow/README.md`、`变更记录.md`，已推送 GitHub 与 GitLab。
- 生产：`/etc/contabo-apps/sjtu-ow-next.compose.json`（三处镜像）、`/srv/sjtu-ow/release-332/`（清单与校验文件）、`/root/sjtu-ow-backups/release-332-20261214-103925/`。
