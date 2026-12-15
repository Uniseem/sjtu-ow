# 357 复核结果

## 结论

自查通过。

## 验证记录

1. **双认证并存全链路交叉排查**
   - 逐一检查全站全部 `social_login` 引用（共 11 处）：登录页与注册页保留 `site.social_login` 用于决定是否开启左右双栏；邮箱验证码确认页与找回密码三步页已全部解除 `site.social_login` 拦截；已登录后的改密、二次认证、我的报名与账号页、注销账号页已全部切换为按用户级 `user.social_only` 分流，与 Go 后端 `DeleteAccount`、`getSession` 完全闭环。
   - 核查仓库全部改动文件，确认零硬编码密钥、零真实邮箱密码或 OIDC 客户端密钥写入。
2. **双端变异测试与无头浏览器实测**
   - Go 与 Web 变异测试均以退出码 `1` 准确拦截；还原后整组全绿。
   - 无头 Chrome 核验 `/accounts/login/` 与 `/accounts/signup/` 在 `1440px`（左 `309px`、右 `714px`、同顶 `236px`）与 `390px`（上下堆叠，无横向溢出）均零内联样式、零脚本异常，目视核对了全部截图。

## 发现的问题

无遗留必改项。

## 判断里最没把握的

无。Casdoor 上游已对 OAuth 账号隔离 `email` 槽位，本站 `oidcAccount` 亦仅按 `issuer + subject` 识别且不隐式合并本地邮箱账号，双轨并存边界清晰安全。

## 文档更新

- 已更新 `docs/design-next.md`、`docs/api-reference.md`（`apigen` 生成）与 `handoff/STATUS.md`（354 摘要归档至 `handoff/archive/status-recent-354.md`）。
