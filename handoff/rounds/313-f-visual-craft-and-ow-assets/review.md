# 313 复核结果

## 结论

自查通过（远端提交 SHA 的 GitHub Actions CI 状态在推送后核对）。

## 验证记录

- **对照设计文档与不变量逐条核验**：
  - 核对 `docs/design-next.md`、`docs/design-details.md`、`THIRD_PARTY_NOTICES.md`：未新增任何站点业务功能或试训入口；冻结的旧站 `static/img/` 目录零改动；新栈内置静态素材全部归入 `web/apps/site/public/assets/ow/`，通过同源 `/assets/*` 分发（同时兼容独立 Node SSR `server.ts` 与生产 Caddy `handle /assets/*`）。
  - 核对严格 CSP 与源码守卫（`guards.test.ts` 10/10）：所有 `.vue` 模板零 `:style` / `style=""`、零 Tailwind 调色板类名、零未知 `c-*` 类名；`card-tone.ts` 仅通过同源样式表 `sheet.insertRule` 写入 `--tone-bg` 与 `--tone-mid`。
  - 核对首屏预算（`budget.mjs`）：首页壳 gzip 合计 `98,586` 字节（JS `72,837` 字节 ≤ `122,880` 上限，总计 ≤ `307,200` 上限），99 个内置图片/SVG 资源均为按需静态引用，未膨胀 JS/CSS 包。
- **三项变异测试（拆掉新规则验证单测变红）**：
  1. 将 `card-tone.ts` 中 `skinFactor = isPaleSkin ? 0.08 : 1` 改为 `1` → `member-showcase.test.ts` 退出码 `1`（变红拦截）；
  2. 将 `card-tone.ts` 中 `MAX_LUMINANCE = 0.095` 放宽至 `0.35` → `member-showcase.test.ts` 退出码 `1`（变红拦截）；
  3. 将 `pictures.ts` 中 `"winston"` 篡改为 `"nonexistent-hero"` → `ui.test.ts` 退出码 `1`（变红拦截）；
  4. 还原后重跑 `sh scripts/check.sh`、`browser-check.mjs`（评论 23/23）与 9 视图无头 Chrome `STRICT_CSP=1` 截图审计，全部退出码 `0`。

## 发现的问题（自查发现并已当场修复）

1. **高亮度暖肤色在 HSL 下饱和度虚高导致大面积面部皮肤压过英雄护甲主色**：
   - 初版 `isPaleSkin` 以 HSL `s < 0.54` 判定，而高明度暖色皮肤（如 `rgb(232, 158, 122)`，`l ≈ 0.70`）在 HSL 公式 `d / (2 - max - min)` 下 `s` 高达 `0.71`，导致变异测试首次未变红且部分大面积露脸英雄（如西格玛）偏向暖棕。
   - 已改为基于 RGB 真实色度 `chroma = (max - min) / 255 < 0.56` 判定暖肤色并降权至 `0.08×`，既不影响高色度橙红护目镜/火焰（如猎空 `chroma > 0.85`），又准确提取护甲/能量主色，变异测试随之稳定变红拦截。
2. **战队页左栏类别徽标与个人主页头衔胶囊视觉细节**：
   - 初次截图发现 `Teams.vue` 中 `<SectionHead>` 占满整行导致类别标签换至下一行留有额外下边距，以及 `/members/<id>/` 横幅上 `.c-tag` 沿用了冷灰蓝 `--color-night-2` 底色。
   - 已将战队类别标签并入荣誉标签行对齐，并为 `.c-stage--member .c-tag` 补齐半透明磨砂白字样式，重新构建并目视复核截图确认协调一致。

## 判断里最没把握的

- 内置的 55 张英雄头像与 24 张官方海报在生产环境部署时将由 `web` 容器启动命令 `cp -a /app/web/apps/site/dist/client/. /var/assets/` 同步进 `sjtuow_assets` 卷并由 Caddy `/assets/*` 提供服务；虽然路径与现有 Vite 构建产物同目录，后续正式发版时仍应抽查公网 `/assets/ow/avatars/tracer.webp` 返回 `200` 与 `image/webp`。

## 文档更新

- 已更新 `docs/design-next.md`、`docs/design-details.md`、`THIRD_PARTY_NOTICES.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-310.md` 及本轮 `handoff/rounds/313-f-visual-craft-and-ow-assets/{request,report,review}.md`。
