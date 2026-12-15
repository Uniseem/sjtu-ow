# 当前状态

```yaml
milestone: 358 已部署——正式站自 2026-12-16 北京时间 02:24 起迁至 Syntrofic RackNerd（127.0.0.1:22887）运行 358-da3c2b7（含 342–357：旧站迁 old、前台战队与成员名片重设计、视差吸顶与置顶斜线平滑缓动、选手宣言与公益一言缓存、三位置段位栏与虚线问号标、左微信/Google/GitHub 右邮箱双栏登录注册、新样式维护页），整库清空重建为全新 schema 43 + bootstrap 空骨架，公网经 sjtu-ow-wesite-china-mainland-full-optimized.anylocate.cc → sjtu-ow.syntrofic.com 走国内外双线分流（国内 NetLab / 境外 Cloudflare for SaaS），接入飞书公共邮箱 noreply@syntrofic.com SMTP 与同机 Casdoor OIDC；原 BeroHost-DE 备份于 /root/sjtu-ow-backups/release-358-before-rn-20261215-181851/ 并已优雅停机归档。
round: 358-release-wipe-racknerd（已部署并推送，自查通过）
next_frontend: 本地预览 http://127.0.0.1:3000/（可直接保存；后台走 http://127.0.0.1:3001/）。用户指示前台视觉自行决定、做完汇报；部署仍需用户授权。新样式维护页已随 358 在 RackNerd 正式站挂载生效。
next_backend: 正式站（RackNerd）schema 43，全新空骨架。没有管理员账号，管理只走部署机数据卷里的管理密钥文件（admin-api-key，沿用 337/341 同一把并登记于联觉律动私有台账）；个人 API 密钥与 MCP（/api/mcp，91 工具，公开 Skill 见 skills/sjtu-ow-mcp/SKILL.md）见 docs/operations.md「管理密钥与 API 密钥」。关于/协议/隐私正文、新闻栏目介绍与战队名单待用户用管理密钥经 MCP 填写。
updated: 2026-12-16
blocked_on: 公网真实账号第三方授权未代做
```

## 仍有效的运维与验收事项

| 事项 | 状态 / 下一步 |
|---|---|
| 正式站 cron | 301旧cron移出cron.d保存到本次快照目录，避免调用新容器的manage.py；新worker负责定时，心跳通过。292/298的旧cron冬令时验证保留作历史，回退时按cutover恢复。 |
| 正式站磁盘 | ✓301本站私有缓存实回收4565618688字节；用户另行明确批准的TeXLive2024.1镜像删除后门通过。成功后可用46669905920字节，约43.5GiB/29.48%，门仍为25%且5GiB，无全局prune，其他卷/备份不清。 |
| 异地备份 | 296 用户决定不考虑：不配置、不测试 R2，不再作为割接待办；已有可选功能代码保留，站点设置维持禁用 |
| 割接与试用 | ✓301用户授权立即割接，2026-10-14北京20:24:42完成。成功快照cutover-20261014142139，第一次失败及旧站恢复单列记录；独立新卷重试，没有删/覆盖库。试用站仍按291不做，回退照cutover。 |
| 其他旧复核遗留 | 设计与规格清单见 docs/rewrite-research/13-ideas-and-followups.md 和 handoff/REVIEW-GUIDE.md；不在本轮文档整理中判定已修复 |

## 最近轮次

**358（2026-12-16，已部署）**：按用户指示将正式站迁至 Syntrofic RackNerd（`127.0.0.1:22887`），发布 `358-da3c2b7`（含 342–357 全部改动与新样式维护页），整库清空重建为全新 schema `43` + `bootstrap` 空骨架（沿用既有 `admin-api-key`），注入飞书公共邮箱 `noreply@syntrofic.com` SMTP（`465` SSL 登录 `235` 通过）与同机 Casdoor OIDC；将 `sjtu-ow-wesite-china-mainland-full-optimized.anylocate.cc` 切换为灰云 `CNAME sjtu-ow.syntrofic.com` 接入国内外分流（国内 NetLab `38.58.57.247` / 境外 Cloudflare for SaaS），原 BeroHost-DE 实例备份后逐个优雅停机归档。双域名三路径 `/healthz`、MCP 91 工具、三路 OIDC、邮箱接口与公网双视口 24 视图无头 Chrome 巡检全部通过；已同步 `machine-management` 与 `syntrofic/secret`。见 [358 报告](rounds/358-release-wipe-racknerd/report.md)。

