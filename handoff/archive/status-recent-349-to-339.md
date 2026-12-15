# 历史近期摘要：349 至 339

**349（2026-12-16，已完成未部署）**：把动态背景铺到各个页面：色块拼接背景提到 `body` 上（所有浅色页面都有），深色舞台（首页深色区块、活动详情页头、成员主页页头、账号页）加两团漂移柔光；页头轮播与斜线微光沿用 347。`cd web && pnpm test` 退出 0。见 [349 报告](../rounds/349-f-site-wide-backgrounds/report.md)。

**348（2026-12-16，已完成未部署）**：用户要求成员页改回带背景的横幅名片：两块（管理组、全体成员）都用回 `MemberNameCard`，管理组带职务牌、全体成员不带身份牌；删除 347 新增的两套卡片与样式，页头标题改回「成员展示」。`cd web && pnpm test` 退出 0。见 [348 报告](../rounds/348-f-members-wall-restore/report.md)。

**347（2026-12-16，已完成未部署）**：按用户六条反馈改版：文章面板放宽到 40 字并让目录贴身；去掉战队页 ROSTER 那行与分隔线；队员名片把位置改成右上角标、突出战网 ID；页头背景改成五张官方横幅的轮播（景深对焦）并给斜线加沿线微光；文章页铺小色块动态背景、战队页换柔光漂移；成员页只留「管理组」和「全体成员」两块（管理组另一套名片，无分组、无筛选）。`cd web && pnpm test` 退出 0，1440/390 截图与轮播实测通过。见 [347 报告](../rounds/347-f-feedback-batch/report.md)。

**346（2026-12-16，已完成未部署）**：按用户指出的三处（页头与正文之间的平线、正文没有字号体系、页脚平线）先调研四个游戏官网的字号/行高/文本宽度/接缝做法，再改：全站字号改为等差数列（步长 4px，12–56）、行高落在 4px 网格、正文行长 36rem；页头舞台与页脚改成同向浅斜切 + 细亮线，战队页舞台塞进斜切之下。只改 `web/packages/styles/input.css`（+248 行）。`cd web && pnpm test` 退出 0，1440/390 截图复核。见 [346 报告](../rounds/346-f-type-scale-and-seams/report.md)。

**345（2026-12-16，已完成未部署）**：按用户要求巡检并打磨主要界面（避免 AI 味）：新增 `components/SquadCard.vue`，战队页与首页战队块共用同一套名片；活动主卡事实栏改短日期并禁止断行；正文二级标题去掉橙色竖条；活动名单位置图标按角色上色；修 344 遗留的名片角色色被默认值盖住。页头页脚、成员墙与成员主页、登录注册、个人中心、404 看过后未改。`cd web && pnpm test` 退出 0，1440/390 截图复核无横向溢出。见 [345 报告](../rounds/345-f-main-pages-polish/report.md)。

**344（2026-12-16，已完成未部署）**：按用户要求重设计战队页（参考 OW 游戏内框与美术风格）：`web/apps/site/src/pages/Teams.vue` 重写，`web/packages/styles/input.css` 新增 `c-tm-*` 样式块（深色竞技场舞台、切角战队框、位置构成读数、队员名片卡），`web/packages/shared/src/pictures.ts` 加 `heroSlugByName()`；数据、链接与空态文案不变。`cd web && pnpm test` 退出 0，无头 Chrome 1440/768/390 截图核对无横向溢出。见 [344 报告](../rounds/344-f-teams-arena-redesign/report.md)。

**343（2026-12-16，已完成未部署）**：按用户要求把旧站（Django）代码移到 `old` 分支：从 `5c255df` 建 `old` 并双推；`main` 删除 784 个旧站文件，保留新栈仍在用的 `static/img/` 与 `deploy/` 新栈文件；改 `e2e/caddy/smoke.sh`、`scripts/remote-check.sh`、`deploy/cutover.sh` 三处接线，文档与 `THIRD_PARTY_NOTICES.md` 同步标注旧站在 `old` 分支。`cd web && pnpm test` 退出 0。见 [343 报告](../rounds/343-move-legacy-to-old-branch/report.md)。

**342（2026-12-16，已完成未部署）**：按用户要求清除仓库里全部前端约束描述与前端设计 skill，删除源码守卫与前端验收工具；卸载全局 `impeccable` 前端设计 skill 与仓库内 `.impeccable/`。历史轮次记录与冻结旧站代码不动。见 [342 报告](../rounds/342-remove-frontend-constraints/report.md)。

**341（2026-12-15，已部署）**：正式站更新到 `11236f2`（含 338–340），备份、滚动切换与公网实测通过。见 [341 报告](../rounds/341-release-teams-mcp/report.md)。

**340（2026-12-15，已完成）**：公开仓库内置 `skills/sjtu-ow-mcp/SKILL.md` 与 README 安装提示。见 [340 报告](../rounds/340-public-mcp-skill/report.md)。

**339（2026-12-15，已完成未部署）**：精简 MCP 暴露工具、补全全量中文说明、放宽传图体积上限。见 [339 报告](../rounds/339-mcp-refine/report.md)。

这是 352 轮从 STATUS「最近轮次」移出的历史摘要，不是当前进度。
