# 338 实现报告

## 结论

完成（本地全套检查、真实浏览器验收与两处变异验证通过，未部署到正式站）。

## 逐条结果

1. **设计更新**：在 `docs/design-next.md` 新增「战队数据化与管理密钥维护（338）」一节，明确移除静态占位、数据库持久化、关联真实用户与虚构队员并存、仅管理密钥可维护的规则。
2. **数据库迁移与后端接口**：
   - 新增 `server/db/migrations/00042_squads.sql`（`squads` 与 `squad_members` 两张表，不触碰旧冻结表 `teams`/`team_memberships`）。
   - 新增 `server/internal/accounts/teams.go`，实现：
     - 公开接口：`GET /api/teams`（只返回可见战队；真实用户默认继承昵称、头像、首个公开游戏 ID，且返回 `user_id`；虚构队员支持自定义昵称、头像 `avatar_image_id`、游戏 ID、位置、队长、常用英雄与备注）。
     - 管理接口（需 `member_groups.manage` 权限，仅部署机管理密钥拥有）：`GET/POST /api/admin/teams`、`GET/PATCH/DELETE /api/admin/teams/{id}`、`POST /api/admin/teams/{id}/members`、`PATCH/DELETE /api/admin/team-members/{id}`。
   - 在 `server/internal/content/content.go` 的 `GET /api/page/home` 兼容新增 `stats.team_count` 与 `teams` 字段。
   - 在 `server/internal/mcp/mcp.go` 的 `instructions` 补充战队与头像上传工具指引；上述路由自动暴露为 `/api/mcp` 工具。
   - 新增单测 `server/internal/accounts/teams_test.go`。
3. **契约生成**：运行 `go run ./cmd/sjtuow apigen`，生成更新 `web/packages/api/src/gen/index.ts` 与 `docs/api-reference.md`。
4. **前台战队页与首页改造**：
   - 删除静态占位文件 `web/apps/site/src/data/teams.ts`。
   - `web/apps/site/src/section-loaders.ts` 的 `loadTeams` 改为调用 `getApiTeams(ctx.api)`。
   - `web/apps/site/src/pages/Teams.vue` 改为读取真实接口数据：空态显示「还没有公开展示的战队。」；头像优先 `avatar_image_id`，次选常用英雄头像/默认头像；关联真实用户的队员姓名链接到 `/members/<user_id>/`，虚构队员纯文本展示。
   - `web/apps/site/src/pages/Home.vue` 统计数字改为 `stats.team_count`，底部战队舞台改为 `v-if="teams.length"` 由 `home.teams` 驱动。
   - 更新 `web/apps/site/src/teams-events.test.ts`、`content.test.ts`、`member-showcase.test.ts` 与 `browser-check.mjs`。

## 验收输出

- **Go 整组（`gofmt`、`go vet`、`staticcheck`、`govulncheck`、`go test ./...`、`apigen`）**：
  - `govulncheck ./...`：`0 vulnerabilities`
  - `go test ./...`：15 个包全部 `ok`（含 `accounts`、`content`、`mcp`），退出 0。
  - `go run ./cmd/sjtuow apigen`：退出 0。
- **Web 整组（`cd web && pnpm test`）**：
  - `vue-tsc --noEmit`、site 16 个测试文件 205 条测试、根测试、admin 测试、SSR 生产构建与预算检查全部通过，退出 0。
- **真实浏览器验收（`cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`）**：
  - 输出 `BROWSER-CHECK-OK`，退出 0。
- **变异验证**：
  - 变异 1：移除 `PublicTeams` 的 `WHERE is_visible=1` → `TestTeamsPublicAndAdminAPI` 立即失败（`expected 1 visible squad, got 2`，退出 1）；还原后通过（退出 0）。
  - 变异 2：移除 `Teams.vue` 的 `if (member.avatar_image_id)` → `teams-events.test.ts` 立即失败（缺少 `/media/r/101/fill-288x288.webp`，退出 1）；还原后通过（退出 0）。

## 设计偏差

无。

## 未完成 / 顺带发现 / 需要确认

- 本轮仅在本地完成并推送代码，**尚未部署到正式站**；正式站需在用户授权部署并执行迁移 `00042` 后生效。
- 后台网页未新增战队编辑页（按 335 无管理员架构，管理操作统一通过管理 API key 与 MCP 完成）。

## 改动文件

- `docs/design-next.md`
- `docs/api-reference.md`
- `server/db/migrations/00042_squads.sql`
- `server/internal/accounts/teams.go`
- `server/internal/accounts/teams_test.go`
- `server/internal/accounts/accounts.go`
- `server/internal/content/content.go`
- `server/internal/mcp/mcp.go`
- `web/packages/api/src/gen/index.ts`
- `web/apps/site/src/data/teams.ts`（删除）
- `web/apps/site/src/section-loaders.ts`
- `web/apps/site/src/pages/Teams.vue`
- `web/apps/site/src/pages/Home.vue`
- `web/apps/site/src/teams-events.test.ts`
- `web/apps/site/src/content.test.ts`
- `web/apps/site/src/member-showcase.test.ts`
- `web/apps/site/browser-check.mjs`
- `handoff/STATUS.md`
- `handoff/rounds/338-teams-db-and-roster/{request,report,review}.md`
