# 342 清除前端约束与前端设计 skill 报告

## 结论

完成，自查通过，未部署。按用户要求清除了仓库内全部前端约束描述、强制这些约束的守卫测试与前端验收工具，并卸载了全局 `impeccable` 前端设计 skill；前端业务代码、构建与类型检查保持可用，`cd web && pnpm test` 退出 0。

## 删除的文件

文档：`docs/frontend-migration.md`、`docs/rewrite-research/07-frontend.md`、`docs/design-details.md`、`docs/final-batch.md`。

守卫与验收工具：`web/apps/site/src/guards.test.ts`、`web/apps/admin/src/guards.test.ts`、`web/styles.test.mjs`、`web/apps/site/browser-check.mjs`、`web/apps/admin/browser-check.mjs`、`web/apps/site/budget.mjs`、`web/apps/site/real-accounts-journey.mjs`、`web/apps/site/real-comments-journey.mjs`、`e2e/parity/`（10 个文件）、`e2e/journeys/`（5 个文件）、`scripts/screens.mjs`、`scripts/journey.mjs`。

Skill：仓库内 `.impeccable/`（未跟踪，已删）；全局 `~/.agents/skills/impeccable` 与 `~/.claude/skills/impeccable` 软链（已删，确认两处均不存在）。

## 剥除的章节与条目

- `docs/design.md`：整章删除第 13 章「前端设计」（13.1–13.17）与目录项；正文（附录 D 之前）清掉全部 13.x 悬空引用，并删除纯展示层条目（选型表的前台交互/样式/图标行、首页版式表、文章页版式段、编辑器工具栏段、成员页与个人主页版式条目、邮件 HTML 版样式条目、后台外观令牌段、首页 300 KB 预算、内容安全策略行、19.2 视觉风格与深浅色两行）。附录 D 变更记录作为历史保留。
- `docs/design-next.md`：决定表 D1/D2/D4/D10–D14、架构不变量 CSP 与「地址、视觉、文案不变」两条、章节对照的 13.x / 14 / 15.1 行、新栈独有规则的 SSR 纪律/脚本横幅/后台编辑器三行、用户可见变化的脚本横幅/编辑器更换/界面删减/组件动效四条、割接清单两条前端项、文末 316–334 全部前台视觉设计小节（Demo v2、OW 舞台视觉、游戏名片、详情页与账号页、接缝与错误页、区块过渡、字体、图上文字、成员页与跳转），以及 311 小节里的视觉与取色子条目。
- `docs/rewrite-research/12-architecture.md`：整节删除第 6 节「前端（Vue）」；第 1 节核对表 5 行前端项、第 2 节 CSP 与「URL、视觉、文案不变」两条、第 4 节前端选型 10 行、第 9 节前端测试 6 行、第 11 节 M2 前端底座与检查点 A、第 12 节 D1/D2/D4、第 13 节 SSR 激活风险、第 14 节 3 行前端差异，并清掉正文对 6.x 的悬空引用。
- `docs/admin.md`：删除「3. 布局」与「5. 组件（`b-*`）」两节、架构表的模板与脚本两行、测试里的 `journey.py pages` 一条，清掉 13.x 引用。
- `docs/legacy-guide.md`：删除「视觉风格与首页」「字体与排版」两节，清掉 design-details 与 13.x 引用。
- `docs/development.md`：删除「前台浏览器」「新旧对拍与 Caddy」「旧站截图与旅程」「收尾批次检查去重（295）」「本批剩余验收范围（299）」，保留测试机与 Caddy 检查说明及后台运行纪律。
- `docs/pitfalls.md`：删除 8 条旧站前端约束条目与 2 条新栈前端条目；`handoff/REVIEW-GUIDE.md`：删除「074–079 前台重做」「086 起 v4.0」两节。
- `docs/rewrite-research/{00-plan,01-design-map,13-ideas-and-followups,README}.md`、`docs/cutover.md`、`docs/README.md`、`AGENTS.md`、`handoff/OWNERSHIP.md`、`handoff/STATUS.md`：删除指向前端约束文档/工具的行与悬空引用；STATUS 的「前台迁移」大段（底座进度、F2、前台页面进度、交给后端/交给前端表）整段移除，改为最近轮次摘要。
- `web/` 26 个源文件：只改注释，去掉 `frontend-migration`、`design-details`、`12-architecture`、`design.md 13.x` 引用（逐行核对 diff，非注释代码行未变）。
- `deploy/Caddyfile.new`、`e2e/caddy/smoke.sh`：去掉注释里的 `frontend-migration B1/B2/B6` 引用。

## 依赖与接线

- `web/vitest.config.js` 的 include 去掉 `styles.test.mjs`；`web/apps/site/package.json` 的 test 脚本去掉 `node budget.mjs`。
- 移除不再使用的 `playwright` 开发依赖（`pnpm remove -D playwright --lockfile-only`，pnpm 11.20.0），`pnpm install --frozen-lockfile` 退出 0；`THIRD_PARTY_NOTICES.md` 删除对应 Playwright 条目。

## 验证

- `cd web && pnpm test`（`vue-tsc --noEmit` → site vitest + 生产构建 → 根 vitest → admin vitest + 构建）退出 0：site 15 文件 / 194 测试通过，根 1 文件 / 13 测试通过，admin 3 文件 / 5 测试通过，三处构建成功。本机 Node v22.24.0（仓库要求 node24）、pnpm 11.20.0（经 packageManager 调用）。
- 移除 playwright 后重跑同一整组，退出 0，数字一致。
- 仓库内（排除 `handoff/rounds/`、`handoff/archive/`、冻结旧站代码）对已删文档与工具的引用检索为 0。
- 未跑 Go 段（本轮无 `server/` 改动）；未跑测试机整组；未部署、未访问服务器。

## 残留与例外

- 冻结旧站 Django 代码里仍有对 `design-details` / 设计 13.x 的注释与迁移 `help_text` 引用（62 个文件、118 处）。按 AGENTS「旧站冻结、只读」不改；其中迁移文件的 `help_text` 改动会波及迁移状态，风险更高。需要连注释一起清时再单独授权。
- `handoff/rounds/`、`handoff/archive/` 与 `docs/design.md` 附录 D 作为历史记录保留，仍会提到已删文档与 `impeccable`。
- `web/` 的行为测试（`behaviour.test.ts`、`ui.test.ts`、`page-frame.test.ts` 等）保留，它们测组件与页面行为，不是约束守卫。

## 未验证

- 测试机整组（`scripts/remote-check.sh`）未跑；GitHub Actions CI 结果见推送后记录。
- 旧站 pytest 未跑（不在当前整组内，且本轮未改旧站代码）。
