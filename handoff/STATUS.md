# 当前状态

```yaml
milestone: 385 已部署上线 RackNerd（web 385-8922d46 / server 383-8e4a2a2，schema 45），首页首屏 4 段轮播视频与海报升级至原生 1080p 高清（~5.2 Mbps，-1080p 新文件名绕开旧缓存）。
round: 386-architecture-doc-sync（文档按实现现状对齐；未改代码、未发版）
next_frontend: 本地预览 http://127.0.0.1:3000/（可直接保存；后台走 http://127.0.0.1:3001/）。公网正式站 https://sjtu.ow-shanghaiuniversity.com 运行 web 385-8922d46 / server 383-8e4a2a2。
next_backend: 正式站（RackNerd）当前运行 383-8e4a2a2（SQLite schema 45）。没有管理员账号，管理只走部署机数据卷里的管理密钥文件（admin-api-key，已收口禁止查看或按邮箱搜索用户注册邮箱）；个人 API 密钥与 MCP（/api/mcp，91 工具，公开 Skill 见 skills/sjtu-ow-mcp/SKILL.md）见 docs/operations.md「管理密钥与 API 密钥」。
updated: 2026-12-17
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

**386（2026-12-17，仅文档，未部署）**：按用户「根据现状改文档，改完推送，无需发版」要求，逐包核对 `server/`、`deploy/docker-compose.new.yml`、`scripts/check.sh` 与 `.github/workflows/ci.yml` 后，在 `docs/rewrite-research/12-architecture.md` 的 4/5.1/5.2/5.3/5.6/5.8/5.9/5.11/5.13/5.16/9 节追加「386 实现核对」并新增 5.17 实现现状与未实现项汇总（实际包地图、已存在但规格未写的 OIDC/API 密钥/MCP/迁移 00040–00045、已声明未实现的 sqlc/查询预算/rulecheck/变异器/生成测试/CI 镜像任务），同时在 15 节补修订记录；同步 `docs/README.md` 导航与代码地图、`docs/development.md` Go 最低版本 1.26.12；STATUS 归档 382–379 摘要。未改代码与生成物（`web/packages/api/src/gen/`、`docs/api-reference.md` 未动），本机无 Go 工具链未重跑测试与 apigen。自查通过（非独立复核）。见 [386 报告](rounds/386-architecture-doc-sync/report.md)。

**385 / 384（2026-12-16，已部署）**：将首页首屏 4 段轮播视频与海报从 `1280×720`（~1.4 Mbps）重编码升级至原生 `1920×1080` H.264 High Profile（~5.0–5.6 Mbps、`faststart`，单段 2.5–3.0 MiB）与 `1920×1080` WebP 海报，文件名切换为 `hero-01..04-1080p.{mp4,webp}` 绕开 `/assets/*` 一年 `immutable` 旧缓存；构建 `sjtu-ow-next-web:385-8922d46`（Run `49812264306`）后仅滚升 RackNerd `web` 容器（`server` / `worker` 零中断），公网实测 `hero-02-1080p.webp` 与 `hero-02-1080p.mp4`（`HTTP/2 200`，`3107877` 字节）即时生效。见 [384 报告](rounds/384-hero-video-1080p/report.md)。

**383（2026-12-16，已部署）**：构建并校验 `383-8e4a2a2` `linux/amd64` 生产镜像（Run `49809194057`，同提交 CI Run `49809070868` 全绿），在 RackNerd 建立升级前快照备份（`/root/sjtu-ow-backups/release-383-before-upgrade-20261216-133822Z/`）后滚升上线；`reconcile`、`https://sjtu.ow-shanghaiuniversity.com/healthz`、公网页脚 GitHub 链接及管理密钥邮箱隐私实测（`users_total=3 / non_empty_emails=0 / at_search_total=0 / detail email_len=0`）全部通过。见 [383 报告](rounds/383-release-382-racknerd/report.md)。

**382–379（2026-12-16）**：摘要已移入 [382–379 摘要](archive/status-recent-382-to-379.md)（382 管理接口邮箱隐私与页脚 GitHub 入口、381 发布部署、380 平滑滚轮引擎、379 发布部署）。

只保留最近几轮的摘要；新加一轮时把超出的条目移到 `archive/` 的历史记录。过去的执行结果归档，当前未完成项必须仍在上面的任务/验收表。

## 历史记录

338 及更早的摘要见 [338 报告](rounds/338-teams-db-and-roster/report.md) 与 `rounds/`；移出的最近轮次摘要见 [382–379 摘要](archive/status-recent-382-to-379.md)、[377 摘要](archive/status-recent-377.md)、[376 摘要](archive/status-recent-376.md)、[375 摘要](archive/status-recent-375.md)、[374 摘要](archive/status-recent-374.md)、[373 摘要](archive/status-recent-373.md)、[372 摘要](archive/status-recent-372.md)、[371 摘要](archive/status-recent-371.md)、[370 摘要](archive/status-recent-370.md)、[369 摘要](archive/status-recent-369.md)、[368 摘要](archive/status-recent-368.md)、[367 摘要](archive/status-recent-367.md)、[366 摘要](archive/status-recent-366.md)、[365 摘要](archive/status-recent-365.md)、[364 摘要](archive/status-recent-364.md)、[363 摘要](archive/status-recent-363.md)、[362 摘要](archive/status-recent-362.md)、[361 摘要](archive/status-recent-361.md)、[360 摘要](archive/status-recent-360.md)、[359 摘要](archive/status-recent-359.md)、[358 摘要](archive/status-recent-358.md)、[357 摘要](archive/status-recent-357.md)、[356 摘要](archive/status-recent-356.md)、[355 摘要](archive/status-recent-355.md)、[354 摘要](archive/status-recent-354.md)、[353 摘要](archive/status-recent-353.md)、[352 摘要](archive/status-recent-352.md)、[351 摘要](archive/status-recent-351.md)、[350 摘要](archive/status-recent-350.md)、[349 至 339 摘要](archive/status-recent-349-to-339.md)、[334 摘要](archive/status-recent-334.md)、[333 摘要](archive/status-recent-333.md)、[332 摘要](archive/status-recent-332.md)、[331 摘要](archive/status-recent-331.md)、[330 摘要](archive/status-recent-330.md)、[329 摘要](archive/status-recent-329.md)、[328 摘要](archive/status-recent-328.md)、[327 摘要](archive/status-recent-327.md)、[326 摘要](archive/status-recent-326.md)、[325 摘要](archive/status-recent-325.md)、[316 摘要](archive/status-recent-316.md)、[315 摘要](archive/status-recent-315.md)、[314 摘要](archive/status-recent-314.md)、[313 摘要](archive/status-recent-313.md)、[312 摘要](archive/status-recent-312.md)、[311 摘要](archive/status-recent-311.md)、[310 摘要](archive/status-recent-310.md)、309 报告 [309 报告](rounds/309-social-login/report.md)、[308 摘要](archive/status-recent-308.md)、[307 至 305 摘要](archive/status-recent-307-to-305.md)、[304 摘要](archive/status-recent-304.md)、[303 摘要](archive/status-recent-303.md)、[302 摘要](archive/status-recent-302.md)、[301 摘要](archive/status-recent-301.md)、[300 摘要](archive/status-recent-300.md)、[299 摘要](archive/status-recent-299.md)、[298 摘要](archive/status-recent-298.md)、[297 摘要](archive/status-recent-297.md)、[296 摘要](archive/status-recent-296.md)、[295 摘要](archive/status-recent-295.md)、[294 摘要](archive/status-recent-294.md)、[293 摘要](archive/status-recent-293.md)、[292 摘要](archive/status-recent-292.md)、[291 摘要](archive/status-recent-291.md)、[290 摘要](archive/status-recent-290.md)、[289 摘要](archive/status-recent-289.md)、[288 摘要](archive/status-recent-288.md)、[286 摘要](archive/status-recent-286.md)、[285 摘要](archive/status-recent-285.md)、[284 摘要](archive/status-recent-284.md)和[此前近期历史](archive/status-recent-through-279.md)。277 以前迁出的叙述、旧里程碑表与轮次总表见 [状态历史](archive/status-through-277.md)，每轮证据见 [rounds/](rounds/)。历史快照不再更新成进度；查当前下一步只看本文件头部与交接表。