**357（2026-12-16，已随 358 部署）**：按用户要求将登录页（`/accounts/login/`）与注册页（`/accounts/signup/`）改为左右双栏：左栏为微信、Google、GitHub 第三方快捷登录/注册，右栏恢复本站邮箱密码登录、邮箱验证码注册与找回密码链路；Go 后端在启用 OIDC 时同时开放全部 12 个邮箱密码与找回接口，并在 `SessionUser` 透传 `social_only` 按用户区分改密、二次认证与注销账号流程。Go 整组、`apigen`、Web 整组、双端变异测试与无头 Chrome 1440/390 截图通过。见 [357 报告](rounds/357-dual-auth-columns/report.md)。

**356（2026-12-16，已随 358 部署）**：按用户截图反馈移除成员名片（`MemberNameCard.vue`）在三位置全选时最前面的自由职责／全能图标（`c-roleicon--open`），仅保留正常的坦克、输出、支援三位置图标与官方段位徽章；同步移除个人资料页（`ProfileFields.vue`）「对外展示为『全能』」过时提示，并微调列表名片 `.c-namecard__roles` 间距与徽章高度使三位置带段位在 `21rem` 窄三列桌面卡及 `390px` 移动端均舒适单行排布。`cd web && pnpm test`、变异测试与无头 Chrome 多视口实测通过，本地 `:3000` 已热重启。见 [356 报告](rounds/356-f-member-namecard-three-roles/report.md)。

只保留最近几轮的摘要；新加一轮时把超出的条目移到 `archive/` 的历史记录。过去的执行结果归档，当前未完成项必须仍在上面的任务/验收表。

## 历史记录

338 及更早的摘要见 [338 报告](rounds/338-teams-db-and-roster/report.md) 与 `rounds/`；移出的最近轮次摘要见 [355 摘要](archive/status-recent-355.md)、[354 摘要](archive/status-recent-354.md)、[353 摘要](archive/status-recent-353.md)、[352 摘要](archive/status-recent-352.md)、[351 摘要](archive/status-recent-351.md)、[350 摘要](archive/status-recent-350.md)、[349 至 339 摘要](archive/status-recent-349-to-339.md)、[334 摘要](archive/status-recent-334.md)、[333 摘要](archive/status-recent-333.md)、[332 摘要](archive/status-recent-332.md)、[331 摘要](archive/status-recent-331.md)、[330 摘要](archive/status-recent-330.md)、[329 摘要](archive/status-recent-329.md)、[328 摘要](archive/status-recent-328.md)、[327 摘要](archive/status-recent-327.md)、[326 摘要](archive/status-recent-326.md)、[325 摘要](archive/status-recent-325.md)、[316 摘要](archive/status-recent-316.md)、[315 摘要](archive/status-recent-315.md)、[314 摘要](archive/status-recent-314.md)、[313 摘要](archive/status-recent-313.md)、[312 摘要](archive/status-recent-312.md)、[311 摘要](archive/status-recent-311.md)、[310 摘要](archive/status-recent-310.md)、309 报告 [309 报告](rounds/309-social-login/report.md)、[308 摘要](archive/status-recent-308.md)、[307 至 305 摘要](archive/status-recent-307-to-305.md)、[304 摘要](archive/status-recent-304.md)、[303 摘要](archive/status-recent-303.md)、[302 摘要](archive/status-recent-302.md)、[301 摘要](archive/status-recent-301.md)、[300 摘要](archive/status-recent-300.md)、[299 摘要](archive/status-recent-299.md)、[298 摘要](archive/status-recent-298.md)、[297 摘要](archive/status-recent-297.md)、[296 摘要](archive/status-recent-296.md)、[295 摘要](archive/status-recent-295.md)、[294 摘要](archive/status-recent-294.md)、[293 摘要](archive/status-recent-293.md)、[292 摘要](archive/status-recent-292.md)、[291 摘要](archive/status-recent-291.md)、[290 摘要](archive/status-recent-290.md)、[289 摘要](archive/status-recent-289.md)、[288 摘要](archive/status-recent-288.md)、[286 摘要](archive/status-recent-286.md)、[285 摘要](archive/status-recent-285.md)、[284 摘要](archive/status-recent-284.md)和[此前近期历史](archive/status-recent-through-279.md)。277 以前迁出的叙述、旧里程碑表与轮次总表见 [状态历史](archive/status-through-277.md)，每轮证据见 [rounds/](rounds/)。历史快照不再更新成进度；查当前下一步只看本文件头部与交接表。
