# 364 报告：部署 363 轮正式镜像（`364-7c12120`）至 RackNerd 并完成公网双视口验收

## 1. 远端镜像构建与校验

- **构建流水线**：基于 `main` `7c121206583a95bcd37d921a56c288b30f92fcf1` 在 GitHub Actions 临时构建分支运行（Run [`49647010279`](https://github.com/Uniseem/sjtu-ow/actions/runs/49647010279)，状态 `success`；首次尝试 `49646475405` 因探针命令未指定 `--entrypoint sh` 被拦截，补齐后一次全绿），构建完成后已立即删除远端临时分支 `release-build/364-7c12120` 与本地临时 worktree。
- **构建产物与摘要**：
  - `images.tar.gz` SHA256：`bd155799f94812ed47d781941a956b133ec2858d8e9ba8b42b5e33df959a113e`
  - `sjtu-ow-next-server:364-7c12120`：`sha256:dd220456512874e4d015c71401379ad81508ffa9a9d98aaefc4d43ef39d3656b`（`linux/amd64`，UID `10001`）
  - `sjtu-ow-next-web:364-7c12120`：`sha256:337edbbf7ddab9984be95377196b9768b9b26938c6b523158ee9ec66cd07c1f6`（`linux/amd64`，UID `10001`）

## 2. RackNerd 升级前备份与平滑滚动部署

- **升级前快照备份**：在 RackNerd 建立 `/root/sjtu-ow-backups/release-364-before-upgrade-20261215-210805Z/`（`0700`/`0600`）：
  - `current-data-media.tar.gz`（含 `sjtu-ow-next-data` 与 `sjtu-ow-next-media`）：SHA256 `4e7b6fbeb9a0aeead840e22e9a2ef486bde0a9fb1202b3e63bfb4cb4eb25518f`
  - `rollback.compose.json`：SHA256 `c34a6117fc3facc98e78ed10fcbd19b9e92568a109c7f05d52bd863a31e97947`
  - `previous-images.txt`（记录 `362-46fe21f` 镜像 ID）：SHA256 `bc9307aadda117311f52127f9e9f4b9237f86c40dc718eec0bec44415d444a57`
- **平滑滚动升级**：
  - 经一次性签名下载链接在 RackNerd 校验 `SHA256SUMS` 并 `docker load` 新镜像后立即清理 `/tmp/release-364`。
  - 按 `worker` → `server` 顺序逐个 `docker stop -t 30` 优雅停止 SQLite 写进程，更新 `/opt/syntrofic/sjtu-ow/docker-compose.json` 镜像标签为 `364-7c12120`，确认 `migrate`（schema `44`）后 `up -d` 拉起 `web`、`server`、`worker`（`proxy` 保持在线不中断）。

## 3. 公网全链路与双视口浏览器验收

- **双域名×三路径 `/healthz` 与数据库一致性**：
  - `sjtu.ow-shanghaiuniversity.com` 与 `sjtu-ow.syntrofic.com` 经 RackNerd 源站（`104.223.113.108`）、国内 NetLab（`38.58.57.247`）、境外 Cloudflare for SaaS（`198.18.8.60`）共 6 条 HTTPS `/healthz` 请求全部返回 `200` `{"status":"ok"}`（四项全绿），新 `worker` 已完成租约接管并持续更新心跳。
  - 容器内 `/srv/sjtuow/sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`）。
- **公网无头 Chrome 双视口（`1440×900` / `390×844`）实测（`ALL_LIVE_364_CHECKS_PASSED`）**：
  - `/members/2/`（既有真实用户 `#2 星河`）：头像、名片与翡翠段位完整保留，`星河#56731` 右侧展示 `复制` 按钮；实测点击后剪贴板读出 `星河#56731`，按钮切换为 `✓ 已复制`（`.is-copied`），右上角弹出 `已复制游戏 ID：星河#56731` 吐司，桌面与 `390px` 移动端排版整齐无溢出。
  - `/news/overwatch-season-6-chasing-shadows/` 与 `/terms/`：置顶时 `[data-back-to-top]` 隐藏（`opacity: 0`），下滑至 `720px` 后右下角浮现 `↑ 回到顶部` 战术按钮（移动端为紧凑方形 `↑` 图标按钮），点击后平滑滚回页面顶部并自动收起；全页零违规内联样式、零控制台错误。
- **三仓台账同步**：已同步更新 `Uniseem/machine-management`（`4bd9252`，双推 GitHub + GitLab）与 `syntrofic/secret`（PR `#24` 合入 `main`）。
