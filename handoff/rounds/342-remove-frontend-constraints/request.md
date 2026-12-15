# 342 清除全部前端约束描述与前端设计 skill

## 背景

用户 2026-12-16 要求：「把所有有关前端约束的描述都去掉，同时看看有没有前端设计的 skill，也都给他卸载干净」，并要求改完按仓库规则提交。此前助手已盘点并向用户确认范围，用户答复「全部清除干净，全局的也都清理掉。改完就按仓库规则提交」。

## 本轮范围

**做什么**：

1. 删除纯前端约束文档：`docs/frontend-migration.md`、`docs/rewrite-research/07-frontend.md`、`docs/design-details.md`、`docs/final-batch.md`。
2. 剥除混合文档里的前端约束章节与条目：`docs/design.md` 第 13 章（13.1–13.17）及目录项与正文悬空引用、`docs/design-next.md`（决定表前端项、架构不变量 CSP/视觉文案项、章节对照前端行、新栈独有规则前端行、用户可见变化界面删减与动效打磨项、文末 316–334 全部前台视觉设计小节）、`docs/rewrite-research/12-architecture.md` 第 6 节及前端选型/测试/里程碑/待拍板行、`docs/admin.md` 布局与 `b-*` 组件、`docs/legacy-guide.md` 视觉风格与字体排版小节、`docs/development.md` 前台浏览器与新旧对拍小节、`docs/pitfalls.md` 与 `handoff/REVIEW-GUIDE.md` 的前端条目、`docs/rewrite-research/{00-plan,01-design-map,13-ideas-and-followups,README}.md`、`docs/cutover.md`、`docs/README.md`、`AGENTS.md`、`handoff/OWNERSHIP.md`、`handoff/STATUS.md`。
3. 删除强制这些约束的守卫测试与前端验收工具：`web/apps/site/src/guards.test.ts`、`web/apps/admin/src/guards.test.ts`、`web/styles.test.mjs`、`web/apps/site/browser-check.mjs`、`web/apps/admin/browser-check.mjs`、`web/apps/site/budget.mjs`、`web/apps/site/real-accounts-journey.mjs`、`web/apps/site/real-comments-journey.mjs`、`e2e/parity/`、`e2e/journeys/`、`scripts/screens.mjs`、`scripts/journey.mjs`；同步改 `web/vitest.config.js`、`web/apps/site/package.json`，并移除随之不再使用的 `playwright` 开发依赖与 `THIRD_PARTY_NOTICES.md` 对应条目。
4. 清掉 `web/` 源码注释里指向前端约束文档的引用（`frontend-migration`、`design-details`、`12-architecture`、`design.md 13.x`），只改注释，不动代码。
5. 卸载前端设计 skill：删除 `~/.agents/skills/impeccable`（v4.13.8）与 `~/.claude/skills/impeccable` 软链，以及仓库内 `.impeccable/`。
6. 按仓库规则写 request / report / review、更新 STATUS，一轮一个中文提交并双推 GitHub + GitLab，推后查 CI。

**明确不做什么**：

- 不动历史轮次记录 `handoff/rounds/`、`handoff/archive/`，不改写 `docs/design.md` 附录 D 变更记录（仓库规则：历史轮次不重写）。
- 不动冻结的旧站 Django 代码（含其中注释与迁移 `help_text` 里对 `design-details` / 设计 13.x 的引用）：AGENTS 规定旧站只读，且引用分布在迁移文件里，改动会波及迁移状态。
- 不删前端业务代码、构建与类型检查；不部署、不访问服务器。

## 授权边界

用户本轮明确授权：全部清除（含全局 skill），改完按仓库规则提交。跨 OWNERSHIP 路径（docs / web / scripts / handoff）为本轮授权例外，记在本 request 与 STATUS，不改长期 OWNERSHIP 表。
