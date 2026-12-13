# 321-f-ow-official-tactical-ui · Review

## 自查清单

- [x] **设计先行**：已先将 321 轮《守望先锋》官网级硬朗战术部件与「交大红 × 守望橙融合」规范写入 `docs/design-next.md`，再修改样式与图标。
- [x] **范围与不变量**：仅改动 `docs/design-next.md`、`web/packages/styles/input.css`、`web/packages/ui/src/BrandMark.vue` 与轮次交接文档；未触碰冻结 Django 代码、未新增第三方依赖、未破坏 `PostCard.vue` / `CPlay.vue` 等共享组件 DOM 契约（`ui.test.ts` 73 项全绿）。
- [x] **严格 CSP 与无障碍对比度**：全站实测 `[style]` 节点数为 `0`；主行动按钮底色 `--color-cta: #cf4308` 对白字对比度 `4.68:1 ≥ 4.5:1`，暗/浅双模式令牌在 `styles.test.mjs` 成对校验通过。
- [x] **首页满一屏回归**：`1440×900` 视口实测 `mastheadH: 65`、`heroBottom: 900 === innerHeight`，未破坏 320 轮精确一屏高度。
- [x] **真实预览与检测器清零**：`impeccable detect --json --changed` 输出 `[]`；`http://127.0.0.1:3000/` 已热重启至最新生产构建并完成 8 张高分屏实机截图目视复核；未触碰正式服 `BeroHost-DE`。

结论：自查通过，可提交并双端推送检查自动 CI。
