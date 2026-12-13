# 320-f-fullscreen-home-hero · Request

- **日期**：2026-12-13
- **轮次类型**：首页首屏高度与构图比例优化（精确占满一屏 `100svh`）
- **用户指示**：「首页的话我希望是刚好占满一个屏幕的，现在太矮了」

## 改动方案

1. **设计文档（`docs/design-next.md`）**：将首页 Hero 高度规格从 `clamp(29rem, 64svh, 38rem)` 更新为扣除 `4rem`（含 `1px` 底边为 `4.0625rem`）吸顶顶栏后的精确满屏高度 `max(34rem, calc(100svh - 4.0625rem))`。
2. **Hero 满屏弹性构图（`web/packages/styles/input.css`）**：
   - `.c-hero`：`min-height: max(34rem, calc(100svh - 4.0625rem))`，使「顶栏 + Hero（含底部 3 列毛玻璃统计卡）」在桌面不同分辨率（`1440×900`、`1920×1080`、`2560×1440`）下均刚好占满第一屏视口，不露半截下一区块、也不裁切底部统计卡。
   - `.c-hero__body`：设为 `flex: 1; display: flex; align-items: center;`，让左侧主标题、副标题与双按钮在统计卡上方的可用视口空间内自然垂直居中，不悬顶、不空旷。
   - `.c-hero__emblem`：桌面端随满屏视口自适应放大至 `min(45rem, 45vw, calc(100svh - 9.5rem))`，中心定位于 `top: 47%; transform: translateY(-50%)`，完整舒展于右侧天际线；主标题桌面字号适度提升至 `clamp(3.125rem, 4.6vw, 4.25rem)` 以匹配全屏舞台气势。

## 验收标准

1. `cd web && pnpm test` 与 `site/browser-check.mjs` 全绿。
2. 重启本地预览 `http://127.0.0.1:3000/`，在 `1440×900` 与 `1920×1080` 视口下截取**非长图的首屏视口截图**（`fullPage: false`）并验证 DOM `masthead.height + hero.height === window.innerHeight`。
3. 双推 `origin` + `gitlab` 并确认精确提交 SHA 的 GitHub Actions CI 全绿。
