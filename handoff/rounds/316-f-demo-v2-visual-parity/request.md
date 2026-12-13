# 316 对齐 Demo v2 完整视觉底座与首页质感

## 背景

用户在本地预览站点后指出当前真实站点外观与经拍板的 Demo v2（`sjtu-ow-redesign-demo.html`）仍有明显差距：色彩层次发闷、卡片缺少边框与立体阴影、顶栏缺少毛玻璃通透感、缺少 `Chakra Petch` 战术数字/英文字体、首页 Hero 下方偏空且主打活动与新闻/战队卡片质感未对齐。经用户拍板「一次性改到位」，本轮将 Demo v2 的完整视觉底座全面落地至真实站点。

## 本轮范围

### 做什么

1. **内置同源 `Chakra Petch`（600/700）战术数字/英文字体**：落地至 `web/apps/site/public/assets/fonts/chakra-petch-{600,700}.woff2`（仅 `U+0000-00FF, U+2000-206F` 子集，总计 ~12 KB），在 `server.ts` 补齐 `.woff2` MIME，于 `THIRD_PARTY_NOTICES.md` 记录 SIL OFL 1.1 声明，并在 `input.css` 中通过 `@font-face` 绑定至 `--font-figure` 与数字/品牌展示类。
2. **对齐 Demo v2 浅/深色色彩 Token 与毛玻璃顶栏**：更新 `web/packages/styles/input.css` 浅色暖纸白（`#f5f4f0` / `#ffffff`）与深色冷蓝黑（`#0c1018` / `#141b27` / `#1c2535`）双套语义变量，顶栏 `.c-masthead` 升级为半透明毛玻璃吸顶（`backdrop-filter: blur(14px)`）。
3. **全局浮卡质感升级**：统一升级 `.c-post`、`.c-media`、`.c-feature`、`.c-panel`、`.c-rows` 为 `14px` 圆角、`1px solid var(--color-line)` 细腻边框、柔和多层阴影与悬停微浮（`-2px`）质感；将 `.c-post` / `.c-media` 升级为完整包边浮卡。
4. **对齐首页 Hero 构图、毛玻璃数据条、主打活动横向大卡与两列战队卡**：调整 `Home.vue` 与 `input.css`，收束 Hero 垂直比例，增加主次双按钮与底部半透明毛玻璃数据条，升级主打活动 `.c-feature` 为左右分栏战术大卡（含实时脉冲点），将首页战队展示升级为两列高质感卡片网格。

### 明确不做什么

- 不改动任何后端业务接口、数据库迁移或冻结的旧站 Django 文件。
- 不破坏严格 CSP（零内联样式、零外部字体/CDN）与首页壳体积预算（gzip ≤ 300 KB）。
- 不部署到正式服务器。

## 验收标准

- `cd web && pnpm test`（`vue-tsc` + `site` + 根 Vitest + `admin` + 生产构建与 `budget.mjs`）退出 0。
- 前台与后台 `browser-check.mjs` 退出 0。
- `NODE_ENV=production STRICT_CSP=1` 无头 Chrome 截取亮/暗首页、活动页、新闻页、成员页实图目视核对，确认质感与 Demo v2 一致，零报错、零内联样式、零横向溢出。
- 本地 `http://127.0.0.1:3000/` 重启更新至最新构建产物，供用户直接刷新查看。
