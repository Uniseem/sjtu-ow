# 335 实现报告：取消管理员、API 密钥、管理密钥文件、MCP、「暴雪官方」分类

## 结论

完成，自查通过，未部署（正式站仍为 332-f65a563；本轮含迁移 00040、00041，上线需用户授权，上线后还要在部署机上生成管理密钥文件）。

## 逐条结果

1. **人人可写可发、不设审查**：已验证且未被限制投稿的登录用户派生 `contributor`（`admin.enter`、`articles.publish_own`、`images.contribute`），保存后直接发布；内容送审在 308 轮已不接线。本轮保持现状并写进设计；MCP 测试实证个人密钥写文章发布后 `live=1`、作者为本人。
2. **「暴雪官方」分类**：`00041_blizzard_category.sql` 在已有分类的库里追加（slug `blizzard`，排在最后，允许投稿）；空库（测试、新装）不插，开发种子同步加入。本地预览库迁移后分类为 公告/战报/攻略/暴雪官方。
3. **没有管理员**：`accounts.BuildViewer` 只用派生角色，不再读存储角色、不再给 `Superuser`；`CanUse` 去掉超管豁免；`RunsAdmin` 不看 `is_superuser`。数据库里的标记与角色分配保留（可逆）。后台管理栏目对会话自然隐藏（实测前超管 `officer@screens.test` 登录后台只见 首页/内容/账号，`/admin/users/` 403）。`createsuperuser` 命令删除。
4. **管理密钥文件**：新包 `server/internal/apikeys`。`ADMIN_API_KEY_FILE` 或 `数据目录/admin-api-key`，至少 32 字符，按修改时间/大小重读；常量时间比较 SHA-256；匹配得到 `Via=admin_key`、`Superuser` 的「站务」身份（系统账号首次使用时创建：无可用密码、邮箱未验证，不能登录、不上成员墙）。`sjtuow admin-key [-rotate] [-file]` 生成 600 权限文件，已存在不覆盖。
5. **用户 API 密钥**：迁移 `00040_api_keys.sql`（只存 SHA-256、前缀、名称、时间）。`GET/POST /api/admin/api-keys`、`DELETE /api/admin/api-keys/{id}`（Member 门，导航「账号 → API 密钥」）；生成与撤销只允许网站会话（`Viewer.Via` 区分）；每人最多 10 把有效密钥；最近使用时间每分钟最多写一次；停用、注销账号时作废全部密钥。请求解析：带 `Authorization: Bearer` 时只看密钥（无效即匿名，不回退 Cookie）。
6. **MCP**：新包 `server/internal/mcp`，`POST /api/mcp`（GET/DELETE 405），Streamable HTTP 无状态 JSON-RPC：`initialize`（协商 2025-06-18 / 2025-03-26 / 2024-11-05，返回中文使用说明与当前身份）、`ping`、`tools/list`、`tools/call`、通知 202、批量。必须是 API 密钥（会话 Cookie 不行，401 带 `WWW-Authenticate: Bearer`）。工具 = 注册表里当前身份 `Allowed` 的接口（除 `/api/auth/*` 与密钥管理），名称如 `post_articles_id_publish`，入参 Schema 由入参类型反射生成（路径参数、查询参数、`body`），常用接口带中文说明与只读/删除标注。调用在服务内构造请求交给 `api.ServeMux` 的处理器，权限、限流、校验、幂等与网页一致，结果为 `HTTP 状态 + JSON`，≥400 标 `isError`。未加依赖。本地实测：个人密钥 44 个工具、管理密钥 99 个。
7. **后台页面**：`web/apps/admin/src/pages/account/ApiKeys.vue`：生成（名称）、一次性显示与复制、列表（名称、前缀、生成与最近使用时间）、确认后撤销、MCP 接入说明（地址由接口返回的 `mcp_path` 拼出、通用 JSON 配置、Claude Code 命令，刚生成的密钥自动填入）。`pre.b-mono` 代码块样式。
8. 文档：`docs/design-next.md`「无管理员、API 密钥与 MCP（335–336）」；`docs/operations.md`「管理密钥与 API 密钥」（部署机生成命令、轮换、使用）；`docs/development.md` 本地管理密钥与 MCP。

## 验收输出

本机运行，Go 1.26.12，Node v22.24.0。

- Go：`gofmt -l .` 空；`go vet ./...`、`staticcheck ./...` 通过；`go test -count=1 ./...` 17 个包 ok（新增 `apikeys` 2 个、`mcp` 3 个测试；`accounts`、`tournaments` 测试改为管理操作走管理密钥身份，并断言前超管会话被拒、存储角色不再生效）；`govulncheck` 「Your code is affected by 0 vulnerabilities」；`sjtuow apigen` 重跑无新差异。
- Web：`cd web && pnpm test` 退出码 0（站点 204/204、根 24/24、后台 9/9；首页壳 gzip 97322 字节）；`browser-check.mjs` `BROWSER-CHECK-OK`。
- 变异（均已还原）：密钥可生成密钥 → `TestPersonalKeysActAsTheirOwnerOnly` 失败；会话恢复存储角色与超管 → `admin_test` 与 `apikeys_test` 失败；MCP 不按权限过滤工具 → `TestToolsFollowTheKeysRights` 失败。
- 本地实测（预览库迁移到 41，`sjtuow admin-key` 生成文件 600）：成员登录后台见 首页/内容/账号，「API 密钥」页生成密钥、复制框与 MCP 配置正确；前超管同样只有这三栏、`/admin/users/` 403；用该密钥 curl JSON-RPC：`initialize` 协商 2025-06-18，`tools/list` 44 个（管理密钥 99 个），`post_articles` + `post_articles_id_publish` 发布「MCP 发布测试：暴雪官方消息」成功并出现在 `/api/page/news?category=blizzard`，个人密钥调 `get_admin_users_id` 得 -32602。
- `impeccable detect --json --changed`：`[]`。
- 非测试 Go 代码 14,928 → 15,743 行（新增两个包 804 行），仍低于 311 定的 17,644。

## 部署时注意

- 迁移 38/39 → 41；上线后在部署机执行 `… exec -T server /srv/sjtuow/sjtuow admin-key` 生成管理密钥（明文只在部署机输出一次）。不生成则没有任何人能管理。
- 上线即生效：现有超级管理员账号失去管理权限。

## 改动文件

- 新增：`server/internal/apikeys/{apikeys,apikeys_test}.go`、`server/internal/mcp/{mcp,mcp_test}.go`、`server/db/migrations/00040_api_keys.sql`、`00041_blizzard_category.sql`、`web/apps/admin/src/pages/account/{ApiKeys.vue,routes.ts}`
- 修改：`server/internal/app/app.go`、`server/internal/accounts/{accounts.go,admin_test.go,auth_test.go}`、`server/internal/backoffice/backoffice.go`、`server/internal/tournaments/tournaments_test.go`、`server/cmd/sjtuow/{main.go,main_test.go}`、`web/apps/admin/src/router.ts`、`web/packages/styles/input.css`
- 生成：`web/packages/api/src/gen/{index,nav}.ts`、`docs/api-reference.md`
- 文档：`docs/design-next.md`、`docs/operations.md`、`docs/development.md`、`handoff/rounds/335-no-admin-api-keys/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-332.md`
