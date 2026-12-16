# 370 自查记录（review）

## 范围与质量核查
- [x] **根因彻底消除**：移除多关键帧逐段 `cubic-bezier` 导致的 `18%`、`34%` 两次速度归零再加速，拆分为 `opacity`、`filter`、`transform` 三条纯 `from -> to` 单段连续单调曲线。
- [x] **GPU 合成管线零抖动**：保持双层预提升与稳态 `blur(0px)`（不中途切 `filter: none` 销毁纹理）、离场层去掉第二道 `blur()` 着色器、离场复位推迟至 `2100ms` 拉焦结束后、备用 DOM `<img>` 空闲期提前绑定并就地 `el.decode()` + `requestAnimationFrame` 启动。
- [x] **定量验证**：无头 Chrome `80ms` 步进速度导数检验、双向变异测试（`1 -> 0`）与 `pnpm test` 全套构建全绿。

## 结论
自查通过，立即提交双推并打包第 371 轮镜像上线 RackNerd 正式站。
