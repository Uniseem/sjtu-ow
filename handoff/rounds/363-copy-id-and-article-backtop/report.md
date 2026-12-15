# 363 报告：成员详情游戏 ID 复制按钮与文章页下滑回到顶部按钮

## 1. 交付概要

1. **成员详情页（`/members/<id>/`）游戏 ID 与公开联系方式右侧一键复制**：
   - 新增跨浏览器剪贴板工具 `web/apps/site/src/clipboard.ts`（优先调用 `navigator.clipboard.writeText`，在权限受限或非 HTTPS 预览环境下自动回退只读隐藏 `textarea` + `document.execCommand("copy")`，适配 Chrome / Edge / Firefox / Safari）。
   - 在 `web/apps/site/src/pages/MemberDetail.vue` 的「游戏 ID」行与「联系方式」行最右侧放置一键复制按钮（`[data-copy-game-id]` / `[data-copy-contact]`）：点击后复制对应 `battletag` 或联系方式值，按钮在 `1.8s` 内切换为绿色对勾 `✓ 已复制`（`.is-copied`）并弹出右上角吐司提示；同时将 `.c-row__main` 设为 `flex-wrap justify-between`，使桌面端「游戏 ID + 三位置段位徽章 + 复制按钮」单行并排，窄屏手机端段位徽章自动折入游戏 ID 下方而绝不挤压 ID 文本。
   - 在 `web/packages/styles/input.css` 收敛 `.c-row--plain:not(:has(.c-stretch)):hover .c-row__title` 悬停颜色，消除纯文本展示行悬停误变红的歧义。
2. **文章阅读页下滑浮现「回到顶部」悬浮按钮**：
   - 在 `web/packages/ui/src/icons.ts` 新增 `arrow-up` 矢量图标。
   - 新增 `web/apps/site/src/back-to-top.ts` 与 `web/apps/site/src/components/BackToTop.vue`，并在 `ArticleDetail.vue`（`/news/<slug>/` 及后台文章预览）与 `StandardPage.vue`（`/about/`、`/terms/`、`/privacy/` 等标准长文页）挂载。
   - 采用 `{ passive: true }` + `requestAnimationFrame` 节流监听滚动，仅在跨越 `window.scrollY > 360` 布尔阈值时更新响应式状态（日常滚动零冗余重渲染）；使用纯 GPU `opacity + translate3d` 显隐过渡，点击平滑滚回页面顶部（`prefers-reduced-motion: reduce` 下瞬时回顶），桌面端展示 `↑ 回到顶部` 战术胶囊、窄屏手机端自动收缩为紧凑方形图标按钮，并通过 `body:has([data-cookie-banner]) .c-backtop` 在底部 Cookie 偏好栏展开时自动上移避让。

## 2. 验证结果

- **Web 整组检查与构建**：`cd web && pnpm test`（含 `vue-tsc --noEmit`、`@sjtu-ow/site` 17 个测试文件 / 218 项单测、SSR/CSR 生产构建、根级测试与 `@sjtu-ow/admin` 测试构建）全部通过（退出码 `0`）。
- **双向变异测试（`1 -> 0`）**：
  - `MemberDetail.vue` 移除 `data-copy-game-id` → `src/member-showcase.test.ts` 失败（退出码 `1`），恢复后通过（`0`）。
  - `back-to-top.ts` 将 `scrollY > threshold` 变异为 `scrollY >= threshold` → `src/behaviour.test.ts` 失败（退出码 `1`），恢复后通过（`0`）。
  - `ArticleDetail.vue` 移除 `<BackToTop />` → `src/content.test.ts` 失败（退出码 `1`），恢复后通过（`0`）。
- **无头 Chrome 双视口（`1440×900` / `390×844`）端到端与截图巡检**：
  - 实测 `/members/1/` 点击 `星河#56731` 右侧复制按钮：剪贴板实读为 `星河#56731`、按钮切换为 `✓ 已复制`、右上角弹出 `已复制游戏 ID：星河#56731` 吐司，桌面与 `390px` 窄屏下无文字挤压与横向溢出。
  - 实测 `/news/sjtu-ow-teamplay-guide/` 与 `/terms/`：置顶时 `[data-back-to-top]` 隐藏（`opacity: 0`、`visibility: hidden`），下滑至 `720px` 后右下角清晰浮现，点击后平滑滚回 `scrollY = 0` 并自动收起；全页零内联 `style` 属性、零控制台错误（`ALL_363_E2E_CHECKS_PASSED`）。
