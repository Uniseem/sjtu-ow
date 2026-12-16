# 当前状态

```yaml
milestone: 385 已部署上线 RackNerd（web 385-8922d46 / server 383-8e4a2a2，schema 45），首页首屏 4 段轮播视频与海报升级至原生 1080p 高清（~5.2 Mbps，-1080p 新文件名绕开旧缓存）。
round: 385-release-384-web-racknerd（已部署并经公网 1080p 视频与海报实测生效）
next_frontend: 本地预览 http://127.0.0.1:3000/（可直接保存；后台走 http://127.0.0.1:3001/）。公网正式站 https://sjtu.ow-shanghaiuniversity.com 运行 web 385-8922d46 / server 383-8e4a2a2。
next_backend: 正式站（RackNerd）当前运行 383-8e4a2a2（SQLite schema 45）。没有管理员账号，管理只走部署机数据卷里的管理密钥文件（admin-api-key，已收口禁止查看或按邮箱搜索用户注册邮箱）；个人 API 密钥与 MCP（/api/mcp，91 工具，公开 Skill 见 skills/sjtu-ow-mcp/SKILL.md）见 docs/operations.md「管理密钥与 API 密钥」。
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

**385 / 384（2026-12-16，已部署）**：将首页首屏 4 段轮播视频与海报从 `1280×720`（~1.4 Mbps）重编码升级至原生 `1920×1080` H.264 High Profile（~5.0–5.6 Mbps、`faststart`，单段 2.5–3.0 MiB）与 `1920×1080` WebP 海报，文件名切换为 `hero-01..04-1080p.{mp4,webp}` 绕开 `/assets/*` 一年 `immutable` 旧缓存；构建 `sjtu-ow-next-web:385-8922d46`（Run `49812264306`）后仅滚升 RackNerd `web` 容器（`server` / `worker` 零中断），公网实测 `hero-02-1080p.webp` 与 `hero-02-1080p.mp4`（`HTTP/2 200`，`3107877` 字节）即时生效。见 [384 报告](rounds/384-hero-video-1080p/report.md)。

**383（2026-12-16，已部署）**：构建并校验 `383-8e4a2a2` `linux/amd64` 生产镜像（Run `49809194057`，同提交 CI Run `49809070868` 全绿），在 RackNerd 建立升级前快照备份（`/root/sjtu-ow-backups/release-383-before-upgrade-20261216-133822Z/`）后滚升上线；`reconcile`、`https://sjtu.ow-shanghaiuniversity.com/healthz`、公网页脚 GitHub 链接及管理密钥邮箱隐私实测（`users_total=3 / non_empty_emails=0 / at_search_total=0 / detail email_len=0`）全部通过。见 [383 报告](rounds/383-release-382-racknerd/report.md)。

**382（2026-12-16，已随 383 部署）**：后端管理接口（`users/search`、`users/{id}`、`member-groups`、`member-groups/{id}/people`、`admin/log`）隐藏其他用户注册邮箱并移除邮箱搜索条件（活动报名板游戏 ID 等业务信息不受影响）；更新 `skills/sjtu-ow-mcp/SKILL.md` 增加安装配置完成后的主动能力引导与示例；在 `SiteFooter.vue` 品牌标志下方新增 GitHub 图标与仓库链接（`Uniseem/sjtu-ow`）。见 [382 报告](rounds/382-admin-email-privacy-skill-footer/report.md)。

**381（2026-12-16，已部署）**：构建并校验 `381-0d04933` `linux/amd64` 生产镜像（Run `49800995177`），在 Syntrofic RackNerd 建立升级前快照备份（`/root/sjtu-ow-backups/release-381-before-upgrade-20261216-125441Z/`）后平滑滚动升级容器，`reconcile`、`12:57:17Z` 新 `worker` 租约接管及双域名六路径 `/healthz` 全绿。经国内 NetLab（`38.58.57.247`）与境外 CF for SaaS（`198.18.8.60`）双路无头 Chrome 线上实测通过（CF `DOMContentLoaded 690ms / load 929ms`，鼠标滚轮呈 `9 -> 18 -> 27 ... -> 316px` 重质阻尼曲线，启动前 `3s` 零备用视频 `hero-01.mp4` 抢跑），已同步 `machine-management` 与 `syntrofic/secret`。见 [381 报告](rounds/381-release-380-racknerd/report.md)。

**380（2026-12-16，已随 381 部署）**：参考 Lenis 物理阻尼模型实现零新增依赖、帧率无关的指数衰减滚轮引擎（`web/apps/site/src/smooth-scroll.ts`：`current + (target - current) * (1 - exp(-lambda * dt))`，鼠标滚轮 `WHEEL_LAMBDA = 3.6` 呈现沉重压感滑停、触控板 `7.5` 保持跟手），通过 `window.scrollTo({ behavior: "instant" })` + `.ow-smooth-wheel` 临时关闭 CSS `scroll-behavior: smooth` 完整保留 `position: sticky` 与 `.c-curtain` 视差，自动放行缩放/横向/内嵌可滚容器与外源滚动条/键盘跳转、屏蔽模态框背后滚动并响应 `prefers-reduced-motion: reduce`，同时将站内 `#anchor` 与「回到顶部」按钮接入同套重质缓动；同步将 `CHeroVideoCarousel.vue` 的 `slotBSrc` 初始置空直到 `3.5s` 延迟预热，彻底清除首屏并发抢带宽。前端全量 `pnpm test`、双向变异及真实无头 Chrome 轨迹 E2E（`9px -> 209px -> 317px`、`BackToTop 229 -> 0`）全绿。见 [380 报告](rounds/380-heavy-damped-wheel-scroll/report.md)。

**379（2026-12-16，已部署）**：构建并校验 `379-88b375b` `linux/amd64` 生产镜像（Run `49798466775`），在 Syntrofic RackNerd 建立升级前快照备份（`/root/sjtu-ow-backups/release-379-before-upgrade-20261216-124106Z/`）后平滑滚动升级至 `379-88b375b`（schema `45`），`reconcile`、`12:43:28Z` 新 `worker` 租约接管及双域名六路径 `/healthz` 全绿。线上实测冷缓存首页：`10 Mbps / 120 ms` 弱网节流下水合由 `5498ms` 降至 `926ms`、整页 `load` 从超过 `11.5s` 未完收敛至 `1528ms` 完整就绪；国内 NetLab 直连 `1580ms`、境外 CF for SaaS `1637ms`。见 [379 报告](rounds/379-release-378-racknerd/report.md)。

只保留最近几轮的摘要；新加一轮时把超出的条目移到 `archive/` 的历史记录。过去的执行结果归档，当前未完成项必须仍在上面的任务/验收表。

## 历史记录

338 及更早的摘要见 [338 报告](rounds/338-teams-db-and-roster/report.md) 与 `rounds/`；移出的最近轮次摘要见 [377 摘要](archive/status-recent-377.md)、[376 摘要](archive/status-recent-376.md)、[375 摘要](archive/status-recent-375.md)、[374 摘要](archive/status-recent-374.md)、[373 摘要](archive/status-recent-373.md)、[372 摘要](archive/status-recent-372.md)、[371 摘要](archive/status-recent-371.md)、[370 摘要](archive/status-recent-370.md)、[369 摘要](archive/status-recent-369.md)、[368 摘要](archive/status-recent-368.md)、[367 摘要](archive/status-recent-367.md)、[366 摘要](archive/status-recent-366.md)、[365 摘要](archive/status-recent-365.md)、[364 摘要](archive/status-recent-364.md)、[363 摘要](archive/status-recent-363.md)、[362 摘要](archive/status-recent-362.md)、[361 摘要](archive/status-recent-361.md)、[360 摘要](archive/status-recent-360.md)、[359 摘要](archive/status-recent-359.md)、[358 摘要](archive/status-recent-358.md)、[357 摘要](archive/status-recent-357.md)、[356 摘要](archive/status-recent-356.md)、[355 摘要](archive/status-recent-355.md)、[354 摘要](archive/status-recent-354.md)、[353 摘要](archive/status-recent-353.md)、[352 摘要](archive/status-recent-352.md)、[351 摘要](archive/status-recent-351.md)、[350 摘要](archive/status-recent-350.md)、[349 至 339 摘要](archive/status-recent-349-to-339.md)、[334 摘要](archive/status-recent-334.md)、[333 摘要](archive/status-recent-333.md)、[332 摘要](archive/status-recent-332.md)、[331 摘要](archive/status-recent-331.md)、[330 摘要](archive/status-recent-330.md)、[329 摘要](archive/status-recent-329.md)、[328 摘要](archive/status-recent-328.md)、[327 摘要](archive/status-recent-327.md)、[326 摘要](archive/status-recent-326.md)、[325 摘要](archive/status-recent-325.md)、[316 摘要](archive/status-recent-316.md)、[315 摘要](archive/status-recent-315.md)、[314 摘要](archive/status-recent-314.md)、[313 摘要](archive/status-recent-313.md)、[312 摘要](archive/status-recent-312.md)、[311 摘要](archive/status-recent-311.md)、[310 摘要](archive/status-recent-310.md)、309 报告 [309 报告](rounds/309-social-login/report.md)、[308 摘要](archive/status-recent-308.md)、[307 至 305 摘要](archive/status-recent-307-to-305.md)、[304 摘要](archive/status-recent-304.md)、[303 摘要](archive/status-recent-303.md)、[302 摘要](archive/status-recent-302.md)、[301 摘要](archive/status-recent-301.md)、[300 摘要](archive/status-recent-300.md)、[299 摘要](archive/status-recent-299.md)、[298 摘要](archive/status-recent-298.md)、[297 摘要](archive/status-recent-297.md)、[296 摘要](archive/status-recent-296.md)、[295 摘要](archive/status-recent-295.md)、[294 摘要](archive/status-recent-294.md)、[293 摘要](archive/status-recent-293.md)、[292 摘要](archive/status-recent-292.md)、[291 摘要](archive/status-recent-291.md)、[290 摘要](archive/status-recent-290.md)、[289 摘要](archive/status-recent-289.md)、[288 摘要](archive/status-recent-288.md)、[286 摘要](archive/status-recent-286.md)、[285 摘要](archive/status-recent-285.md)、[284 摘要](archive/status-recent-284.md)和[此前近期历史](archive/status-recent-through-279.md)。277 以前迁出的叙述、旧里程碑表与轮次总表见 [状态历史](archive/status-through-277.md)，每轮证据见 [rounds/](rounds/)。历史快照不再更新成进度；查当前下一步只看本文件头部与交接表。
