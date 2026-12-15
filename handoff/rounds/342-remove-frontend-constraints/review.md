# 342 复核结果

## 结论

自查通过；未做独立复核（用户未要求，本轮为文档与工具清理）。

## 验证记录

1. `cd web && pnpm test` 退出 0（`vue-tsc --noEmit`、site 194 测试 + 构建、根 13 测试、admin 5 测试 + 构建）；移除 `playwright` 后重跑仍退出 0。
2. 逐文件核对 `web/` 的 diff：只有注释行与两处接线（`vitest.config.js`、`apps/site/package.json`）变化，没有代码行被改动。
3. 全仓检索（排除历史轮次、归档与冻结旧站代码）：`frontend-migration`、`design-details`、`final-batch`、`07-frontend`、`e2e/parity`、`browser-check`、`budget.mjs`、`styles.test.mjs`、`guards.test` 均为 0 命中。
4. 全局 skill 卸载后确认 `~/.agents/skills/impeccable` 与 `~/.claude/skills/impeccable` 均不存在。

## 发现的问题

- **必须修**：无。
- **建议修**：无。

## 判断里最没把握的

- `docs/design.md` 里「版式/视觉」与业务规则写在同一段的地方（例如首页各区块取哪些赛事、内战最多 5 条、「我的安排」），按展示层整段删除，可能连带丢掉少量业务描述；旧站已冻结、新栈不再照该文档实现，判断为可接受。
- 冻结旧站代码里对 `design-details` / 设计 13.x 的注释与迁移 `help_text` 引用未清（62 文件 / 118 处），是本轮唯一保留的前端约束痕迹；清它需要单独授权并承担迁移文件改动的风险。
- `playwright` 依赖已随工具删除一并移除并更新锁文件；如后续仍要浏览器验收，需要重新加回并核对许可证。
