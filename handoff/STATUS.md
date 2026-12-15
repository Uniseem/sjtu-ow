# 当前状态

```yaml
milestone: 341 已部署——正式站 BeroHost-DE 自 2026-12-15 北京时间 18:55 起运行 341-11236f2（含 338–340：战队页与首页数据化、MCP 精简与全量中文说明、公开仓库 skills/sjtu-ow-mcp），schema 42；升级前备份于 /root/sjtu-ow-backups/release-341-20261215-105041/。
round: 355-f-squad-card-ranks-and-wrap（已完成并推送，自查通过，未部署）
next_frontend: 本地预览 http://127.0.0.1:3000/（可直接保存；后台走 http://127.0.0.1:3001/）。用户指示前台视觉自行决定、做完汇报；部署仍需用户授权。待办：维护页新样式需改 proxy 挂载并重建 proxy。
next_backend: 正式站 schema 42。没有管理员账号，管理只走部署机数据卷里的管理密钥文件（admin-api-key）；个人 API 密钥与 MCP（/api/mcp，精简至 91 工具，公开 Skill 见 skills/sjtu-ow-mcp/SKILL.md）见 docs/operations.md「管理密钥与 API 密钥」。关于/协议/隐私正文、新闻栏目介绍与战队名单待用户用管理密钥经 MCP 填写。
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

**355（2026-12-16，已完成未部署）**：按用户反馈为战队选手卡新增三位置（坦克／输出／支援）段位栏与长宣言自动换行：已填段位展示位置图标与官方段位徽章，未填（或关闭公开段位）位置展示虚线描边的六角盾形 `?` 徽标；解除中部宣言行数裁切并补齐 `min-width: 0` 与 `overflow-wrap: anywhere` 支持超长中英文完整自动折行；后端新增 `00043_squad_member_ranks.sql` 迁移并在 `PublicSquadMember` 透传 `ranks`（真实用户按 `show_rank` 继承公开段位，支持条目覆盖与虚构队员填写）。Go 整组、`apigen`、Web 整组、双端变异验证与无头 Chrome 1440/390 截图通过，本地 `:8080` 与 `:3000` 已热重启。见 [355 报告](rounds/355-f-squad-card-ranks-and-wrap/report.md)。

**354（2026-12-16，已完成未部署）**：按用户截图与反馈重排战队选手卡：剔除与右上角位置标签重复的「副奶／主奶／第二输出」等位置称呼及战网前缀重复名；改为「顶部头像与选手 ID → 中部选手宣言 → 底部常用英雄」三段均衡布局；Go 后端 `PublicSquadMember` 兼容新增 `motto`（继承真实用户 `users.motto` 或条目 `note`）与 `quote`（未填宣言时由服务端经公益一言 API `v1.hitokoto.cn` 文学/诗词/哲学异步温热池随机分配互异短句，保持 `connect-src 'self'` CSP 与单接口 SSR）。Go 整组、`apigen`、Web 整组、双端变异测试与无头 Chrome 1440/390 截图通过，本地 `:8080` 与 `:3000` 已热重启。见 [354 报告](rounds/354-f-squad-card-motto-and-quotes/report.md)。

**353（2026-12-16，已完成未部署）**：按用户截图与三条反馈修前台阅读版心与置顶切换缓动：放宽文章与说明页白卡版心（带目录桌面端白卡 `928px` + 目录 `272px` 共 `1232px`，无目录白卡 `960px`），消除首标题距白卡顶边框的 `96px` 空白（收敛至 `37px`）；站内同源普通 `<a>` 统一走 SPA 路由，并在置顶状态（`scrollY ≤ 8px`）通过 `--curtain-offset` 高度差恒等补偿与颜色 `@property` 实现斜线位置（第 1 帧 `0px` 跳变）、角度、斜线高光色及幕布顶层底色同步平滑缓动，非置顶状态维持原滚回顶部与常规斜线过渡。`cd web && pnpm test`、变异测试与无头 Chrome 逐帧实测通过，本地 `:3000` 已热重启。见 [353 报告](rounds/353-f-article-width-and-top-seam-morph/report.md)。

只保留最近几轮的摘要；新加一轮时把超出的条目移到 `archive/` 的历史记录。过去的执行结果归档，当前未完成项必须仍在上面的任务/验收表。

## 历史记录

338 及更早的摘要见 [338 报告](rounds/338-teams-db-and-roster/report.md) 与 `rounds/`；移出的最近轮次摘要见 [352 摘要](archive/status-recent-352.md)、[351 摘要](archive/status-recent-351.md)、[350 摘要](archive/status-recent-350.md)、[349 至 339 摘要](archive/status-recent-349-to-339.md)、[334 摘要](archive/status-recent-334.md)、[333 摘要](archive/status-recent-333.md)、[332 摘要](archive/status-recent-332.md)、[331 摘要](archive/status-recent-331.md)、[330 摘要](archive/status-recent-330.md)、[329 摘要](archive/status-recent-329.md)、[328 摘要](archive/status-recent-328.md)、[327 摘要](archive/status-recent-327.md)、[326 摘要](archive/status-recent-326.md)、[325 摘要](archive/status-recent-325.md)、[316 摘要](archive/status-recent-316.md)、[315 摘要](archive/status-recent-315.md)、[314 摘要](archive/status-recent-314.md)、[313 摘要](archive/status-recent-313.md)、[312 摘要](archive/status-recent-312.md)、[311 摘要](archive/status-recent-311.md)、[310 摘要](archive/status-recent-310.md)、309 报告 [309 报告](rounds/309-social-login/report.md)、[308 摘要](archive/status-recent-308.md)、[307 至 305 摘要](archive/status-recent-307-to-305.md)、[304 摘要](archive/status-recent-304.md)、[303 摘要](archive/status-recent-303.md)、[302 摘要](archive/status-recent-302.md)、[301 摘要](archive/status-recent-301.md)、[300 摘要](archive/status-recent-300.md)、[299 摘要](archive/status-recent-299.md)、[298 摘要](archive/status-recent-298.md)、[297 摘要](archive/status-recent-297.md)、[296 摘要](archive/status-recent-296.md)、[295 摘要](archive/status-recent-295.md)、[294 摘要](archive/status-recent-294.md)、[293 摘要](archive/status-recent-293.md)、[292 摘要](archive/status-recent-292.md)、[291 摘要](archive/status-recent-291.md)、[290 摘要](archive/status-recent-290.md)、[289 摘要](archive/status-recent-289.md)、[288 摘要](archive/status-recent-288.md)、[286 摘要](archive/status-recent-286.md)、[285 摘要](archive/status-recent-285.md)、[284 摘要](archive/status-recent-284.md)和[此前近期历史](archive/status-recent-through-279.md)。277 以前迁出的叙述、旧里程碑表与轮次总表见 [状态历史](archive/status-through-277.md)，每轮证据见 [rounds/](rounds/)。历史快照不再更新成进度；查当前下一步只看本文件头部与交接表。
