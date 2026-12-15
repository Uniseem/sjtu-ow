# 357 近期状态归档

**357（2026-12-16，已随 358 部署）**：按用户要求将登录页（`/accounts/login/`）与注册页（`/accounts/signup/`）改为左右双栏：左栏为微信、Google、GitHub 第三方快捷登录/注册，右栏恢复本站邮箱密码登录、邮箱验证码注册与找回密码链路；Go 后端在启用 OIDC 时同时开放全部 12 个邮箱密码与找回接口，并在 `SessionUser` 透传 `social_only` 按用户区分改密、二次认证与注销账号流程。Go 整组、`apigen`、Web 整组、双端变异测试与无头 Chrome 1440/390 截图通过。见 [357 报告](../rounds/357-dual-auth-columns/report.md)。
