# 312 复核结果

## 结论

自查通过（尚待远端 CI 与上线独立结果补齐）。

## 验证记录

- 对照 `docs/design-next.md`、`docs/design-details.md` 与严格 CSP 约束（`style-src 'self'`）逐项复核：模板与 JS 无任何内联 `style` / `:style` / `<style>`，取色仅通过同源外部样式表 `sheet.insertRule` 写 `--tone-bg`。
- 对照 `guards.test.ts`、`styles.test.mjs`、`budget.mjs`、`ui.test.ts` 验证全部守卫和旧模板对拍未受破坏，首页壳 gzip 为 `97,707` 字节（脚本 `72,617` 字节），远低于预算上限。
- 用无头 Chrome 分别检验真实 Go 种子库（无分组态）与含分组+彩色头像桩数据（有分组+头像取色态）的桌面端（浅/深色）与 375px 移动端。

## 自查发现并当场修复的问题

1. **重复 `@property --tone-bg` 声明**：初次编辑 `input.css` 时命中两处 `:root {`，已清理重复声明。
2. **`.c-stage--member` 背景与渐变被旧规则覆盖**：`.c-stage:not(.c-stage--plain)` 优先级 `(0,2,0)` 高于单类 `(0,1,0)`，已提升为 `.c-stage.c-stage--member:not(.c-stage--plain)` 及其 `::after`，并截图验证成员详情页横幅渐变平滑生效。
3. **375px 手机端分组海报卡横向溢出**：`.c-mcard--poster` 的 `aspect-ratio: 4 / 5` 与 `min-height: 15.5rem` 导致网格默认 `min-width: auto` 撑破双列窄屏宽度，已为 `.c-mgrid`、`.c-mcard`、`.c-mcard__body` 补齐 `min-width: 0` 并将移动端海报卡 `min-height` 调至 `13rem`，复跑确认 `overflow: false` 并目视确认双列对齐。
4. **`<SLink>` 严格属性类型**：`MemberCard.vue` 与 `MemberWideCard.vue` 中 `<SLink>` 去掉了未声明在 props 中的 `:title`，`vue-tsc --noEmit` 通过。

## 判断里最没把握的

- 正式站数据库当前运行于 `310-7ca773f`（schema 37），本次合并了 `311` 新增的 `00038_show_contacts.sql` 迁移（为 `users` 表增加 `show_contacts` 列）；上线时需严格先备份并观察 `reconcile` 与迁移结果。

## 文档更新

- `docs/design-next.md`、`docs/design-details.md`、`handoff/STATUS.md`、`handoff/rounds/312-f-member-showcase-redesign/{request,report,review}.md`。
