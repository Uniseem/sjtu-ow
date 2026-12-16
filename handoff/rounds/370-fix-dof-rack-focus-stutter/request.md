# 370 修复页头景深对焦轮播「中间卡两次」分段缓动与图层切换卡顿

## 背景

用户在线上查看恢复后的页头景深对焦轮播时敏锐反馈：
> 「那个景深，感觉有卡顿，中间会卡两次」

经精确对标 CSS Animations 规范与 GPU 合成管线，定位到造成「中间卡两次」的四重叠加原因：
1. **多关键帧逐段 `cubic-bezier(0.33, 0, 0.2, 1)` 两次制动刹停（核心根因）**：
   - 按 W3C CSS Animations Level 1 规范，`animation:` 上的 `cubic-bezier(0.33, 0, 0.2, 1)` 并非对 `0%→100%` 整体生效，而是**分别作用于相邻两个关键帧之间**。
   - 366 轮的 `@keyframes c-stage-rack-in` 设有 `0%`、`18%`、`34%`、`35%`、`100%` 中间停靠点，导致缩放/平移与拉焦在 `0%→18%` 末尾（约 `0.9s`）**第 1 次减速刹停至接近零速度**，随后从 `18%` 重新加速又在 `34%` 末尾（约 `1.8s`）**第 2 次减速刹停**，再从 `34%→100%` 第 3 次加速，肉眼恰好呈现「中间卡两次」的顿挫感！`c-stage-initial-focus` 在 `22%` 处同样存在一次中段刹停重加速。
2. **中段 `filter: blur(0px) → filter: none` 销毁离屏滤镜表面**：在 `23%` / `35%` 平移中途把 `filter` 从 `blur(0px)` 突变为 `none`，迫使浏览器合成器销毁离屏滤镜纹理并重传 `2400×702` 位图，恰好叠在第 2 次刹停点引发帧抖动。
3. **离场层并发双高斯模糊与 `1.2s` 中途改类名**：入场层正在执行 `blur(16px → 0)` 时，底层离场层同时运行 `blur(0 → 9px)` 使每帧 GPU 高斯卷积带宽翻倍，且 `1200ms` 的 `leaveTimer` 在入场拉焦尚未结束时移除离场类名触发重排。
4. **备用 DOM `<img>` 未提前驻留绑定新纹理**：此前在切换同一同步帧同时改 `src` 与加 `is-racking`，目标 DOM `<img>` 首帧仍需绑定上传新位图。

## 本轮范围

### 做什么
1. **拆分为三条仅含 `from → to` 的单段连续单调曲线（零中间关键帧）**：
   - `.is-racking` 并发运行三条无中间帧动画：`c-stage-fade-in`（`0.85s` `opacity: 0 → 1`）、`c-stage-focus-in`（`1.65s` `filter: blur(15px) → blur(0px)`）、`c-stage-pan-in`（`5.4s` `scale3d(1.14) translate3d(0.7%) → scale3d(1) translate3d(-1.35%)`），一气呵成单调减速，速度导数全程平滑无任何中段谷值；全程维持 `blur(0px)` 合成层不中途切 `filter: none`。
   - `.is-initial` 同样拆为 `c-stage-focus-initial`（`1.45s`）与 `c-stage-pan-initial`（`5.4s`）双两端点连续曲线。
   - `.is-leaving` 移除第二道 `blur()` 着色器（保持 `blur(0px)` 底垫至 `55%` 后平滑淡出），GPU 模糊填充率减半。
2. **空闲期提前绑定 DOM `<img>` 并就地 `el.decode()` + `rAF` 启动**：
   - `CStageCarousel.vue` 在上一轮离场彻底结束（`2100ms`）复位备用槽后，立即把下一张横幅 URL 预赋给隐藏备用 `<img>`，并在下次切换前直接对该 DOM `<img>` 执行 `await el.decode()`，随后在 `requestAnimationFrame` VSync 边界触发拉焦。
3. **测试与逐帧导数实测**：更新 `styles` 单测断言无多段停顿关键帧、双向变异验证，并用无头 Chrome 以 `60ms` 步进连续采样拉焦全过程 `scale` 与 `blur` 速度曲线，验证零中段停顿回弹后打包 371 轮上线 RackNerd。
