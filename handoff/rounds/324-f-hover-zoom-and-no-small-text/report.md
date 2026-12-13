# Round 324 Report — 锁定 320 视觉基线：移除卡片上浮改为仅图片悬停缩放，清除全站小字与间隔号 `·`

## 完成内容

1. **设计规格先行更新**：
   - 先更新 `docs/design-next.md`（变更记录与第 324 轮视觉定稿条款），记录在 320 轮视觉底座上取消卡片悬停上浮、改为仅内部图片平滑缩放，并清除全站解释性小字与页面可见间隔号 `·`。

2. **悬停行为重构：外壳静止，仅内部图片平滑缩放（`web/packages/styles/input.css`）**：
   - 移除 `.c-mcard:hover`、`.c-feature:hover`、`.c-media:hover`、`.c-squad-banner:hover`、`.c-teams__item:hover` 的 `transform: translateY(-2px)`、`box-shadow: var(--shadow-card-hover)`、悬停边框高亮以及 `.c-mcard__name` / `.c-feature__title` / `.c-media__title` / `.c-teams__name` 的悬停下划线或变色。
   - 统一使用 `transition: transform var(--duration-image) var(--ease-standard)`，并在 `@media (hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference)` 下对 `.c-feature:hover .c-feature__img`、`.c-media:hover .c-media__pic img`、`.c-teams__item:hover .c-teams__logo img`、`.c-mcard:hover .c-mcard__img` 设置 `transform: scale(1.045)`（与 `.c-drift` 的 `scale`/`translate` 动画独立叠加，且兼容 `prefers-reduced-motion: reduce`）。

3. **移除全站小字与页面可见间隔号 `·`**：
   - **20 张战术矢量活动封面**（`web/apps/site/public/assets/ow/tactical/event-01.svg`–`event-20.svg`）：删除全部 `font-size <= 32` 的细小英文底注/顶注及 `·`（如 `TANK · DAMAGE · SUPPORT TRIAD`、`FLASHPOINT · SCORE 2 : 1` 等），完整保留中央大尺寸图形符号（`5V5`、`99:99`、`87.4M`、`PT-C`、`SJTU CUP`、`100%`、`SHANGHAI`、`GRAND FINALS`、`VS` 等）。
   - **首页**（`Home.vue`）：移除 Hero 副标题 `.c-hero__lede`、`我的安排` 行下 `.c-row__meta`（含 `·`）、主打活动 `.c-feature__facts`（含 `·`）与左下 `.c-feature__note`、新闻卡片 `:summary="true"` 摘要小字及战队横幅 `.c-squad-banner__meta` 标语小字。
   - **活动页与活动详情**（`Tournaments.vue`、`TournamentDetail.vue`、`TournamentActions.vue`）：移除主打活动 `.c-feature__facts` 与 `.c-feature__note`；近期与往期活动卡片移除 `.c-media__summary` 与 `.c-event-foot`，将活动时间移入封面右上角毛玻璃胶囊（`.c-media__pill ml-auto`），与新闻卡片结构完全对齐；活动详情移除横幅 `.c-stage__lede`、报名栏 `text-xs` 辅助说明及关联文章日期 `.c-row__meta`。
   - **新闻页**（`News.vue`）与共享卡片样式：移除新闻页头 `.c-pagehead__lede` 与卡片 `:summary="true"`；在 `input.css` 隐藏 `.c-media__byline` 与 `.c-media__facts`（保持 `@sjtu-ow/ui` 中 `PostCard.vue` / `CTournamentCard.vue` 的 SSR HTML 与 `ui.test.ts` 73 组夹具完全兼容）。
   - **成员页与战队页**（`Members.vue`、`MemberCard.vue`、`MemberWideCard.vue`、`Teams.vue`）：移除分组介绍与人数统计 `.c-group__about`、成员竖卡/宽卡与战队卡底部的 `.c-mcard__motto` 小字。
   - **页脚与注册页**（`SiteFooter.vue`、`Signup.vue`）：移除页脚 `.c-footer__statement` 与 `.c-footer__base` 声明小字（含 5 处 `·`）及 `.c-footer__grid` 底部分割线；注册页协议链接间 `·` 改为 `flex gap-4` 间距。
   - **测试与本地演示库同步**：更新 `content.test.ts`、`shell.test.ts`、`browser-check.mjs` 中针对已移除小字/页脚底栏的断言；清理本地预览演示库 `sjtuow.sqlite3` 种子头衔中的 5 处 `·`。

## 验证结果

- `cd web && pnpm test`：**全绿**（`vue-tsc --noEmit`、`@sjtu-ow/styles build`、`@sjtu-ow/site` 15 组 Vitest 含 `guards.test.ts` 与 `ui.test.ts` 73/73、客户端/SSR 生产构建与 `budget.mjs`、根 `vitest run` 19/19、`@sjtu-ow/admin test`）。
- `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：**`BROWSER-CHECK-OK`**。
- `impeccable detect --json --changed`：**`[]`**（零告警）。
- 本地生产态预览（`http://127.0.0.1:3000/`）无头 Chrome 实机截图与 DOM 校验：
  - `/`（深色/浅色首屏与下半屏）、`/tournaments/`、`/news/`、`/members/`、`/teams/`、`/tournaments/1/` 全部 `dots: 0`（页面可见文本零 `·`）、`remainingSmall: []`、`visibleByline: 0`、`inlineStyles: 0`、`overflow: false`，首页首屏 `heroBottom: 900 === innerHeight: 900`。
  - 鼠标悬停实测（`Input.dispatchMouseEvent`）：`.c-feature`、`.c-media`、`.c-squad-banner`、`.c-mcard` 全部 `deltaTop: 0`、`cardTransform: "none"`，而 `.c-feature__img`、`.c-media__pic img`、`.c-mcard__img` 精确缩放至 `1.045`（`matrix(1.045, 0, 0, 1.045, 0, 0)`）。
- 部署状态：未部署（正式站 `BeroHost-DE` 仍运行 `312-e19ec16`，待用户授权）。
