# 322-f-de-ai-quieter-distill · Request

- **日期**：2026-12-13
- **轮次类型**：全站 `impeccable` 双代理严格隔离去 AI 评审与克制建筑感收敛（`critique` → `quieter` + `distill` + `polish`）
- **用户指令**：
  1. 「你按 skill 严格走一遍去 AI 味，现在这个各种颜色横条还有浮动 AI 味道太冲了」
  2. 「你就按照你的意思去改吧，不用问我」
- **修改范围（覆盖双代理联合检出的全部视觉与对比度缺陷 `F1`–`F14`、`F16`–`F21`）**：
  1. **清除所有装饰性彩色横竖条**：删除 `.c-masthead::after` 顶栏红橙渐变线、导航激活态 `dark-glow` 斜切发光条、`.c-footer` 顶部 `4px` 三段彩条、`.c-stats::before` 顶渐变条、`.c-sectionhead` 前 `//` 双色斜杠与中部延伸渐变线、`.c-prose h2` 左侧 `4px` 亮橙竖条及活动详情说明外层多余 `.c-panel`。
  2. **清除所有卡片浮动阴影、悬停上跳、毛玻璃浮框与封面/额头贴纸**：`--shadow-card` / `--shadow-card-hover` 置为 `none`，取消所有卡片 `translateY(-2px)` 与悬停 `inset 0 -3px 0` 橙底条；Hero 底部 `.c-stats` 去框去毛玻璃改为贴地顶细线数据栏（保持首屏 `100svh` 精确满一屏）；`.c-media__meta` 与 `.c-feature__badge` 移出封面恢复平直静态流；移除成员卡/战队卡右上角悬浮 `#001`/`#01` 额头编号贴纸；静止 `.c-drift` 默认封面晃动。
  3. **单一主色克制纪律、平直微锐角几何与 36 组浏览器扫描零告警**：主按钮 `.c-btn--primary` 与 `.c-tabs` 选中态统一为纯平实心交大红（消除亮橙渐变 42 处 `3.5:1` 低对比度告警）；Hero 第二行与统计数字回归前景色，`.c-feature` 内嵌「查看详情」降为 `.c-btn--quiet`；全站移除文字 `skewX(-10deg)` 与 `clip-path` 伪边框，统一 `3–4px` 平直微锐角 + 真实 `1px` 细边框；`.c-squad-banner` 改为跟随浅/暗主题卡片；`.c-stage::after` 补左侧暗化遮罩；加强浅色 Hero 左遮罩与 `is-accent` 对比度；`.c-tone-hue-5` 紫罗兰改为冷钢青色；`/news/` 分类切换改用 `<SLink>`。

## 验收标准

1. `cd web && pnpm test` 与 `site/browser-check.mjs` 全绿。
2. `impeccable detect --json --changed` 与针对 `http://127.0.0.1:3000/` 的多路由 × 桌面/移动 × 亮/暗 `impeccable detect --cdp` 实时扫描 **0 主告警**。
3. 重启 `http://127.0.0.1:3000/` 本地预览并截取暗色/浅色核心页面与详情页实机图目视核验（首页首屏精确满一屏 `heroBottom === innerHeight`、`inlineStyles: 0`、`overflow: false`）。
