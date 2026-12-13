# Round 324 Review — 自查与独立复核清单

- [x] **设计文档先行**：已先行更新 `docs/design-next.md`，未改动冻结的旧站 Django 代码与模板，未改动 SQLite 迁移。
- [x] **320 视觉底座完整保留**：圆角矩形按钮（`12px`/`8px`）、居中胶囊导航与底部 `2px` 渐隐细线、页脚顶部 `4px` 三段色条、首页 `100svh` 满屏 Hero 与毛玻璃统计卡、卡片静态细边框与柔和阴影、封面悬浮毛玻璃徽章及 `#001`/`#01` 编号全部保留。
- [x] **悬停仅图片缩放**：实测 `.c-feature`、`.c-media`、`.c-mcard`、`.c-squad-banner` 悬停时 `deltaTop = 0`、`transform = none`，无阴影扩张与标题变色/下划线；`.c-feature__img`、`.c-media__pic img`、`.c-teams__logo img`、`.c-mcard__img` 平滑缩放 `transform: scale(1.045)`（兼容 `.c-drift` 与 `prefers-reduced-motion: reduce`）。
- [x] **零小字与零可见间隔号 `·`**：20 张 `event-01..20.svg` 细小图注全部清除（`grep "·"` 为空）；全站核心路由实机渲染 `document.body.innerText` 中 `·` 计数全部为 `0`。
- [x] **严格 CSP 与契约守卫**：`inlineStyles: 0`、`guards.test.ts` 10/10、`ui.test.ts` 73/73、`browser-check.mjs` `BROWSER-CHECK-OK`、`impeccable detect --json --changed` `[]`。
- [x] **安全边界**：未触碰正式站服务器 `BeroHost-DE`，无敏感文件或临时构建产物混入 Git。
