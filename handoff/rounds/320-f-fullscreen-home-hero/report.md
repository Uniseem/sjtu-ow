# 320-f-fullscreen-home-hero · Report

- **日期**：2026-12-13
- **轮次类型**：首页首屏高度与构图比例优化（精确占满一屏 `100svh`）

## 改动摘要

1. **设计文档（`docs/design-next.md`）**：更新首页 Hero 高度为扣除 `4rem + 1px` 吸顶顶栏后的精确满屏高度 `max(34rem, calc(100svh - 4rem - 1px))`。
2. **首页 Hero 满屏构图（`web/packages/styles/input.css`）**：
   - `.c-hero`：`min-height: max(34rem, calc(100svh - 4rem - 1px))`，使「顶栏 + Hero」在不同屏幕高度下均像素级刚好占满第一屏视口。
   - `.c-hero__body`：`display: flex; flex: 1; align-items: center;`，使左侧大标题、副标题与双按钮在底部统计卡上方可用空间内自然垂直居中。
   - `.c-hero__emblem`：桌面端放大至 `min(45rem, 45vw, calc(100svh - 9.5rem))` 并定位于 `top: 47%; transform: translateY(-50%)`；桌面主标题字号提升至 `clamp(3.125rem, 4.6vw, 4.25rem)`，底部 `.c-hero__foot` 底边距按 `clamp(1.75rem, 3.5svh, 2.75rem)` 呼吸自适应。

## 真实测试与验收结果

- `cd web && pnpm test`：**全部通过（exit 0）**。
- `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：**`BROWSER-CHECK-OK`（exit 0）**。
- 本地实机预览（`http://127.0.0.1:3000/`）非长图首屏视口截图与 DOM 像素级校验：
  - `1440×900`（暗色 / 浅色）：`mastheadHeight = 65px`、`heroHeight = 835px`、**`heroBottom = 900px`（与 `innerHeight = 900px` 零误差贴合）**，`statsBottom = 868px`，`inlineStyles: 0`、`overflow: false`。
  - `1920×1080`（暗色）：`mastheadHeight = 65px`、`heroHeight = 1015px`、**`heroBottom = 1080px`（与 `innerHeight = 1080px` 零误差贴合）**，`statsBottom = 1041px`，`inlineStyles: 0`、`overflow: false`。
- 未改动后端 Go 代码与旧站 Django 代码，未部署生产。
