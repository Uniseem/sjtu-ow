# 358 正式发版、迁入 RackNerd 国内外分流并整库清空报告

## 结论

完成，自查通过。2026-12-16 北京时间 02:24 起，正式站 `https://sjtu.ow-shanghaiuniversity.com` 已迁至 Syntrofic **RackNerd**（`104.223.113.108`，回环 `127.0.0.1:22887`），运行 `358-da3c2b7`（`main` `da3c2b77608ad125e8b39bda31ddcc25381bece1`，含 342–357 全部改动），数据库为全新 schema `43` + `bootstrap` 空骨架，启用新样式维护页、同机 Casdoor OIDC（微信／Google／GitHub）与飞书公共邮箱 `noreply@syntrofic.com` SMTP 发信；`sjtu-ow-wesite-china-mainland-full-optimized.anylocate.cc` 已改为灰云 CNAME 指向 `sjtu-ow.syntrofic.com` 接入国内外双线分流；原 BeroHost-DE 实例已完整备份并逐个优雅停止归档。

## 构建（GitHub Actions）

- 临时发布分支 `release-build/358-da3c2b7`（构建自父提交 `da3c2b77608ad125e8b39bda31ddcc25381bece1` 的 `git archive` 源码树）Run [`49612239976`](https://github.com/Uniseem/sjtu-ow/actions/runs/49612239976) 成功；取回制品并校验 `SHA256SUMS` 后已删除远端与本地临时分支及 worktree（注：首次工作流探针误用旧变量名在 Run `49612027788` 拦截，修正为 `SIGNING_KEY`/`FIELD_ENCRYPTION_KEY` 后 `49612239976` 全绿）。
- 制品 `images.tar.gz` SHA256 `4f7bd2fd5e80a3db945a3927f52f173d76391dd7d23c075a96fd17df026eed94`：
  - `sjtu-ow-next-server:358-da3c2b7` `sha256:99bca4f4d82bd1fe74e65f5ff848906702d0ea8cc830189c757892b5bff187a6`（`amd64`，`10001:10001`，Go `1.26.12`）
  - `sjtu-ow-next-web:358-da3c2b7` `sha256:33ba487115ebed588a5b3c6bc88ed7ae1e85d3ebe3c81afd682059cafb5cb615`（`amd64`，`10001:10001`，Node `24`）
- 构建内探针：非 root 资产拷贝（含 `error.css` 与后台 SPA）、全新库 `migrate` 到版本 `43`、`bootstrap` 新增 12 项、`admin-key` 权限核验全部通过。
- `main` `da3c2b7` CI Run `49611502676` 成功。

## BeroHost-DE 迁出前备份与优雅归档

- 严格主机键校验（`SHA256:JPKWKkSbyM/xWYrMnW60y3eVvzVMMwlMN/6kqnGsE1M`）登录 `bero-de`（`kvm17243`）。
- 备份现行 `341-11236f2` 库与媒体至 `/root/sjtu-ow-backups/release-358-before-rn-20261215-181851/`（700/600）：
  - `current-data.tar.gz`（49,513 字节，SHA256 `d51b50fab1271ff6dab0a25cd65c6cf2df30b3a3c44822887fc6b3777d3a5b4c`）
  - `rollback.compose.json`（SHA256 `8dc93626d30c9c4656590a0bfee85e9afaae2bff82577452eeacb2432c3c6e49`）
- 待 RackNerd 与双线 DNS 全部就绪后，按 `worker → server → web → proxy` 顺序逐个 `stop -t 30` 停止容器，并将 `/etc/contabo-apps/sjtu-ow-next.compose.json` 及容器策略设为 `restart: "no"`，原卷与备份未删除。

## RackNerd 正式站部署与国内外分流切换

- **主机与目录**：`racknerd-bb0b2ce`（`104.223.113.108`，可用空间 `68G`，可用内存 `6.5Gi`）；部署目录 `/opt/syntrofic/sjtu-ow/`（`docker-compose.json`、`deploy/Caddyfile`、`deploy/error_pages/maintenance.html` 采用新栈维护页样式），私有环境目录 `/etc/syntrofic/sjtu-ow/`（700，四份 `.env` 均 600）；上传临时包在校验导入后已彻底删除。
- **全新空骨架与密钥**：创建 `sjtu-ow-next-data`、`sjtu-ow-next-media`、`sjtu-ow-next_sjtuow_assets` 卷，`migrate` 至 schema `43`，`bootstrap` 建立 12 项空骨架（新闻栏目、公告/战报/攻略/暴雪官方四分类、关于/协议/隐私三页空正文）；沿用原 52 字节 `admin-api-key`（600，UID 10001）避免用户本地已配 MCP 密钥失效。
- **认证与发信接线**：`server` 配置同机 Casdoor `app-sjtu-ow` OIDC（通过 `extra_hosts: auth.syntrofic.com:104.223.113.108` 走本机 Caddy 回源避免外网拦截发现文档）；`server` 与 `worker` 配置飞书公共邮箱 `noreply@syntrofic.com`（`smtp.feishu.cn:465` SSL），在 RackNerd 实测 `SMTP_SSL` 登录返回 `235`（`FEISHU_SMTP_465_SSL_AUTH_OK`）。
- **国内外双线分流与二次 CNAME**：
  - RackNerd `/etc/caddy/syntrofic-public-apps.caddy` 与 NetLab（`38.58.57.247`）`/etc/haproxy/haproxy.cfg`、`/etc/caddy/Caddyfile` 均接入 `sjtu-ow.syntrofic.com` 与 `sjtu.ow-shanghaiuniversity.com`，经 `validate` 后热 `reload`（未重启其他服务）。
  - DNSPod `syntrofic.com` 新增 `sjtu-ow` 默认线路 `A 38.58.57.247`（RecordId `2485787697`）、境外线路 `CNAME portal-origin.chrono-well.top`（RecordId `2485787704`）及两条校验 TXT（`2485787626`、`2485787664`）。
  - Cloudflare `chrono-well.top` 登记自定义主机名 `sjtu-ow.syntrofic.com`（ID `95babdb0-a2fa-4fc0-a6eb-cfd1c3ef1aba`）与 `sjtu.ow-shanghaiuniversity.com`（ID `86297118-b091-4c23-8703-d7b884016fbb`，HTTP DCV），在 `anylocate.cc` 将 `sjtu-ow-wesite-china-mainland-full-optimized.anylocate.cc`（ID `4f1ff268010de43f9e25e0288c59e4c0`）改为灰云 `CNAME sjtu-ow.syntrofic.com`（TTL 120）后，两个自定义主机名与边缘证书均转为 `status=active, ssl=active`。

## 全链路公网验收输出

1. **双域名 × 三路径 HTTPS `/healthz` 与一致性自检**
   - `sjtu-ow.syntrofic.com` 与 `sjtu.ow-shanghaiuniversity.com` 经 RackNerd 源站直连（`104.223.113.108`）、国内 NetLab（`38.58.57.247`）、境外 Cloudflare for SaaS（`portal-origin.chrono-well.top`）共 6 条 HTTPS 请求全部返回 `{"status":"ok","checks":{"database":{"ok":true},"disk":{"ok":true},"task_backlog":{"ok":true},"worker_heartbeat":{"ok":true}}}`。
   - `sjtuow reconcile`：综合自检、`PRAGMA integrity_check`、`PRAGMA foreign_key_check` 三项均 `[PASS]`。
2. **MCP、三路 OIDC、邮箱接口与清库空骨架实测（`verify-live-358.mjs`）**
   - 无密钥调 `POST /api/mcp` 返回 `401`；管理密钥 `initialize` 协商 `2025-06-18`、`tools/list` 返回 `91` 个工具。
   - `POST /api/auth/oidc/start` 对 `wechat`、`google`、`github` 三家提供商均返回 `200` 且指向 `https://auth.syntrofic.com/...`（带对应 `provider_hint`、PKCE S256、`state`、`nonce`）。
   - `POST /api/auth/login` 与 `POST /api/auth/register` 在线上 OIDC 模式下均正常开放（空请求体返回 `422` 字段校验而非 `404`）。
   - `/api/teams` `teams=0`、`/api/members` `total=0`，确认旧库测试数据已清空。
3. **无头 Chrome 公网双视口 24 视图巡检**
   - `1440×900` 与 `390×844` 各巡检 12 个地址（`/`、`/teams/`、`/members/`、`/news/`、`/news/?category=blizzard`、`/tournaments/`、`/about/`、`/terms/`、`/privacy/`、`/accounts/login/`、`/accounts/signup/`、`/no-such-page-358/` 404）：`12/12` 全部状态码吻合、`js-ready` 就绪、无横向溢出、无违规内联样式，登录页与注册页均渲染左栏微信/Google/GitHub、右栏邮箱登录/注册双栏界面。

## 顺带观察

- 境外经 `chrono-well.top` Cloudflare for SaaS 访问时，该分区开启了 Cloudflare Browser Insights 自动注入 `beacon.min.js`，会被本站严格的 `script-src 'self'` CSP 正常拦截，不影响本站脚本水合与功能运行；按「不越界改动共享分区全局设置」未动 `chrono-well.top` 分区级 RUM 开关。

## 改动文件

- 本仓库：`docs/operations.md`、`handoff/rounds/358-release-wipe-racknerd/{request,report,review}.md`、`handoff/archive/status-recent-355.md`、`handoff/STATUS.md`
- 机器管理仓库（`Uniseem/machine-management`，`5f76430`，已双推 GitHub + GitLab）：`服务/sjtu-ow/配置/sjtu-ow-next.compose.json`、`服务/sjtu-ow/README.md`、`变更记录.md`
- 联觉律动运维仓库（`syntrofic/secret`，经独立分支与 PR 合入 `main`）：`INDEX.md`、`credentials/apps/sjtu-ow/secrets.json`、`credentials/inventory.yaml`、`servers/racknerd.md`、`services/caddy/{README.md,syntrofic-public-apps.caddy,netlab.Caddyfile,netlab-haproxy.cfg}`、`services/sjtu-ow/README.md`、`push-log/2026-12-16-001.md`
