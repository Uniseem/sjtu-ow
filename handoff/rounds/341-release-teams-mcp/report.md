# 341 正式发版报告

## 结论

完成，自查通过。2026-12-15 北京时间 18:55:05 起正式站 BeroHost-DE（`kvm17243`）运行 `341-11236f2`（`main` `11236f2286007e1f4f5c2333229768322dc6799e`，含 338–340）。数据库平滑迁移至 schema `42`，库 inode `524594` 不变，proxy 未重建；公网 11 路径、MCP 91 工具精简与全量说明审计、以及经公网 MCP 传图→建队→加虚构队员→公网渲染→清理闭环全部通过。

## 构建

- 临时分支 `release-build/341-11236f2`（构建用父提交 `11236f2286007e1f4f5c2333229768322dc6799e` 的 `git archive` 源码树）Run `49522382731` 成功，取回制品并校验 SHA256 后已删除远端与本地分支及临时 worktree。
- 镜像清单（均 `amd64`、`10001:10001`、`sjtuow.source=11236f2286007e1f4f5c2333229768322dc6799e`）：
  - `sjtu-ow-next-server:341-11236f2` `sha256:491f4f5cbf2fb70723e0ed07dff8d0304766efb24243be49342c5ecb1b0cb6fd`
  - `sjtu-ow-next-web:341-11236f2` `sha256:4515d18b3421057ed2bf7b961997b22b0c3cfad1acc4f88b51704d985096460f`
- 构建内探针：全新库 `migrate` 到 schema `42` 通过；非 root 资产复制通过。

## 生产切换（BeroHost-DE，`sjtu-ow-next`）

- 登录与指纹核对：`189.24.110.12:22243` ED25519 指纹 `SHA256:JPKWKkSbyM/xWYrMnW60y3eVvzVMMwlMN/6kqnGsE1M` 一致，隔离 `known_hosts` 严格校验；现行 `/etc/contabo-apps/sjtu-ow-next.compose.json` SHA256 `3db67931…` 与机器管理仓库副本逐字节一致。
- 升级前备份：`/root/sjtu-ow-backups/release-341-20261215-105041/`（目录 700、文件 600，`current-data.tar.gz` SHA256 `cf395a65…`，`rollback.compose.json` SHA256 `3db67931…`）；旧 337 镜像另打 `pre-341-20261215-105041` 标签。
- 镜像加载与配置校验：传输至 `/srv/sjtu-ow/release-341/` 校验 `SHA256SUMS` OK，`docker load` 后与 `manifest.txt` 逐项一致并删除压缩包；新 Compose 仅改 `web`/`server`/`worker` 三处 `image`，`compose config -q` 通过。
- 滚动切换（UTC）：
  - `10:52:26Z` `stop -t 30 worker` → 等待 130 秒租约自然过期
  - `10:54:38Z` 启动新 worker（迁移至 schema `42`，新 owner `519de22bb190c895`，心跳持续更新至 `10:56:09Z`）
  - `10:54:45Z` 更新 server → `10:54:51Z` `healthy`
  - `10:54:51Z` 更新 web → `10:55:05Z` 首页 `200`
- 升级后核对：`/healthz` 四项全 `ok`；`reconcile` 三项 `[PASS]`；schema `42`；库 inode `524594` 不变；proxy 容器 ID `2fb2f365…` 不变；`server`/`worker`/`web` 日志无 error/panic。

## 公网与 MCP 端到端实测（`https://sjtu.ow-shanghaiuniversity.com`）

- **鉴权门禁**：无密钥与伪造密钥调用 `/api/mcp` 和 `/api/admin/teams` 均返回 `401`。
- **MCP 精简与全量说明审计**：管理密钥（机内读取，未打印明文）调 `initialize` 协商 `2025-06-18`、身份「站务（管理密钥）」且含「管理操作指引」；`tools/list` 返回 **91 个**工具（较 337 的 99 个 / 338 理论 108 个显著精简），确认已过滤噪声/退役路由均未出现，且全部 91 个工具均有非空中文业务说明、无内部备注泄露。
- **战队空态**：`/api/teams` 返回 `{"teams":[]}`，`/teams/` 返回 `200` 且展示「还没有公开展示的战队。」、无旧静态占位词。
- **MCP 完整业务闭环（传图→建队→加虚构队员→公网渲染→清理）**：
  - 调 `post_admin_images_upload` 上传 16×16 PNG 到 `team_logo`（`img_id=1`）→ 调 `post_admin_teams` 建队（`squad_id=1`）→ 调 `post_admin_teams_id_members` 加虚构队员并绑定自定义头像 `avatar_image_id=1`。
  - 验证公网 `GET /api/teams`、`GET /teams/`、`GET /media/r/1/fill-288x288.webp`（`200`）与 `GET /`（首页战队卡 + `<dt>战队</dt><dd>1</dd>`）全部真实生效。
  - 调 `delete_admin_teams_id` 与 `delete_images_id` 清理测试数据后，`/api/teams` 恢复空态 `{"teams":[]}`。
- **公网 11 路径巡检**：`/`、`/teams/`、`/members/`、`/news/`、`/news/?category=blizzard`、`/tournaments/`、`/about/`、`/terms/`、`/privacy/`、`/accounts/login/` 均 `200`，未知路径 `/no-such-page-341/` 返回 `404`。

## 改动文件

- 本仓库：`handoff/rounds/341-release-teams-mcp/{request,report,review}.md`、`handoff/STATUS.md`
- 机器管理仓库（私有）：`服务/sjtu-ow/配置/sjtu-ow-next.compose.json`、`服务/sjtu-ow/README.md`
- 生产：`/etc/contabo-apps/sjtu-ow-next.compose.json`、`/srv/sjtu-ow/release-341/`、`/root/sjtu-ow-backups/release-341-20261215-105041/`
