# 338 战队数据化与管理密钥维护

## 背景

用户反馈正式站战队页展示的是 311 轮写死的前端占位数据（`web/apps/site/src/data/teams.ts` 中的「主坦位」「机动输出」等），要求改为真实数据驱动：允许将站内真实用户加入战队，在真实用户尚未加入时也允许管理 API key 自行创建虚构队员（含自定义头像、昵称、游戏 ID、位置、常用英雄、队长标记等）。

## 本轮范围

**做什么**：
1. 先更新 `docs/design-next.md` 补充 338 轮战队数据化设计。
2. 新增 SQLite 迁移 `server/db/migrations/00042_squads.sql`（`squads` 与 `squad_members` 两表，不触碰旧冻结表 `teams`/`team_memberships`）。
3. 在 `server/internal/accounts/teams.go` 实现公开读取（`GET /api/teams`）与仅管理密钥可调用的管理接口（`GET/POST /api/admin/teams`、`GET/PATCH/DELETE /api/admin/teams/{id}`、`POST /api/admin/teams/{id}/members`、`PATCH/DELETE /api/admin/team-members/{id}`），并接入 `GET /api/page/home`（新增 `stats.team_count` 与 `teams`）及更新 MCP `instructions`。
4. 运行 `sjtuow apigen` 更新 `web/packages/api/src/gen/` 与 `docs/api-reference.md`。
5. 删除 `web/apps/site/src/data/teams.ts`，改造 `section-loaders.ts`、`Teams.vue`、`Home.vue` 读取真实后端接口，支持空态、真实用户头像与主页链接、虚构队员自定义头像与英雄头像回退。
6. 补齐 Go 单元测试、前端 SSR 单元测试，运行全套 `sh scripts/check.sh`、浏览器验收 `browser-check.mjs` 与至少一项变异验证。

**明确不做什么**：
- 不恢复旧站用户自建战队/申请/退役流程（`/teams/5/`、`/teams/new/` 等保持 404）。
- 不新增前端第三方依赖，不改旧站冻结目录，不自动部署到正式站。

## 任务

1. **数据库与后端接口**：新增迁移 `00042_squads.sql` 和 `server/internal/accounts/teams.go`，实现真实用户与虚构队员并存、头像与资料继承/覆盖、管理权限校验与首页联动。
   - 验证：`go test ./...` 含新增 `teams_test.go` 全绿。
2. **契约生成与 MCP 说明**：执行 `go run ./cmd/sjtuow apigen`，确认生成的 TypeScript 客户端与 `docs/api-reference.md` 无手改漂移，MCP 管理密钥工具列表包含新路由。
   - 验证：`git diff --exit-code -- ../web/packages/api/src/gen` 与 MCP 单测。
3. **前台战队页与首页改造**：删除静态占位文件 `web/apps/site/src/data/teams.ts`，改造 `Teams.vue`、`Home.vue`、`section-loaders.ts` 与相关测试。
   - 验证：`cd web && pnpm test` 与 `browser-check.mjs` 通过。

## 验收标准

- `sh scripts/check.sh` 整组退出 0（`gofmt`、`go vet`、`staticcheck`、`govulncheck`、`go test ./...`、`apigen`、`pnpm test`）。
- `node web/apps/site/browser-check.mjs` 输出 `BROWSER-CHECK-OK`。
- 变异验证：至少一处关键逻辑改坏后对应测试变红，改回后恢复绿灯。
