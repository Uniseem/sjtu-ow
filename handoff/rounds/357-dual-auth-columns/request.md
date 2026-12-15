# 357 登录与注册改为左第三方（微信／Google／GitHub）右邮箱双栏并存

## 背景

用户指示：
1. 「然后就是关于那个注册和登录，现在改成左边一栏是微信谷歌github，右边一栏把邮箱注册放回去吧。这些信息去看桌面上的联觉律动文件夹」
2. 「搞完就直接部署到正式站点，同样的之前的那个正式站的相关信息可以清理掉。」

此前 309 轮将 OIDC（`site.social_login === true`）与本站邮箱密码做成了全站二选一互斥开关：一旦服务端配置 `OIDC_ISSUER`/`OIDC_CLIENT_ID`/`OIDC_CLIENT_SECRET`，后端不再注册 `/api/auth/register`、`/api/auth/login`、`/api/auth/verify-email`、`/api/auth/reset-password` 等 12 个邮箱密码接口，前台 `/accounts/signup/`、`/accounts/confirm-email/`、`/accounts/password/reset/` 全部强制重定向至 `/accounts/login/`，且二次认证与注销账号直接按站点 `social_login` 而非当前用户自身账号类型判断。

本轮（357）完成双栏认证前后端改造与整组验收，下一轮（358）构建 `linux/amd64` 镜像、在正式站配置私有 SMTP 环境变量（飞书公共邮箱 `noreply@syntrofic.com`）、备份并按 337 方式清库重建空骨架与全链路公网验收。

## 本轮范围

### 做什么
1. **更新设计文档**：在 `docs/design-next.md` 记录 357 轮双栏登录/注册与按账号区分安全校验的修订。
2. **Go 后端同时开放 OIDC 与邮箱密码链路，并按用户区分账号类型**：
   - `server/internal/accounts/accounts.go`：`Routes` 始终注册邮箱注册、邮箱验证码确认/重发、邮箱密码登录、找回密码、修改密码与密码二次认证接口，不再因 `s.oidcLogin != nil` 关闭；`OIDCRoutes` 在配置 OIDC 时继续同时提供 `/api/auth/oidc/start` 与 `/api/auth/oidc/callback`。
   - `SessionUser` 兼容新增 `social_only?: boolean`（`!auth.IsUsable(u.PasswordHash) && s.oidcLogin != nil`）：纯第三方账号为 `true`，邮箱密码账号为 `false`。
   - `oidcNext` 额外排除 `/accounts/signup` 前缀防止登录后回跳注册页。
   - `DeleteAccount` 改为按 `!auth.IsUsable(u.PasswordHash) && s.oidcLogin != nil` 判定走 OIDC 最近二次认证还是校验当前密码。
   - 运行 `sjtuow apigen` 同步生成的 TypeScript 契约与 `docs/api-reference.md`。
3. **前台双栏登录与双栏注册页 + 账号安全按用户分流**：
   - `AuthLayout.vue` 兼容新增可选 `wide?: boolean`（默认单栏输出不变，保证既有快照零回归）。
   - 新增 `SocialAuthColumn.vue` 封装左栏微信、Google、GitHub 品牌图标按钮与协议同意勾选。
   - `Login.vue` 与 `Signup.vue` 在 `site.social_login === true` 时渲染左右双栏白卡：左栏为微信、Google、GitHub 快捷登录/注册，右栏分别为邮箱密码登录（含找回密码与去注册入口）与邮箱验证码注册表单（含去登录入口）；`Signup.vue`、`ConfirmEmail.vue`、`PasswordReset*.vue` 移除 `site.social_login` 强制跳转。
   - `MyRegistrations.vue`、`PasswordChange.vue`、`Reauthenticate.vue`、`DeleteAccount.vue` 改为按 `viewer.user?.social_only === true` 区分纯第三方账号与邮箱密码账号。
4. **单测、变异与无头浏览器截图核验**：更新并扩充 `auth_test.go` 与 `accounts.test.ts`，跑通 Go 整组与 `cd web && pnpm test` 全绿，并用无头 Chrome 核验 `1440px` 与 `390px` 下双栏登录/注册页。

### 明确不做什么
- 绝不在代码仓库、日志或报告中写入任何 OIDC 密钥或飞书邮箱 SMTP 密码明文（系统凭据仅在 358 发版时写入部署机 `600` 私有环境文件）。
- 不新增任何第三方 Go / npm 依赖。

## 任务

1. **设计修订（`docs/design-next.md`）**
   - 验证方式：核对第 9 节变更记录与 309/357 章节描述。
2. **后端双认证并存与 `social_only` 透传（`accounts.go`、`auth_test.go`、`apigen`）**
   - 验证方式：Go 整组检查 + `TestReauthEmailChangeAndOIDC` 覆盖 OIDC 模式下注册/登录/OIDC 并存及两类账号注销校验。
3. **前端左右双栏登录/注册与账号安全分流（`AuthLayout.vue`、`SocialAuthColumn.vue`、`Login.vue`、`Signup.vue` 等 + `accounts.test.ts`）**
   - 验证方式：`cd web && pnpm test` + 变异测试 + 无头 Chrome `1440px` / `390px` 实测截图。

## 验收标准

- Go 整组（`gofmt`、`go vet`、`staticcheck`、`govulncheck`、`go test ./...`、`apigen`）退出码 `0`。
- `cd web && pnpm test` 退出码 `0`。
- 本地 `:3000` 预览中 `/accounts/login/` 与 `/accounts/signup/` 均在桌面端左栏显示微信/Google/GitHub、右栏显示邮箱登录/邮箱注册，移动端上下清晰堆叠无横向溢出。
- 提交双推并确认 GitHub Actions CI 全绿后进入 358 正式站清库发版。
