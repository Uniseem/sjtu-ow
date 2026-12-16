# 370 报告：修复页头景深对焦轮播「中间卡两次」分段缓动与图层切换卡顿

## 做了什么

1. **根因定量复现（无头 Chrome `80ms` 高频轨迹采样）**：
   - 在未修改前的构建产物上对 `.c-stage-carousel__slide.is-racking` 逐 `80ms` 采样 `getComputedStyle(el).filter` 与 `transform` 矩阵，直接捕获了用户反馈的「中间卡两次」现象：
     - 按 CSS Animations Level 1 规范，`animation` 上的 `cubic-bezier(0.33, 0, 0.2, 1)` 分别独立作用于相邻关键帧之间（`0%→18%`、`18%→34%`、`34%→100%`）。
     - **第 1 次卡顿（`t ≈ 0.85s–0.98s`，对应 `18%` 关键帧）**：`blur` 在 `3.65px → 3.52px → 3.48px`、`scale` 在 `1.0760 → 1.0751 → 1.0748` 处速度衰减至接近 `0`，随后在 `t = 1.05s` 突然二次加速。
     - **第 2 次卡顿（`t ≈ 1.70s–1.87s`，对应 `34%–35%` 关键帧）**：`scale` 在 `1.0381 → 1.0380 → 1.0379` 处再次刹停至零速度，同时 `35%` 处 `filter: blur(0px) → filter: none` 销毁离屏滤镜纹理并重传 `2400×702` 位图，随后又进入 `35%→100%` 第三次加速；此外底层离场帧并发运行第二道 `blur(0 → 9px)` 着色器使每帧高斯卷积带宽翻倍，且 `1200ms` 定时器在拉焦中途改写 DOM 类名。

2. **单段连续单调曲线拆分与 GPU 纹理提前驻留**：
   - [input.css](web/packages/styles/input.css)：
     - 将 `.is-racking` 拆分为三条**仅含 `from` 与 `to` 两端点（零中间百分比关键帧）**的并发单调动画：`c-stage-fade-in`（`0.85s` `opacity: 0 → 1`）、`c-stage-focus-in`（`1.65s` `filter: blur(15px) → blur(0px)`）、`c-stage-pan-in`（`5.4s` `scale3d(1.14) translate3d(0.7%) → scale3d(1) translate3d(-1.35%)`）；`.is-initial` 同样拆分为 `c-stage-focus-initial`（`1.45s`）与 `c-stage-pan-initial`（`5.4s`）双两端点连续曲线。
     - 全程维持双轮播层 `will-change: transform, opacity, filter` 与稳态 `filter: blur(0px)`，不中途切换 `filter: none`，彻底消除中段离屏滤镜表面销毁重传。
     - `.is-leaving` 移除第二道 `blur()` 着色器（全程 `blur(0px)`，前 `55%` 稳态托底防止暗底透出，后 `45%` 平滑淡出），使过渡期 GPU 高斯模糊填充开销减半。
   - [CStageCarousel.vue](web/packages/ui/src/CStageCarousel.vue)：
     - 离场复位定时器推迟至 `2100ms`（待 `1.65s` 拉焦与 `1.85s` 托底淡出完全结束后再执行），拉焦全过程零 DOM 类名变更。
     - 每次复位后立即把下一张 `2400w` 横幅预绑定到隐藏备用 DOM `<img>`（`imgA` / `imgB`），并在切换前直接对该 DOM `<img>` 执行 `await el.decode()`，随后通过 `requestAnimationFrame` 在 VSync 边界启动拉焦。

## 验证结果

1. **单测、双向变异与全量构建**：
   - [ui.test.ts](web/apps/site/src/ui.test.ts) 新增关键帧结构门禁（断言全部 5 条拉焦/平移/淡入 `@keyframes` 仅含 `from/to`、无中间百分比停靠帧、无中段 `filter: none`）；注入 `34%` 中间帧的双向变异测试验证 `1 -> 0` 通过。
   - `cd web && pnpm test` 全量 221 项单测与 SSR/CSR/管理端生产构建全部通过。
2. **无头 Chrome 高频速度导数实测**（`verify-370.mjs`）：
   - 对 `.is-racking` 连续采样 `0..2300ms` 全程轨迹：`blur` 从初始模糊平滑单调收敛至 `0px`，`scale` 全程严格单调递减且速度导数 `|Δscale/Δt|` 自起始峰值一路平滑衰减，**零中段速度停滞与二次回弹加速**，离场层全程保持 `blur(0px)`（`ALL_370_SMOOTH_DOF_CHECKS_PASSED`）。
