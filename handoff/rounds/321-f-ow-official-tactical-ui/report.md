# 321-f-ow-official-tactical-ui · Report

## 概述

按用户拍板结论（全选 4 类部件升级 +「交大红 × 守望橙融合」配色权重 + 本地实时预览交付），先行更新 `docs/design-next.md` 规格，随后将全站核心部件全面升级为《守望先锋》官网（`overwatch.blizzard.com` / `ow.blizzard.cn`）硬朗 HUD 战术几何语言，同时严格保留 320 轮确认的首页首屏精确满一屏高度（`max(34rem, calc(100svh - 4rem - 1px))`）、`1:1` 方转长主色渐变成员/战队立绘与严格 CSP 零内联样式约束。

## 具体变更

1. **配色权重与战术半径令牌（`web/packages/styles/input.css`、`web/packages/ui/src/BrandMark.vue`）**：
   - 在 `@theme` 与 `:root { @variant dark }` 成对新增 OW 官网高能守望亮橙主行动按钮令牌 `--color-cta: #cf4308`（与白字对比度 `4.68:1 ≥ 4.5:1`）、`--color-cta-top: #f06414` / `#f46b1a`、`--color-cta-hover: #e04f0c` / `#e2560e`；收紧全局圆角令牌为硬朗微锐角（`--radius-xs: 2px`、`--radius-sm: 3px`、`--radius-md: 4px`、`--radius-lg: 4px`）。
   - `BrandMark.vue` 外框收紧为 `rx="4"` 并配 `5px` 对角切角（`.c-brand__mark`），与右侧大尺寸旋转交大齿轮校徽、`.c-tabs` 筛选选中态共同坚守**交大红**（`--color-primary`）身份锚点。
2. **45° 对角斜切按钮与筛选器（`.c-btn`、`.c-tabs`）**：
   - 全站 `.c-btn`（除纯文本 `.c-btn--quiet` 外）采用 45° 对角斜切几何（常规 `--btn-cut: 9px`、小号 `7px`），次按钮/浅框按钮/危险按钮通过 `::before`（`inset: 1px` + `--btn-cut-in: calc(var(--btn-cut) - 0.586px)`）实现包含 45° 斜切边在内的均匀 `1px` 六边形战术边框，悬停点亮守望橙边线。
   - 核心主行动按钮 `.c-btn--primary`（加入社区、查看详情、报名、注册）采用高能守望亮橙纵向渐变、上下高光暗棱与悬停 108° 斜向光束扫掠动效。
   - `.c-tabs`（新闻分类、成员职责筛选）同步采用 `7px` 对角切角战术铭牌，选中态保持交大红实底并内嵌 `2px` 守望亮橙底边（`inset 0 -2px 0 var(--color-accent)`）。
3. **HUD 满高顶栏与延伸基准线区块头（`.c-masthead`、`.c-sectionhead`）**：
   - 桌面端 `.c-nav` 升级为 `4rem` 满高 HUD 导航项，激活态去除圆润底胶囊，改为下沿 `-18deg` 斜切 `3px` 守望亮橙发光横杠与上扬暖光渐隐；主题切换 `.c-theme .c-iconbtn` 升级为 `6px` 对角切角战术方钮。
   - `.c-sectionhead` 升级为 `-16deg` 交大红 + 守望亮橙双斜切标识、`800` 字重标题与中部自动延伸至右侧操作项的 `1px` 战术基准细线（`.c-group__head` 内自动隐藏防双线）。
   - 修复 `input.css` 中覆盖 `.c-pagehead--picture` 与 `.c-stage` 底分割线的旧 `border-bottom: 0` 规则，恢复平整 `1px` 结构底线。
4. **硬朗战术卡片与英雄名录外框（`.c-stats`、`.c-feature`、`.c-media`、`.c-mcard`、`.c-squad-banner`）**：
   - Hero 底部 3 列统计舱 `.c-stats` 收紧为 `4px` 硬朗微锐角并加顶部 `2px` 红橙能量顶线，高度零变化，确保首屏 `65px + 835px = 900px` 精确满屏。
   - 主打活动 `.c-feature`、新闻/活动卡 `.c-media` 与详情横幅 `.c-stage` 顶角徽章统一为 `2px` 锐角 + `-10deg` 斜切平行四边形战术标签；卡片悬停点亮守望橙边框与 `inset 0 -3px 0 var(--color-accent)` 锁定底边。
   - 成员卡 `.c-mcard`（竖卡与宽卡）及首页 `.c-squad-banner` 在完整保留 `1:1` 方形头像 + 主色渐变蒙版基础上，升级为 `4px` 英雄名录硬朗战术框、右上角 `-10deg` 斜切琥珀边编号铭牌（`#001` / `#01`）、`2px` 锐角职责/头衔/琥珀金段位铭牌与切角 `S1`/`A2` 队徽。

## 验收结果

- `cd web && pnpm test`：通过（`vue-tsc`、`@sjtu-ow/site` 15 个测试文件 / 201 项用例、根 `styles.test.mjs` + `packages/api` 19 项用例、`@sjtu-ow/admin` 测试与构建全绿；首页壳 gzip `HTML 3348 + CSS 25017 + JS 69182 = 97547` 字节，`BUDGET-OK`）。
- `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：通过（`BROWSER-CHECK-OK`）。
- `impeccable detect --json --changed`：通过（输出 `[]`，退出码 `0`，首轮检出的 6 处 `side-tab` 告警已全部重构为全周战术边框与 `inset` 锁定底边清零）。
- 本地实时预览（`http://127.0.0.1:3000/`）无头 Chrome 8 视图实机截图核验（首页首屏暗色、首页全页暗/浅色、活动页、新闻页、成员页、战队页、活动详情页）：全部 `inlineStyles: 0`、`overflow: false`、`RealErrors: 0`，`1440×900` 视口实测 `mastheadH: 65`、`heroBottom: 900 === innerHeight` 零像素误差。
