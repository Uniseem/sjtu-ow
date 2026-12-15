# 当前状态

```yaml
milestone: 341 已部署——正式站 BeroHost-DE 自 2026-12-15 北京时间 18:55 起运行 341-11236f2（含 338–340：战队页与首页数据化、MCP 精简与全量中文说明、公开仓库 skills/sjtu-ow-mcp），schema 42；升级前备份于 /root/sjtu-ow-backups/release-341-20261215-105041/。
round: 351-fix-head-top-clip（已完成并推送，自查通过，未部署）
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

**351（2026-12-16，已完成未部署）**：修 350 的回归：`<main>` 的 `overflow: clip` 把页头拉到顶栏下面那一截裁掉了，顶栏后面露出白带；改成只裁横向（`overflow-x: clip`）。`cd web && pnpm test` 退出 0。见 [351 报告](rounds/351-fix-head-top-clip/report.md)。

**350（2026-12-16，已完成未部署）**：按用户三条反馈：底纹换成站点自己的小折角（站标形状、站点色板、48 秒漂移）；页头改成吸顶、内容从下面盖上去、页头文字随滚动微微上移；斜线按页分方向（相邻页面相反）、每页高度不同、进场时缓动到位。`cd web && pnpm test` 退出 0。见 [350 报告](rounds/350-f-sticky-heads-and-seams/report.md)。

**349（2026-12-16，已完成未部署）**：把动态背景铺到各个页面：色块拼接背景提到 `body` 上（所有浅色页面都有），深色舞台（首页深色区块、活动详情页头、成员主页页头、账号页）加两团漂移柔光；页头轮播与斜线微光沿用 347。`cd web && pnpm test` 退出 0。见 [349 报告](rounds/349-f-site-wide-backgrounds/report.md)。

**348（2026-12-16，已完成未部署）**：用户要求成员页改回带背景的横幅名片：两块（管理组、全体成员）都用回 `MemberNameCard`，管理组带职务牌、全体成员不带身份牌；删除 347 新增的两套卡片与样式，页头标题改回「成员展示」。`cd web && pnpm test` 退出 0。见 [348 报告](rounds/348-f-members-wall-restore/report.md)。

**347（2026-12-16，已完成未部署）**：按用户六条反馈改版：文章面板放宽到 40 字并让目录贴身；去掉战队页 ROSTER 那行与分隔线；队员名片把位置改成右上角标、突出战网 ID；页头背景改成五张官方横幅的轮播（景深对焦）并给斜线加沿线微光；文章页铺小色块动态背景、战队页换柔光漂移；成员页只留「管理组」和「全体成员」两块（管理组另一套名片，无分组、无筛选）。`cd web && pnpm test` 退出 0，1440/390 截图与轮播实测通过。见 [347 报告](rounds/347-f-feedback-batch/report.md)。

**346（2026-12-16，已完成未部署）**：按用户指出的三处（页头与正文之间的平线、正文没有字号体系、页脚平线）先调研四个游戏官网的字号/行高/文本宽度/接缝做法，再改：全站字号改为等差数列（步长 4px，12–56）、行高落在 4px 网格、正文行长 36rem；页头舞台与页脚改成同向浅斜切 + 细亮线，战队页舞台塞进斜切之下。只改 `web/packages/styles/input.css`（+248 行）。`cd web && pnpm test` 退出 0，1440/390 截图复核。见 [346 报告](rounds/346-f-type-scale-and-seams/report.md)。

**345（2026-12-16，已完成未部署）**：按用户要求巡检并打磨主要界面（避免 AI 味）：新增 `components/SquadCard.vue`，战队页与首页战队块共用同一套名片；活动主卡事实栏改短日期并禁止断行；正文二级标题去掉橙色竖条；活动名单位置图标按角色上色；修 344 遗留的名片角色色被默认值盖住。页头页脚、成员墙与成员主页、登录注册、个人中心、404 看过后未改。`cd web && pnpm test` 退出 0，1440/390 截图复核无横向溢出。见 [345 报告](rounds/345-f-main-pages-polish/report.md)。

**344（2026-12-16，已完成未部署）**：按用户要求重设计战队页（参考 OW 游戏内框与美术风格）：`web/apps/site/src/pages/Teams.vue` 重写，`web/packages/styles/input.css` 新增 `c-tm-*` 样式块（深色竞技场舞台、切角战队框、位置构成读数、队员名片卡），`web/packages/shared/src/pictures.ts` 加 `heroSlugByName()`；数据、链接与空态文案不变。`cd web && pnpm test` 退出 0，无头 Chrome 1440/768/390 截图核对无横向溢出。见 [344 报告](rounds/344-f-teams-arena-redesign/report.md)。

**343（2026-12-16，已完成未部署）**：按用户要求把旧站（Django）代码移到 `old` 分支：从 `5c255df` 建 `old` 并双推；`main` 删除 784 个旧站文件（Django 各应用、`templates/`、`static/js|css|vendor`、`assets/`、`locale/`、`sjtu_ow/`、根目录 `manage.py`/`pyproject.toml`/`uv.lock`/`conftest.py`/`Dockerfile`/`.env.example`、`scripts/` 旧站脚本、`deploy/` 旧站文件），保留新栈仍在用的 `static/img/` 与 `deploy/` 新栈文件；改 `e2e/caddy/smoke.sh`、`scripts/remote-check.sh`、`deploy/cutover.sh` 三处接线，文档与 `THIRD_PARTY_NOTICES.md` 同步标注旧站在 `old` 分支。`cd web && pnpm test` 退出 0。见 [343 报告](rounds/343-move-legacy-to-old-branch/report.md)。

**342（2026-12-16，已完成未部署）**：按用户要求清除仓库里全部前端约束描述与前端设计 skill：删除 `docs/frontend-migration.md`、`docs/rewrite-research/07-frontend.md`、`docs/design-details.md`、`docs/final-batch.md`，剥除 `design.md` 第 13 章、`design-next.md` 与 `12-architecture.md` 的前端约束章节、`admin.md` 布局与 `b-*` 组件、`legacy-guide.md` 视觉与字体小节、`development.md` 前台浏览器与对拍小节、`pitfalls.md` 与 `REVIEW-GUIDE.md` 的前端条目；删除源码守卫与前端验收工具（`guards.test.ts` ×2、`styles.test.mjs`、`browser-check.mjs` ×2、`budget.mjs`、`e2e/parity/`、`e2e/journeys/`、`scripts/screens.mjs`、`scripts/journey.mjs`）；卸载全局 `impeccable` 前端设计 skill 与仓库内 `.impeccable/`。历史轮次记录（`handoff/rounds/`、`handoff/archive/`、`design.md` 附录 D）与冻结旧站代码不动。见 [342 报告](rounds/342-remove-frontend-constraints/report.md)。

**341（2026-12-15，已部署）**：正式站更新到 `11236f2`（含 338–340），备份、滚动切换与公网实测通过。见 [341 报告](rounds/341-release-teams-mcp/report.md)。

**340（2026-12-15，已完成）**：公开仓库内置 `skills/sjtu-ow-mcp/SKILL.md` 与 README 安装提示。见 [340 报告](rounds/340-public-mcp-skill/report.md)。

**339（2026-12-15，已完成未部署）**：精简 MCP 暴露工具、补全全量中文说明、放宽传图体积上限。见 [339 报告](rounds/339-mcp-refine/report.md)。

只保留最近几轮的摘要；新加一轮时把超出的条目移到 `archive/` 的历史记录。过去的执行结果归档，当前未完成项必须仍在上面的任务/验收表。

## 历史记录

338 及更早的摘要见 [338 报告](rounds/338-teams-db-and-roster/report.md) 与 `rounds/`；移出的最近轮次摘要见 [334 摘要](archive/status-recent-334.md)、[333 摘要](archive/status-recent-333.md)、[332 摘要](archive/status-recent-332.md)、[331 摘要](archive/status-recent-331.md)、[330 摘要](archive/status-recent-330.md)、[329 摘要](archive/status-recent-329.md)、[328 摘要](archive/status-recent-328.md)、[327 摘要](archive/status-recent-327.md)、[326 摘要](archive/status-recent-326.md)、[325 摘要](archive/status-recent-325.md)、[316 摘要](archive/status-recent-316.md)、[315 摘要](archive/status-recent-315.md)、[314 摘要](archive/status-recent-314.md)、[313 摘要](archive/status-recent-313.md)、[312 摘要](archive/status-recent-312.md)、[311 摘要](archive/status-recent-311.md)、[310 摘要](archive/status-recent-310.md)、309 报告 [309 报告](rounds/309-social-login/report.md)、[308 摘要](archive/status-recent-308.md)、[307 至 305 摘要](archive/status-recent-307-to-305.md)、[304 摘要](archive/status-recent-304.md)、[303 摘要](archive/status-recent-303.md)、[302 摘要](archive/status-recent-302.md)、[301 摘要](archive/status-recent-301.md)、[300 摘要](archive/status-recent-300.md)、[299 摘要](archive/status-recent-299.md)、[298 摘要](archive/status-recent-298.md)、[297 摘要](archive/status-recent-297.md)、[296 摘要](archive/status-recent-296.md)、[295 摘要](archive/status-recent-295.md)、[294 摘要](archive/status-recent-294.md)、[293 摘要](archive/status-recent-293.md)、[292 摘要](archive/status-recent-292.md)、[291 摘要](archive/status-recent-291.md)、[290 摘要](archive/status-recent-290.md)、[289 摘要](archive/status-recent-289.md)、[288 摘要](archive/status-recent-288.md)、[286 摘要](archive/status-recent-286.md)、[285 摘要](archive/status-recent-285.md)、[284 摘要](archive/status-recent-284.md)和[此前近期历史](archive/status-recent-through-279.md)。277 以前迁出的叙述、旧里程碑表与轮次总表见 [状态历史](archive/status-through-277.md)，每轮证据见 [rounds/](rounds/)。历史快照不再更新成进度；查当前下一步只看本文件头部与交接表。
