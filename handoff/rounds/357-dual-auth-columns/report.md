# 357 实现报告

## 结论

完成。按用户要求将登录页（`/accounts/login/`）与注册页（`/accounts/signup/`）改为左右双栏布局：左栏展示微信、Google、GitHub 第三方快捷登录／注册入口与协议同意勾选，右栏恢复本站邮箱密码登录、邮箱验证码注册及找回密码链路；Go 后端在配置 OIDC 时同时保留全部 12 个邮箱密码与找回接口，并通过 `SessionUser.social_only` 按用户自身是否持有本地可用密码区分修改密码、二次认证与注销账号流程。

## 逐条结果

1. **设计修订（`docs/design-next.md`）**
   - 在第 9 节变更记录新增 `2026-12-16（357）` 条目，并将「第三方登录（309）」修订为「第三方登录与邮箱双栏并存（309，357 修订）」。
2. **后端双认证并存与 `social_only` 透传（`accounts.go`、`auth_test.go`、`apigen`）**
   - `server/internal/accounts/accounts.go`：`Routes` 移除 `if s.oidcLogin == nil` 条件，使注册、邮箱验证码确认/重发、邮箱密码登录、找回密码、修改密码与密码二次认证接口在启用 OIDC 时同时开放；`SessionUser` 兼容新增 `SocialOnly bool`（`!auth.IsUsable(u.PasswordHash) && s.oidcLogin != nil`）；`oidcNext` 增加排除 `/accounts/signup` 前缀；`DeleteAccount` 改为按 `!auth.IsUsable(u.PasswordHash) && s.oidcLogin != nil` 区分纯第三方账号（校验最近 OIDC 二次认证）与邮箱密码账号（校验当前密码）。
   - 执行 `sjtuow apigen` 更新 `web/packages/api/src/gen/index.ts` 与 `docs/api-reference.md`。
3. **前端左右双栏登录／注册及账号安全按用户分流**
   - `web/packages/ui/src/AuthLayout.vue`：兼容新增可选 `wide?: boolean`（默认单栏输出不变，保证既有快照零回归；`wide` 为真时启用 `.c-auth--split` 双栏宽卡）。
   - `web/apps/site/src/components/SocialAuthColumn.vue`：封装左栏微信、Google、GitHub 品牌矢量图标按钮与协议同意勾选框。
   - `web/apps/site/src/pages/Login.vue` 与 `Signup.vue`：`site.social_login === true` 时渲染左栏微信/Google/GitHub、中间分隔线「或」、右栏邮箱登录（含找回密码与去注册）/邮箱注册（含去登录）；移除 `Signup.vue`、`ConfirmEmail.vue`、`PasswordReset.vue`、`PasswordResetCode.vue`、`PasswordResetComplete.vue` 中对 `site.social_login` 的强制重定向。
   - `MyRegistrations.vue`、`PasswordChange.vue`、`Reauthenticate.vue`、`DeleteAccount.vue`：由站点级 `site.social_login` 改为按用户级 `user.social_only === true` 决定是否隐藏改密及采用 OIDC 二次认证。

## 验收输出

1. **Go 整组检查**
   - 命令：`cd server && test -z "$(gofmt -l .)" && go vet ./... && staticcheck ./... && govulncheck ./... && go test ./... && go run ./cmd/sjtuow apigen`
   - 结果：退出码 `0`（0 漏洞，18 包单测全部通过，生成物一致）。
2. **Web 整组检查（`task-1187`）**
   - 命令：`cd web && pnpm test`
   - 结果：退出码 `0`（`vue-tsc --noEmit` 通过；`@sjtu-ow/site` 17 文件 / 209 用例全绿 + 客户端与 SSR 生产构建通过；根包 13 用例与 `@sjtu-ow/admin` 5 用例 + 构建全部通过）。
3. **前后端变异测试**
   - Go：将 `SocialOnly` 临时篡改为 `s.oidcLogin != nil`，`go test ./internal/accounts/... -run TestReauthEmailChangeAndOIDC` 以退出码 `1` 失败；还原后通过。
   - Web：将 `PasswordChange.vue` 临时改回 `site?.social_login === true`，`vitest run src/accounts.test.ts` 以退出码 `1` 失败；还原后通过。
4. **无头 Chrome 多视口实测与截图**
   - 命令：`node .../scratch/verify-357.mjs`（退出码 `0`）：
     - `[AUTH_login_1440]`：`{"hasSplit":true,"providers":["wechat","google","github"],"socialLeft":309,"emailLeft":714,"socialTop":236,"emailTop":236,"innerWidth":1440,"scrollWidth":1440,"hasInlineStyle":false}`
     - `[AUTH_login_390]`：`{"hasSplit":true,"providers":["wechat","google","github"],"socialLeft":37,"emailLeft":37,"socialTop":196,"emailTop":562,"innerWidth":390,"scrollWidth":390,"hasInlineStyle":false}`
     - `[AUTH_signup_1440]`：`{"hasSplit":true,"providers":["wechat","google","github"],"socialLeft":309,"emailLeft":714,"socialTop":236,"emailTop":236,"innerWidth":1440,"scrollWidth":1440,"hasInlineStyle":false}`
     - `[AUTH_signup_390]`：`{"hasSplit":true,"providers":["wechat","google","github"],"socialLeft":37,"emailLeft":37,"socialTop":196,"emailTop":562,"innerWidth":390,"scrollWidth":390,"hasInlineStyle":false}`

## 设计偏差

无。

## 未完成 / 顺带发现 / 需要确认

- 紧接进入第 358 轮：构建 `linux/amd64` 镜像、在正式站（BeroHost-DE）注入飞书公共邮箱私有 SMTP 环境变量、备份并按用户要求清空旧数据重建空骨架与公网全链路验收。

## 改动文件

- `docs/design-next.md`
- `docs/api-reference.md`
- `server/internal/accounts/accounts.go`
- `server/internal/accounts/auth_test.go`
- `web/packages/api/src/gen/index.ts`
- `web/packages/ui/src/AuthLayout.vue`
- `web/packages/styles/input.css`
- `web/apps/site/src/components/SocialAuthColumn.vue`
- `web/apps/site/src/pages/Login.vue`
- `web/apps/site/src/pages/Signup.vue`
- `web/apps/site/src/pages/ConfirmEmail.vue`
- `web/apps/site/src/pages/PasswordReset.vue`
- `web/apps/site/src/pages/PasswordResetCode.vue`
- `web/apps/site/src/pages/PasswordResetComplete.vue`
- `web/apps/site/src/pages/PasswordChange.vue`
- `web/apps/site/src/pages/MyRegistrations.vue`
- `web/apps/site/src/pages/Reauthenticate.vue`
- `web/apps/site/src/pages/DeleteAccount.vue`
- `web/apps/site/src/accounts.test.ts`
- `handoff/rounds/357-dual-auth-columns/request.md`
- `handoff/rounds/357-dual-auth-columns/report.md`
- `handoff/rounds/357-dual-auth-columns/review.md`
- `handoff/archive/status-recent-354.md`
- `handoff/STATUS.md`
