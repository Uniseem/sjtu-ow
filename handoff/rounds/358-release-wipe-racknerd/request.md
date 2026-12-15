# 358 正式站迁入 RackNerd、接入国内外分流、整库清空并上线双栏登录注册

## 背景

用户连续指示：
1. 「搞完就直接部署到正式站点，同样的之前的那个正式站的相关信息可以清理掉。然后就是关于那个注册和登录，现在改成左边一栏是微信谷歌github，右边一栏把邮箱注册放回去吧。这些信息去看桌面上的联觉律动文件夹」
2. 「正式站丢到 rn 去，然后走那套国内外分流，考虑到国内的问题，可以把那个 optimized 的那个域名再 cname 一次，cname 到我们 syntrofic 的域名」

第 357 轮已在 `main`（`da3c2b7`）完成并验绿左微信/Google/GitHub、右邮箱登录/注册双栏认证代码（连同此前未部署的 342–356 全部改动与迁移 `00043_squad_member_ranks`）。本轮执行正式站构建、迁移至 Syntrofic RackNerd、全新空骨架建库、飞书公共邮箱 SMTP 与同机 Casdoor OIDC 私有环境注入、国内外双线分流接入及旧 BeroHost-DE 实例备份停用。

## 本轮范围

### 做什么
1. **构建并核验 `358-da3c2b7` `linux/amd64` 生产镜像**：在 GitHub Actions 临时分支基于 `da3c2b77608ad125e8b39bda31ddcc25381bece1` 的 `git archive` 干净源码树构建 `server` 与 `web` 镜像，通过非 root 资产拷贝、schema `43` 迁移、`bootstrap` 与 `admin-key` 探针后取回制品并删除临时分支。
2. **BeroHost-DE 旧正式站完整备份与优雅归档停机**：备份现行 `341-11236f2` 库与媒体至 `/root/sjtu-ow-backups/release-358-before-rn-20261215-181851/`，待新站切流生效后按 `worker → server → web → proxy` 顺序逐个 `stop -t 30` 停止并置 `restart: "no"`，保留原卷与备份。
3. **RackNerd 全新部署与私有凭据注入**：
   - 按 RackNerd 铁律绝不在生产机编译，仅上传已验证镜像并在导入后立即清理临时包；容器仅绑定回环 `127.0.0.1:22887`，同时启用新样式维护页（`deploy/error_pages_new/maintenance.html`）。
   - 全新数据卷执行 `migrate`（schema `43`）与 `bootstrap`（12 项空骨架：新闻栏目、公告/战报/攻略/暴雪官方四分类、关于/协议/隐私三空页），沿用原 `admin-api-key`（600，UID 10001）。
   - 通过 `/etc/syntrofic/sjtu-ow/{server,worker}.env`（600）注入飞书公共邮箱 `noreply@syntrofic.com`（`smtp.feishu.cn:465` SSL）与 Casdoor `app-sjtu-ow` OIDC 凭据（`server` 通过 `extra_hosts` 直连本机 Caddy 发现文档）。
4. **Syntrofic 国内外双线分流与二次 CNAME 接入**：
   - 在 RackNerd Caddy、NetLab HAProxy + Caddy 接入 `sjtu-ow.syntrofic.com` 与 `sjtu.ow-shanghaiuniversity.com`。
   - 在 DNSPod 为 `sjtu-ow.syntrofic.com` 配置默认线路 `A 38.58.57.247`（NetLab）与境外线路 `CNAME portal-origin.chrono-well.top`，并在 `chrono-well.top` 登记 `sjtu-ow.syntrofic.com` 与 `sjtu.ow-shanghaiuniversity.com` 两个 Cloudflare for SaaS 自定义主机名。
   - 将 `sjtu-ow-wesite-china-mainland-full-optimized.anylocate.cc` 切换为灰云 `CNAME sjtu-ow.syntrofic.com`。
5. **全链路公网验收与三仓同步**：核验源站、国内 NetLab、境外 Cloudflare for SaaS 三条 HTTPS 路径、飞书 SMTP 465 认证、MCP 91 工具、微信/Google/GitHub 三路 OIDC 跳转、邮箱接口及公网双视口 24 视图无头 Chrome 巡检；同步 `sjtu-ow`、`Uniseem/machine-management` 与 `syntrofic/secret`。

### 明确不做什么
- 不删除 BeroHost-DE 上的旧数据卷或备份目录。
- 不在任何公开或半公开日志、报告、提交中暴露任何密钥与口令。
- 不代做真实第三方个人账号扫码授权。

## 验收标准

- `sjtu-ow.syntrofic.com` 与 `sjtu.ow-shanghaiuniversity.com` 在源站直连、国内 NetLab、境外 Cloudflare for SaaS 三条路径 `/healthz` 均返回 `ok`（四项全绿）。
- 飞书 SMTP `smtp.feishu.cn:465` SSL 登录验证返回 `235`。
- 公网 `https://sjtu.ow-shanghaiuniversity.com` 无头 Chrome `1440×900` 与 `390×844` 共 24 视图全部通过，`/accounts/login/` 与 `/accounts/signup/` 均展示左栏微信/Google/GitHub、右栏邮箱登录/注册。
