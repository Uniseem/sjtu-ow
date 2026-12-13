# 315 实现报告

## 结论

完成。按用户拍板的 A/B/C 全部减法清单完成全站功能大瘦身（净删 9,500+ 行前后端代码），个人中心合并为「个人资料」+「我的报名与账号」两页，SQLite 现有迁移与生产表结构零改动兼容；Go 全套门禁、`apigen`、全 Web `vue-tsc`/Vitest/生产构建预算、前后台无头 Chrome `browser-check.mjs`、3 项变异测试及 `STRICT_CSP=1` 生产态截图审计全部通过，未部署。

## 逐条结果

1. **设计文档先更新**：已更新 `docs/design-next.md` 变更记录，明确 315 轮移除项、个人中心合并形态与数据库只读兼容原则。
2. **Go 后端清理与 `apigen` 重生成**：
   - 整包删除 `server/internal/fonts/`、`server/internal/notify/`；清理 `server/cmd/sjtuow/main.go` 中的字体/发信/审核/审计路由与 worker 清理任务。
   - 清理 `server/internal/backoffice/backoffice.go`（导航收束为内容、活动、成员、设置 4 大类，移除 `/api/admin/manual`、`/api/admin/mail-samples*`、`/api/admin/activity*`、`/api/admin/moderation*` 及待发信待办）。
   - 清理 `server/internal/content/content.go`（移除 `/api/search`、`/api/page/styleguide`、`/api/admin/articles/{id}/revisions*` 及全部评论路由）、`server/internal/tournaments/tournaments.go`（移除 ICS 日历订阅、`/api/me/calendar*`、`publish-preview`/`publish-confirm` 通知流与 `AnnounceKind`）、`server/internal/accounts/accounts.go`（移除独立头像审核队列 `/api/admin/avatars*`）、`server/internal/platform/media/media.go`（移除集合增改删接口）。
   - 重新运行 `go run ./cmd/sjtuow apigen` 同步更新 `web/packages/api/src/gen/` 与 `docs/api-reference.md`。
3. **共享包与前台精简 + 个人中心合并（B5）**：
   - 删除 `web/packages/ui/src/CComment*.vue`、`web/packages/shared/src/{font-css,letter-schema,letters}.ts`，移除 `MeLayout.vue` 待发信提醒。
   - 删除前台废弃页面与组件：`Search.vue`、`Submit.vue`、`Letters*.vue`、`LetterPreview.vue`、`EmailSample*.vue`、`Unsubscribe.vue`、`Styleguide.vue`、`ComponentSpecimen.vue`、`InteractionSpecimen.vue`、`GameAccounts.vue`、`Contacts.vue`、`Security.vue`、`PersonalCalendar.vue`、`LettersLayout.vue`、`ComponentSamples.vue`、`specimen.ts`。
   - 清理 `SiteHeader.vue`（移除顶栏搜索框、移动搜索图标、抽屉搜索框与投稿入口）、`SiteFooter.vue`、`News.vue`、`ArticleDetail.vue`（移除评论区）、`CContextMenu.vue` / `contextmenu-entries.ts`、`router.ts`（显式拦截 `/_styleguide/*` 为 404）与 `routes.ts`（移除历史废弃 301）。
   - 将个人中心合并为 2 页：`Profile.vue`（`/me/`「个人资料」，一屏集成头像、基本资料、游戏 ID 与段位内联增删改、联系方式内联增删改）与 `MyRegistrations.vue`（`/me/registrations/`「我的报名与账号」，集成已报名活动与密码/邮箱/退出/导出/注销安全操作），原 `/me/game-accounts/`、`/me/contacts/`、`/me/security/` 301 至合并锚点。
4. **管理后台精简**：
   - 删除 `pages/letters/`、`pages/mailpreview/`、`ActivityNotice.vue`、`ArticleRevision*.vue`、`CollectionsPage.vue`、`Activity.vue`、`Avatars.vue`、`Comments.vue`、`Font*.vue`、`Log.vue`、`Manual.vue`、`Moderation*.vue`、`Typography.vue` 及对应辅助与组件。
   - 更新 `router.ts`、`content/routes.ts`、`activities/routes.ts`、`management/routes.ts`，并清理 `ArticleEditor.vue`、`ArticlesPage.vue`、`ImagesPage.vue`、`ActivityConfirm.vue` 中指向废弃页面的链接与发布通知预览。

## 验收输出

- **Go 门禁 + `apigen`**：
  - `cd server && go test ./... && go vet ./... && staticcheck ./... && go run ./cmd/sjtuow apigen` → 退出 `0`（全部包 PASS，无 `staticcheck` 告警，`docs/api-reference.md` 与 `web/packages/api/src/gen/` 同步生成）。
- **全 Web 类型检查、单测、生产构建与预算**：
  - `cd web && pnpm test` → 退出 `0`（`vue-tsc --noEmit` 零报错；`@sjtu-ow/site` 15 文件 `201/201` 通过；根 Vitest `19/19` 通过；`@sjtu-ow/admin` 全绿；SSR 与客户端生产构建及 `budget.mjs` 通过）。
- **前台真浏览器验收**：
  - `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` → 退出 `0`（`BROWSER-CHECK-OK`）。
- **后台真浏览器验收**：
  - `node web/apps/admin/browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` → 退出 `0`（`33/33` `ADMIN-BROWSER-CHECK-OK STUB-API`）。
- **3 点变异测试**（`scratch/mutate-315.mjs`）：
  - `M1: SiteHeader 恢复已移除的 /search/ 搜索框` → `CAUGHT (exit=1)`
  - `M2: Profile 移除合并后的游戏 ID 列表渲染` → 首次发现 `personal.test.ts` 断言整页 HTML 命中 `ow-state` JSON，收紧为 `<main>` DOM 断言后 → `CAUGHT (exit=1)`
  - `M3: router 移除 /_styleguide/* 显式 404 拦截` → `CAUGHT (exit=1)`
- **`STRICT_CSP=1` 生产态截图审计**（`scratch/visual-audit-315.mjs`，`NODE_ENV=production`）：
  - `315-home-dark`（1280px 暗色）、`315-me-profile-light`（1280px 浅色）、`315-me-registrations-dark`（1280px 暗色）、`315-me-profile-mobile`（375px 暗色）均满足 `inlineStyles: 0`、`overflow: false`、`hasSearch: false`、`Errors: 0`，且实图目视核对布局、间距与响应式均无误。

## 设计偏差

无。

## 未完成 / 顺带发现 / 需要确认

- **未部署**：313、314、315 均已完成本地验证，待用户授权后择机部署至 `BeroHost-DE`。
- **顺带发现**：无新增阻断项；旧数据库表结构保持兼容不删表，正式站升级时无需停库或重建迁移。

## 改动文件

共变更 134 个文件（`+416 / -9,918` 行，详见 git commit diff）。
