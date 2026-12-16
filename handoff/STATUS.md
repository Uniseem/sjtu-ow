# 当前状态

```yaml
milestone: 372 已完成个人设置游戏内风格常用英雄选择器（0–3 位可选）、交大×守望先锋融合矢量校徽全站替换、首页主标题双层金属配色与页脚声明精简（鸿蒙字体说明迁入 /about/），待 373 打包上线 RackNerd。
round: 372-hero-picker-crest-hero-title-footer（本地全量测试、变异与视觉验收通过，待 373 部署）
next_frontend: 本地预览 http://127.0.0.1:3000/（可直接保存；后台走 http://127.0.0.1:3001/）。公网正式站 https://sjtu.ow-shanghaiuniversity.com 当前运行 371-1f09319，即将由 373 升级。
next_backend: 本地代码已升至 SQLite schema 45（00045_user_heroes.sql）；正式站（RackNerd）当前运行 371-1f09319（schema 44），即将由 373 升级。没有管理员账号，管理只走部署机数据卷里的管理密钥文件（admin-api-key）；个人 API 密钥与 MCP（/api/mcp，91 工具，公开 Skill 见 skills/sjtu-ow-mcp/SKILL.md）见 docs/operations.md「管理密钥与 API 密钥」。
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

**372（2026-12-16，待随 373 部署）**：按用户四项新需求与参考图升级全站体验与品牌视觉：① 新增迁移 `00045_user_heroes.sql`（`users.heroes_json`，`0–3` 位可选常用英雄），接入 `GET/PATCH /api/me/profile`（`0.7s` 自动保存）、`/api/members`、`/api/members/{id}` 及战队公开阵容自动继承，并在 `/me/` 实现仿《守望先锋》游戏内英雄选择台界面（`HeroPicker.vue`：顶部 3 个斜切出战槽位 + 坦克 15 / 输出 25 / 支援 15 三栏斜切英雄头像磁贴）；② 按参考图以纯矢量贝塞尔与精确圆弧路径重绘「交通大学 × 守望先锋」融合圆形校徽（白底圆盘、钴蓝双外环与篆书「交通大學」+ 英文 + 40 齿机械齿轮、中央橙金上弧与炭灰裂环双锋），统一替换 `favicon.svg`、超采样 `favicon.ico` / `apple-touch-icon.png` / `icon-192.png` / `icon-512.png`、前后台品牌标识及独立错误页/维护页标志；③ 首页主标题「上海交通大学 / 守望先锋社区」升级为冰银钢蓝 + 暖阳熔金橙双层金属渐变与暗场立体投影、斜切双色辉光横条；④ 移除页脚底部 `.c-footer__legal` 与错误页底部非官方/暴雪版权声明小字，将 HarmonyOS Sans 字体说明迁入 `/about/`。Go 全量测试、`pnpm test`、3 项双向变异与无头 Chrome `STRICT_CSP=1` 实测全绿。见 [372 报告](rounds/372-hero-picker-crest-hero-title-footer/report.md)。

**371（2026-12-16，已部署）**：构建并校验 `371-1f09319` `linux/amd64` 生产镜像（Run `49771917883`），在 Syntrofic RackNerd 完成升级前快照备份（`/root/sjtu-ow-backups/release-371-before-upgrade-20261216-101339Z/`）后平滑滚动升级容器，双域名六路径 `/healthz`、`reconcile` 与新 `worker` 租约接管全绿。经国内 NetLab（`38.58.57.247`）无头 Chrome 对线上 `/news/` 页头景深拉焦连续 `80ms` 步进采样，确认 `blur` 与 `scale` 全程沿单段连续曲线平滑收敛，彻底消除「中间卡两次」顿挫，已同步 `machine-management` 与 `syntrofic/secret`。见 [371 报告](rounds/371-release-370-racknerd/report.md)。

**370（2026-12-16，已随 371 部署）**：针对用户反馈「那个景深，感觉有卡顿，中间会卡两次」，经无头 Chrome `80ms` 步进轨迹采样定量复现并根治：① 移除 `c-stage-rack-in` 此前设置的 `18%`、`34%`、`35%` 中间帧（CSS 规范下 `cubic-bezier(0.33, 0, 0.2, 1)` 逐段生效导致在 `~0.9s` 与 `~1.8s` 两次减速刹停至零速度后再二次/三次加速，且 `35%` 切 `filter: none` 销毁离屏滤镜表面），拆分为 `opacity`（`0.85s`）、`filter: blur(15px → 0px)`（`1.65s`）、`transform`（`5.4s`）三条仅含 `from/to` 的单段连续单调曲线；② 离场层去掉第二道 `blur()` 着色器（GPU 模糊开销减半）并将复位推迟至 `2.1s` 拉焦结束后，同时在空闲期将下一张 `2400w` 横幅提前绑定至隐藏备用 DOM `<img>` 就地 `decode()` + `rAF` 启动。单测、双向变异、全套构建与 Chrome 速度导数单调性实测全部通过。见 [370 报告](rounds/370-fix-dof-rack-focus-stutter/report.md)。

只保留最近几轮的摘要；新加一轮时把超出的条目移到 `archive/` 的历史记录。过去的执行结果归档，当前未完成项必须仍在上面的任务/验收表。

## 历史记录

338 及更早的摘要见 [338 报告](rounds/338-teams-db-and-roster/report.md) 与 `rounds/`；移出的最近轮次摘要见 [369 摘要](archive/status-recent-369.md)、[368 摘要](archive/status-recent-368.md)、[367 摘要](archive/status-recent-367.md)、[366 摘要](archive/status-recent-366.md)、[365 摘要](archive/status-recent-365.md)、[364 摘要](archive/status-recent-364.md)、[363 摘要](archive/status-recent-363.md)、[362 摘要](archive/status-recent-362.md)、[361 摘要](archive/status-recent-361.md)、[360 摘要](archive/status-recent-360.md)、[359 摘要](archive/status-recent-359.md)、[358 摘要](archive/status-recent-358.md)、[357 摘要](archive/status-recent-357.md)、[356 摘要](archive/status-recent-356.md)、[355 摘要](archive/status-recent-355.md)、[354 摘要](archive/status-recent-354.md)、[353 摘要](archive/status-recent-353.md)、[352 摘要](archive/status-recent-352.md)、[351 摘要](archive/status-recent-351.md)、[350 摘要](archive/status-recent-350.md)、[349 至 339 摘要](archive/status-recent-349-to-339.md)、[334 摘要](archive/status-recent-334.md)、[333 摘要](archive/status-recent-333.md)、[332 摘要](archive/status-recent-332.md)、[331 摘要](archive/status-recent-331.md)、[330 摘要](archive/status-recent-330.md)、[329 摘要](archive/status-recent-329.md)、[328 摘要](archive/status-recent-328.md)、[327 摘要](archive/status-recent-327.md)、[326 摘要](archive/status-recent-326.md)、[325 摘要](archive/status-recent-325.md)、[316 摘要](archive/status-recent-316.md)、[315 摘要](archive/status-recent-315.md)、[314 摘要](archive/status-recent-314.md)、[313 摘要](archive/status-recent-313.md)、[312 摘要](archive/status-recent-312.md)、[311 摘要](archive/status-recent-311.md)、[310 摘要](archive/status-recent-310.md)、309 报告 [309 报告](rounds/309-social-login/report.md)、[308 摘要](archive/status-recent-308.md)、[307 至 305 摘要](archive/status-recent-307-to-305.md)、[304 摘要](archive/status-recent-304.md)、[303 摘要](archive/status-recent-303.md)、[302 摘要](archive/status-recent-302.md)、[301 摘要](archive/status-recent-301.md)、[300 摘要](archive/status-recent-300.md)、[299 摘要](archive/status-recent-299.md)、[298 摘要](archive/status-recent-298.md)、[297 摘要](archive/status-recent-297.md)、[296 摘要](archive/status-recent-296.md)、[295 摘要](archive/status-recent-295.md)、[294 摘要](archive/status-recent-294.md)、[293 摘要](archive/status-recent-293.md)、[292 摘要](archive/status-recent-292.md)、[291 摘要](archive/status-recent-291.md)、[290 摘要](archive/status-recent-290.md)、[289 摘要](archive/status-recent-289.md)、[288 摘要](archive/status-recent-288.md)、[286 摘要](archive/status-recent-286.md)、[285 摘要](archive/status-recent-285.md)、[284 摘要](archive/status-recent-284.md)和[此前近期历史](archive/status-recent-through-279.md)。277 以前迁出的叙述、旧里程碑表与轮次总表见 [状态历史](archive/status-through-277.md)，每轮证据见 [rounds/](rounds/)。历史快照不再更新成进度；查当前下一步只看本文件头部与交接表。
