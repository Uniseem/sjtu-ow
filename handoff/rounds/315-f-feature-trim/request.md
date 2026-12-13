# 315 全站功能减法与个人中心收敛

## 背景

用户审核现有站点全部前后台功能后，正式拍板按 A/B/C 三类清单全面做减法，去除高校守望先锋社团官网长期用不到、维护负担重的企业级 CMS 与社区外围模块，将站点收束为清爽、易维护的核心架构（首页、活动与报名、新闻、静态校队、成员展示、基础账号与极简后台）。

## 本轮范围

### 做什么（已获用户全部拍板授权）

- **A1. 移除后台字体库与在线排版微调**：删除 `server/internal/fonts`、`web/packages/shared/src/font-css.ts`、后台 `/admin/settings/fonts/*` 与 `/admin/settings/typography/` 及相关路由、API、导航与测试。
- **A2. 移除站内发信流（待发信箱/批次确认）与两套邮件样张页**：删除前台 `/letters/*`、`/_styleguide/emails/*`、后台 `/admin/letters/*`、`/admin/settings/email-samples/*`、`/admin/announce/tournament/:id/` 及相关群发/批次确认代码（保留注册验证、改邮箱、找回密码等基础账号系统邮件）。
- **A3. 移除个人活动日历订阅（ICS）与退订链路**：删除前台 `PersonalCalendar.vue`、`/unsubscribe/:token/`、后端 ICS 订阅/令牌刷新与退订接口。
- **A4. 移除自动化内容审核流水线与独立头像审核队列**：删除后台 `/admin/moderation/*`、`/admin/avatars/` 及后端审核队列/自动巡查 API（保留管理员在用户详情页直接操作用户/重置头像的常规能力）。
- **B5. 个人中心合并简化**：将原 5 个独立子页（`/me/`、`/me/game-accounts/*`、`/me/contacts/*`、`/me/registrations/`、`/me/security/`）合并为 2 个标签页：
  - `/me/`（「个人资料」）：一屏集成头像、基本资料（昵称、交大身份、宣言、常用位置、公开开关）、游戏 ID 与段位（内联增删改）、联系方式（内联增删改）。
  - `/me/registrations/`（「我的报名与账号」）：集成我的活动报名列表 + 账号安全入口（修改邮箱、修改密码、退出、注销账号 `/me/delete/`）。
- **B6. 移除全站搜索与顶栏常驻搜索框**：删除 `SiteHeader.vue` 顶栏搜索框、移动抽屉搜索框及 `/search/` 页面与后端搜索接口。
- **B7. 移除文章/活动评论系统**：删除 `web/packages/ui/src/CComment*.vue`、文章详情与活动详情中的评论区、后台 `/admin/comments/` 及后端评论接口与通知。
- **B8. 移除前台「我要投稿」独立入口**：删除 `/submit/` 路由与页面，以及抽屉、页脚、新闻页中的投稿入口（文章统一由管理员/编辑在后台撰写）。
- **C9. 移除文章历史修订对比与图片集合（Collections）**：删除后台 `/admin/articles/:id/revisions/*`、`/admin/images/collections/` 及相关组件与 API。
- **C10. 移除后台数据报表、操作审计日志与内置后台手册**：删除 `/admin/activity/`、`/admin/log/`、`/admin/manual/` 及相关组件与 API。
- **C11. 清理历史废弃 301 重定向与线上公开样式指南**：删除 `routes.ts` 中的历史废弃重定向（`/scrims/*`、`/teams/:id/*`、`/me/teams/`、`/me/scrims/`、`/registrations/:id/` 等）以及公开的 `/_styleguide/*` 页面与组件样张路由。

### 明确不做什么

- **绝不修改或删除 `server/db/` 中已有的 SQLite 历史迁移文件，也不执行 `DROP TABLE`**：保证现有生产库（schema 38）零迁移、无损兼容启动。
- **绝不改动冻结的旧站 Django 代码**（`static/`、`templates/`、Python 应用）。
- **不部署到任何服务器**（等用户后续授权）。
- **不新增任何第三方依赖**，保留 313/314 轮既定的视觉风格、同源素材库与严格 CSP 约束。

## 任务

1. 先更新 `docs/design-next.md` 记录本轮用户拍板的功能减法与个人中心收敛规则。
2. 清理 `server/` 中 A/B/C 对应的包、路由、Handler 与死代码，重跑 `sjtuow apigen` 更新 `web/packages/api/src/gen/` 与 `docs/api-reference.md`，确保 `go test ./...`、`go vet`、`staticcheck` 全绿。
3. 精简 `web/packages/ui`、`web/packages/shared`、`web/packages/styles/input.css` 中被移除功能的组件与死代码。
4. 精简 `web/apps/site` 路由、页面与组件，并将个人中心合并为「个人资料」+「我的报名与账号」两页。
5. 精简 `web/apps/admin` 路由、页面、组件、仪表盘与导航，仅保留核心模块（文章、分类、页面、图片、活动、用户、角色、成员分组、全站设置）。
6. 同步更新前后台单测与浏览器检查脚本，跑通全量 `sh scripts/check.sh`、前台 `browser-check.mjs`、后台 `browser-check.mjs`、3 点变异测试及 `STRICT_CSP=1` 无头 Chrome 截图核对。

## 验收标准

- `sh scripts/check.sh` 退出 0（Go 全套门禁、`apigen` 一致、`vue-tsc --noEmit`、前后台 Vitest 全绿、首页壳 gzip 预算通过）。
- 前台 `browser-check.mjs` 与后台 `browser-check.mjs` 退出 0。
- 至少 3 项变异测试均抓红并还原。
- `STRICT_CSP=1` 无头 Chrome 关键视图（首页、活动、新闻、战队、成员、成员详情、个人资料、我的报名与账号）亮/暗/375px 零报错、零内联样式、零横向溢出，且实图目视核对无误。
