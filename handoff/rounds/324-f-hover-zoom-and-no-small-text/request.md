# Round 324 Request — 锁定 320 视觉基线：移除卡片上浮改为仅图片悬停缩放，清除全站小字与间隔号 `·`

## 用户指令

> 就这个，去除那种上浮，鼠标放上面的时候改成仅图片会缩放响应。然后去除所有的小字和·

## 范围与设计约束

1. **视觉基线保持 320 轮（`3ed5380` / 323 回退态）不变**：
   - 保留 Demo v2 浅/暗色板、圆角矩形按钮（`12px` / `8px`）、顶栏居中胶囊导航与底部 `2px` 渐隐细线、页脚顶部 `4px` 三段色条、首页 `max(34rem, calc(100svh - 4rem - 1px))` 精确满一屏 Hero 与毛玻璃 3 列统计卡、卡片静态细边框与柔和阴影、封面悬浮毛玻璃徽章及成员/战队 `#001`/`#01` 编号与磨砂/琥珀徽章。
2. **悬停交互改为「外壳静止、仅图片缩放」**：
   - 移除 `.c-mcard`、`.c-feature`、`.c-media`、`.c-squad-banner`、`.c-teams__item` 的 `transform: translateY(-2px)`、`box-shadow: var(--shadow-card-hover)`、悬停边框变色及标题变色/下划线。
   - 鼠标悬停时仅内部图片平滑缩放：`.c-feature:hover .c-feature__img`（`scale: 1.04`）、`.c-media:hover .c-media__pic img`（`scale: 1.04`）、`.c-mcard:hover .c-mcard__img`（`transform: scale(1.045)`）、`.c-teams__item:hover .c-teams__logo img`（`scale: 1.04`），`prefers-reduced-motion: reduce` 下统一禁用动画。
3. **移除全站所有小字与页面可见间隔号 `·`**：
   - 移除 20 张战术矢量活动封面 `event-01.svg`–`event-20.svg` 中的全部细小英文底注/顶注及 `·`。
   - 移除首页（Hero 副标题、`我的安排` 元信息小字、主打活动事实行与左下角小注、新闻卡片摘要与底部作者/时长小字、战队横幅标语小字）、活动页（主打活动事实行与左下小注、活动卡片摘要与底栏小字，日期移入封面右上角毛玻璃胶囊）、活动详情（横幅摘要小字、报名面板辅助说明小字、关联文章日期小字）、新闻页（页头导语小字、卡片摘要与底部作者/时长小字）、成员页与战队页（分组描述、人数统计小字、卡片底部宣言/附注小字）、页脚（品牌简介小字与底部版权/免责声明小字）及注册页协议链接间的 `·`。
   - `@sjtu-ow/ui` 共享组件（`PostCard.vue`、`CTournamentCard.vue`）保持 SSR HTML 结构兼容 `ui.test.ts` 73 组契约夹具，通过属性与样式层隐藏 `.c-media__byline`、`.c-media__facts`；同步清理本地预览库种子数据中的 `·`。
4. **门禁与交付**：
   - 先更新 `docs/design-next.md`，再改代码与测试；
   - 通过 `cd web && pnpm test`、`site/browser-check.mjs`、`impeccable detect --json --changed` 与本地预览实机截图 + DOM 零 `·` 校验；
   - 写入 `report.md`、`review.md` 与 `handoff/STATUS.md`，单一中文提交并双远程推送 `origin` + `gitlab`，核验精确 SHA 的 GitHub Actions CI。
