# 318-f-demo-v2-pixel-parity · Report

- **日期**：2026-12-13
- **轮次类型**：前端视觉像素级对齐（消除与 Demo v2 剩余 6 处显著差异）

## 改动摘要

1. **首页 Hero（`input.css`、`Home.vue`）**：
   - 将桌面端大校徽 `.c-hero__emblem` 改为右侧绝对定位自然裁切水印（`top: -2.5rem; right: 1rem`），`.c-hero` 移除人为拉高限制，使 Hero 紧凑自然（首屏可同时露出 Hero 统计卡与特色活动区）；主按钮「加入社区 / 查看活动」补齐右箭头图标。
2. **二级栏目页头（`input.css`）**：
   - 移除 `.c-pagehead--picture::before` 底部 4rem 山脊剪影，改为平整的 `1px` 底分割线与紧凑页头内边距（`padding-block: 3.25rem 2.75rem`）。
3. **新闻卡片（`input.css`）**：
   - 在完全保持 `PostCard.vue` DOM 与 `ui.test.ts` 兼容的前提下，通过纯 CSS 将 `.c-media__meta` 悬浮于 16:9 封面顶部（左上角深色毛玻璃分类徽章 + 交大红「置顶」徽章、右上角毛玻璃日期胶囊），封面下直接出大标题与摘要；底部 `.c-media__byline` 隐藏小方块头像，改为左作者名、右 `Chakra Petch` 阅读时长双栏对齐。
4. **活动页（`Tournaments.vue`、`input.css`）**：
   - 保留「报名中」首推 `.c-feature` 大横卡，将其余报名中、即将开放与往期活动统一合并展示在「近期与往期活动」3 列战术封面网格中（每张卡带 16:9 战术封面、左上角悬浮状态徽章与底部 `.c-event-foot` 左时间右条件/状态双栏）。
5. **成员页（`Members.vue`、`input.css`、`member-showcase.test.ts`）**：
   - 移除顶部多余分组锚点条；骨干海报卡 `.c-mgrid--poster` 改为 3 列饱满布局；全部成员位置筛选胶囊补充坦克/输出/支援/全能图标；宽卡 `.c-mcard--wide` 高度舒展至 `10.5rem` 并上下 `justify-content: space-between`。
6. **战队页（`Teams.vue`、`input.css`）**：
   - `队长` 徽章升级为 Demo v2 琥珀橙高亮胶囊（`.c-mcard__tag--captain`），编号改为两位补零 `#01`–`#05`，顶部角色信息与底部常用英雄标签拉开上下间距。

## 真实测试与验收结果

- `cd web && pnpm test`：**全部通过（exit 0）**（`vue-tsc`、`styles` 构建、`site` 201/201、根测试、`admin` 测试与构建、首页 gzip 体积预算全部通过）。
- `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：**`BROWSER-CHECK-OK`（exit 0）**。
- 本地实机预览（`http://127.0.0.1:3000/`）五大核心页（`318-home.png`、`318-tournaments.png`、`318-news.png`、`318-members.png`、`318-teams.png`）与 Demo v2 真实渲染图逐页比对：`overflow: false`、`inlineStyles: 0`，五页骨架、留白、徽章与卡片比例均与 Demo v2 高度一致。
- 未改动后端 Go 代码与旧站 Django 代码，未部署生产。
