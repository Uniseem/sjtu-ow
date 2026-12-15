# 363 自查复核（Review）

按 `AGENTS.md`、`docs/development.md` 与 `handoff/REVIEW-GUIDE.md` 逐项复核：

1. **规格与范围**：先更新 `docs/design-next.md` 再落代码；未引入任何新增第三方依赖，未改动数据库或 API 契约。
2. **CSP、无障碍与性能**：
   - 全程零内联 `style` 属性，严格兼容正式站 `Content-Security-Policy`。
   - 复制按钮具备精确 `aria-label`（如 `复制游戏 ID 星河#56731`）；回到顶部按钮在未显露时设 `tabindex="-1"` 与 `aria-hidden="true"` 防止顶栏键盘焦点误入，滚动监听使用 `{ passive: true }` + `rAF` 布尔翻转且仅用 GPU `opacity + translate3d` 过渡，遵循 `prefers-reduced-motion: reduce`。
3. **测试、变异与双视口视觉核验**：Web 整组测试与构建全绿，三组双向变异 `1 -> 0` 验证有效，无头 Chrome `1440×900` 与 `390×844` 截图人工核验版面无挤压（含满三位置段位的手机端游戏 ID 行折行校验）。

结论：**通过，紧接第 364 轮构建镜像平滑部署至 RackNerd 正式站**。
