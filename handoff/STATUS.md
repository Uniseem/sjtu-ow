# 当前状态

```yaml
milestone: 359 已提交（待紧接 360 构建镜像上线 RackNerd 并发布正式站协议隐私与暴雪官方新闻）——修复顶栏与个人中心头像不一致并预热三档缩略图，统一无操作 0.7s 自动保存提示与吐司反馈，取消强制填写联系方式并改为「完整游戏 ID 或联系方式二选一」报名门槛，开启公开段位时有填即公开，移除我的报名页修改邮箱行，移除注册与第三方登录境外存储勾选并改为注册右栏原位验证码确认，新增海外厂商风格底部 Cookie 确认栏，并为 bootstrap 补齐默认关于/协议/隐私正文。
round: 359-profile-auth-cookie-polish（已提交并推送，自查通过）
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

**359（2026-12-16，待紧接 360 部署）**：按用户实测反馈完成十项体验与业务收口：修复顶栏账号菜单与个人中心头像不一致、透明头像底图杂色及缩略图预热；将前后台自动保存防抖统一为无操作 `0.7s`（`700ms`）并补齐状态胶囊与保存吐司提示；取消强制填写联系方式，活动报名改为「至少一个含 `#数字` 后缀的完整游戏 ID 或至少一种联系方式」；开启公开段位（`show_rank`）时已填段位位置无论是否选入常用位置均公开点亮；移除我的报名页修改邮箱行；移除注册与第三方登录「同意数据存储在境外服务器」勾选并将邮箱注册改为右栏原位切换第 2 步验证码确认；新增海外厂商风格底部 Cookie 确认栏与页脚设置入口；为 `bootstrap` 补齐默认《关于我们》《用户协议》《隐私政策》正文。Go 整组、`apigen`、Web 整组、双端变异测试与无头 Chrome 1440/390 E2E 实测通过。见 [359 报告](rounds/359-profile-auth-cookie-polish/report.md)。

**358（2026-12-16，已部署）**：按用户指示将正式站迁至 Syntrofic RackNerd（`127.0.0.1:22887`），发布 `358-da3c2b7`（含 342–357 全部改动与新样式维护页），整库清空重建为全新 schema `43` + `bootstrap` 空骨架（沿用既有 `admin-api-key`），注入飞书公共邮箱 `noreply@syntrofic.com` SMTP（`465` SSL 登录 `235` 通过）与同机 Casdoor OIDC；将 `sjtu-ow-wesite-china-mainland-full-optimized.anylocate.cc` 切换为灰云 `CNAME sjtu-ow.syntrofic.com` 接入国内外分流（国内 NetLab `38.58.57.247` / 境外 Cloudflare for SaaS），原 BeroHost-DE 实例备份后逐个优雅停机归档。双域名三路径 `/healthz`、MCP 91 工具、三路 OIDC、邮箱接口与公网双视口 24 视图无头 Chrome 巡检全部通过；已同步 `machine-management` 与 `syntrofic/secret`。见 [358 报告](rounds/358-release-wipe-racknerd/report.md)。

**357（2026-12-16，已随 358 部署）**：按用户要求将登录页（`/accounts/login/`）与注册页（`/accounts/signup/`）改为左右双栏：左栏为微信、Google、GitHub 第三方快捷登录/注册，右栏恢复本站邮箱密码登录、邮箱验证码注册与找回密码链路；Go 后端在启用 OIDC 时同时开放全部 12 个邮箱密码与找回接口，并在 `SessionUser` 透传 `social_only` 按用户区分改密、二次认证与注销账号流程。Go 整组、`apigen`、Web 整组、双端变异测试与无头 Chrome 1440/390 截图通过。见 [357 报告](rounds/357-dual-auth-columns/report.md)。

只保留最近几轮的摘要；新加一轮时把超出的条目移到 `archive/` 的历史记录。过去的执行结果归档，当前未完成项必须仍在上面的任务/验收表。

## 历史记录

338 及更早的摘要见 [338 报告](rounds/338-teams-db-and-roster/report.md) 与 `rounds/`；移出的最近轮次摘要见 [356 摘要](archive/status-recent-356.md)、[355 摘要](archive/status-recent-355.md)、[354 摘要](archive/status-recent-354.md)、[353 摘要](archive/status-recent-353.md)、[352 摘要](archive/status-recent-352.md)、[351 摘要](archive/status-recent-351.md)、[350 摘要](archive/status-recent-350.md)、[349 至 339 摘要](archive/status-recent-349-to-339.md)、[334 摘要](archive/status-recent-334.md)、[333 摘要](archive/status-recent-333.md)、[332 摘要](archive/status-recent-332.md)、[331 摘要](archive/status-recent-331.md)、[330 摘要](archive/status-recent-330.md)、[329 摘要](archive/status-recent-329.md)、[328 摘要](archive/status-recent-328.md)、[327 摘要](archive/status-recent-327.md)、[326 摘要](archive/status-recent-326.md)、[325 摘要](archive/status-recent-325.md)、[316 摘要](archive/status-recent-316.md)、[315 摘要](archive/status-recent-315.md)、[314 摘要](archive/status-recent-314.md)、[313 摘要](archive/status-recent-313.md)、[312 摘要](archive/status-recent-312.md)、[311 摘要](archive/status-recent-311.md)、[310 摘要](archive/status-recent-310.md)、309 报告 [309 报告](rounds/309-social-login/report.md)、[308 摘要](archive/status-recent-308.md)、[307 至 305 摘要](archive/status-recent-307-to-305.md)、[304 摘要](archive/status-recent-304.md)、[303 摘要](archive/status-recent-303.md)、[302 摘要](archive/status-recent-302.md)、[301 摘要](archive/status-recent-301.md)、[300 摘要](archive/status-recent-300.md)、[299 摘要](archive/status-recent-299.md)、[298 摘要](archive/status-recent-298.md)、[297 摘要](archive/status-recent-297.md)、[296 摘要](archive/status-recent-296.md)、[295 摘要](archive/status-recent-295.md)、[294 摘要](archive/status-recent-294.md)、[293 摘要](archive/status-recent-293.md)、[292 摘要](archive/status-recent-292.md)、[291 摘要](archive/status-recent-291.md)、[290 摘要](archive/status-recent-290.md)、[289 摘要](archive/status-recent-289.md)、[288 摘要](archive/status-recent-288.md)、[286 摘要](archive/status-recent-286.md)、[285 摘要](archive/status-recent-285.md)、[284 摘要](archive/status-recent-284.md)和[此前近期历史](archive/status-recent-through-279.md)。277 以前迁出的叙述、旧里程碑表与轮次总表见 [状态历史](archive/status-through-277.md)，每轮证据见 [rounds/](rounds/)。历史快照不再更新成进度；查当前下一步只看本文件头部与交接表。
