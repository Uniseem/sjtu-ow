# 当前状态

```yaml
milestone: 367 已部署上线 RackNerd（367-63ff55e，schema 44）；368 已补齐国内冷缓存字体下载窗口内备用视频未缓冲完时的当前段无缝循环重播保护，待 369 轮打包上线正式站。
round: 368-hero-video-coldcache-loop（已提交并推送，自查通过，待 369 部署上线）
next_frontend: 本地预览 http://127.0.0.1:3000/（可直接保存；后台走 http://127.0.0.1:3001/）。公网正式站 https://sjtu.ow-shanghaiuniversity.com 运行 367-63ff55e。
next_backend: 正式站（RackNerd）当前运行 367-63ff55e（SQLite schema 44）。没有管理员账号，管理只走部署机数据卷里的管理密钥文件（admin-api-key）；个人 API 密钥与 MCP（/api/mcp，91 工具，公开 Skill 见 skills/sjtu-ow-mcp/SKILL.md）见 docs/operations.md「管理密钥与 API 密钥」。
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

**368（2026-12-16，待随 369 部署）**：针对 367 轮国内 NetLab 冷缓存实测发现的「12.6MB 中文字重 TTF 下载窗口内第 2 段备用视频未缓冲完导致首段视频播完后短暂等待」细节，在 `@sjtu-ow/shared/pictures` 新增 `shouldReplayHeroClip` 并接入 `CHeroVideoCarousel.vue`：备用槽后台提升为 `preload="auto"`（保持 `Low` 媒体优先级不抢占首屏 JS/CSS），当前段结束时若备用槽 `readyState < 3` 而当前段已缓冲就绪（`readyState >= 2`），立即从 `0s` 无缝重播当前段直至备用槽缓冲完成再交叉淡入下一段。单测、双向变异与 Web 全套构建全部通过。见 [368 报告](rounds/368-hero-video-coldcache-loop/report.md)。

**367（2026-12-16，已部署）**：构建并校验 `367-63ff55e` `linux/amd64` 生产镜像（Run `49752280624`），在 Syntrofic RackNerd 完成升级前快照备份（`/root/sjtu-ow-backups/release-367-before-upgrade-20261216-082329Z/`）后平滑滚动升级容器，双域名六路径 `/healthz` 与 `reconcile` 全绿。经国内 NetLab（`38.58.57.247`）冷缓存无头 Chrome 瀑布实测，首屏全部 7 个传递 JS 模块与首段视频 `hero-02.mp4` 均在中文字重 TTF 启动前拉完，`jsReady` 与视频起播从 `>18s` 降至 `<4.2s` 且 `.c-nojs` 误报警彻底消除；同时捕获冷缓存 ~12.6MB 中文字体下载窗口内首段视频播完（`4.92s`）切第 2 段时的缓冲等待停顿，紧接在 368/369 轮补齐无缝重播保护。见 [367 报告](rounds/367-release-366-racknerd/report.md)。

**366（2026-12-16，已随 367 部署）**：通过国内 NetLab 节点冷缓存抓包复现并彻底修复线上四项问题：① `assets.ts` 新增 `expandSSRManifest` 归并 `?vue&...` 子键与客户端静态 `imports` 传递依赖，`server.ts` 在 `<link rel="stylesheet">` 之前输出入口及全部传递 `modulepreload` 并在 `entry-client.ts` 启动时置 `js-booting`，消除 21MB TTF 字体流抢占 HTTP/2 连接导致的 18s 水合阻塞与 `.c-nojs` 误报警（保留 7 字重原始 TTF 不裁剪）；② `CHeroVideoCarousel.vue` 改为 SSR 直出 `opacity: 1` 首段 `<video autoplay muted playsinline preload="auto">` + 首帧 `poster`、双槽解码后交叉淡入与首次交互解锁/看门狗轮换；③ `CStageCarousel.vue` 在双槽按需解码基础上恢复首帧与切换时的 `blur -> 0 -> filter: none` 镜头景深拉焦（Rack-Focus DOF）；④ 明暗舞台全部改用 `inset: -360px` 独立合成层 `transform: translate3d(±360px, ∓360px, 0)` 与极光呼吸 `c-arena-drift` 恢复动态战术背景与斜切接缝流光 `c-seam-glint`，零主线程整页重绘且不影响文章吸顶目录。Web 219 项单测与构建、三组双向变异及无头 Chrome 双视口 E2E 全部通过。见 [366 报告](rounds/366-fix-preload-video-dof-ground/report.md)。

只保留最近几轮的摘要；新加一轮时把超出的条目移到 `archive/` 的历史记录。过去的执行结果归档，当前未完成项必须仍在上面的任务/验收表。

## 历史记录

338 及更早的摘要见 [338 报告](rounds/338-teams-db-and-roster/report.md) 与 `rounds/`；移出的最近轮次摘要见 [365 摘要](archive/status-recent-365.md)、[364 摘要](archive/status-recent-364.md)、[363 摘要](archive/status-recent-363.md)、[362 摘要](archive/status-recent-362.md)、[361 摘要](archive/status-recent-361.md)、[360 摘要](archive/status-recent-360.md)、[359 摘要](archive/status-recent-359.md)、[358 摘要](archive/status-recent-358.md)、[357 摘要](archive/status-recent-357.md)、[356 摘要](archive/status-recent-356.md)、[355 摘要](archive/status-recent-355.md)、[354 摘要](archive/status-recent-354.md)、[353 摘要](archive/status-recent-353.md)、[352 摘要](archive/status-recent-352.md)、[351 摘要](archive/status-recent-351.md)、[350 摘要](archive/status-recent-350.md)、[349 至 339 摘要](archive/status-recent-349-to-339.md)、[334 摘要](archive/status-recent-334.md)、[333 摘要](archive/status-recent-333.md)、[332 摘要](archive/status-recent-332.md)、[331 摘要](archive/status-recent-331.md)、[330 摘要](archive/status-recent-330.md)、[329 摘要](archive/status-recent-329.md)、[328 摘要](archive/status-recent-328.md)、[327 摘要](archive/status-recent-327.md)、[326 摘要](archive/status-recent-326.md)、[325 摘要](archive/status-recent-325.md)、[316 摘要](archive/status-recent-316.md)、[315 摘要](archive/status-recent-315.md)、[314 摘要](archive/status-recent-314.md)、[313 摘要](archive/status-recent-313.md)、[312 摘要](archive/status-recent-312.md)、[311 摘要](archive/status-recent-311.md)、[310 摘要](archive/status-recent-310.md)、309 报告 [309 报告](rounds/309-social-login/report.md)、[308 摘要](archive/status-recent-308.md)、[307 至 305 摘要](archive/status-recent-307-to-305.md)、[304 摘要](archive/status-recent-304.md)、[303 摘要](archive/status-recent-303.md)、[302 摘要](archive/status-recent-302.md)、[301 摘要](archive/status-recent-301.md)、[300 摘要](archive/status-recent-300.md)、[299 摘要](archive/status-recent-299.md)、[298 摘要](archive/status-recent-298.md)、[297 摘要](archive/status-recent-297.md)、[296 摘要](archive/status-recent-296.md)、[295 摘要](archive/status-recent-295.md)、[294 摘要](archive/status-recent-294.md)、[293 摘要](archive/status-recent-293.md)、[292 摘要](archive/status-recent-292.md)、[291 摘要](archive/status-recent-291.md)、[290 摘要](archive/status-recent-290.md)、[289 摘要](archive/status-recent-289.md)、[288 摘要](archive/status-recent-288.md)、[286 摘要](archive/status-recent-286.md)、[285 摘要](archive/status-recent-285.md)、[284 摘要](archive/status-recent-284.md)和[此前近期历史](archive/status-recent-through-279.md)。277 以前迁出的叙述、旧里程碑表与轮次总表见 [状态历史](archive/status-through-277.md)，每轮证据见 [rounds/](rounds/)。历史快照不再更新成进度；查当前下一步只看本文件头部与交接表。
