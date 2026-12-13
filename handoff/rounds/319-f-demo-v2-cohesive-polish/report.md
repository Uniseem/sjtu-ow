# 319-f-demo-v2-cohesive-polish · Report

- **日期**：2026-12-13
- **轮次类型**：全站视觉语言深度统一与细节打磨（按钮体系、Hero 黄金高度与校徽几何、首尾战术装饰线、卡片与详情页统一质感）

## 改动摘要

1. **全站按钮系统（`input.css`）**：
   - 将 `.c-btn` 从旧版 `999px` 胶囊统一重构为战术圆角矩形（常规 `12px`、`.c-btn--sm` 与顶栏操作 `8px`）。
   - `.c-btn--primary` 补齐交大红微阴影；`.c-btn--secondary` 移除刺眼粗灰圈，升级为毛玻璃抬升表面（`backdrop-filter: blur(12px)`）与柔和细边框；`.c-btn--quiet`（「全部 →」）改为次级灰白悬停提亮加箭头微移；顶栏 `.c-theme .c-iconbtn` 升级为 `36×36` 带框表面色圆角小方钮。
2. **首页 Hero 黄金高度、遮罩与校徽几何（`input.css`、`Home.vue`）**：
   - 恢复 Demo v2 黄金高度 `min-height: clamp(29rem, 64svh, 38rem)`，将 `.c-hero__emblem` 提至 `.c-hero` 直属层垂直居中（`top: 50%; transform: translateY(-52%)`）并对齐容器右缘微露，使旋转大校徽完整舒展不裁半截。
   - `.c-hero::after` 升级为 98° 斜向通透渐隐 + 底部无缝溶入 `--color-bg`，透出右侧城市天际线灯火；按钮组精炼为「加入社区 →」+「加入 QQ 群」双按钮；底部 3 列毛玻璃统计卡补齐卡片阴影并将数字提升至 `30px`。
3. **首尾呼应的战术装饰系统（`input.css`、`SiteFooter.vue`）**：
   - 顶栏 `.c-masthead` 主导航桌面居中排布，下沿新增 `2px` 交大红 → 38% 守望橙 → 透明渐隐光带。
   - 页脚 `.c-footer` 隐藏旧波浪山脊剪影（保留 `ridge.svg` 引用以兼容 `styles.test.mjs`），顶部升级为 `4px` 三段硬切战术色条（`65%` 交大红 + `17%` 守望橙 + `18%` 战术钢蓝），加深暗色页脚背景层次，补齐社团一句话简介与底部分割细线。
4. **卡片、成员徽章与详情页细节统一（`input.css`、`MemberCard.vue`、`MemberWideCard.vue`、`Teams.vue`、`TournamentDetail.vue`、`TournamentActions.vue`）**：
   - `.c-feature` 桌面比例优化为 `7:5`，三列指标栏采用上下细线 + 列间竖分割线（与 Hero 统计卡同构）。
   - 成员竖卡（`18px` 圆角）与宽卡（`16px` 圆角）均补齐外投影与右上角 `#001` 毛玻璃编号；卡内头衔与位置统一为白磨砂玻璃胶囊，段位升级为琥珀金战术徽章；战队英雄标签区分深色底胶囊。
   - 详情页页头 `.c-stage` 同步移除底部山脊波浪剪影改为平整 `1px` 底线；活动详情页升级毛玻璃发光状态胶囊、琥珀橙报名人数、左文右钮均衡报名面板、带框活动说明面板，并为 `.c-panel` / `.c-rows > .c-row` / `.c-roster__item` 补齐统一 `1px` 细边框与柔和投影。

## 真实测试与验收结果

- `cd web && pnpm test`：**全部通过（exit 0）**（`vue-tsc`、Tailwind v4 构建、`site` 201/201、根测试、`admin` 测试与构建、首页 gzip 体积预算全绿）。
- `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：**`BROWSER-CHECK-OK`（exit 0）**。
- 本地实机预览（`http://127.0.0.1:3000/`）全站 8 视图截图（首页暗/浅、活动、新闻、成员、战队、活动详情、成员主页）复核：`overflow: false`、`inlineStyles: 0`，全站圆角、按钮、高度、装饰线与卡片层次前后浑然统一。
- 未改动后端 Go 代码与旧站 Django 代码，未部署生产。
