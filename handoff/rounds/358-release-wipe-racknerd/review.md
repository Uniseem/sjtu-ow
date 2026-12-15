# 358 复核结果

## 结论

自查通过。

## 验证记录

1. **生产防误操作与回滚能力复核**
   - BeroHost-DE 旧库与媒体在停机前已完整备份并核对 SHA256，停机采用逐个 `stop -t 30`（`worker → server → web → proxy`），旧数据卷未删除；需要回滚时只需将 `anylocate.cc` 记录指回 `189.24.110.12` 并在 BeroHost-DE 启动原容器。
   - RackNerd 严格遵守「只跑正式业务、不编译不留构建物」与「Docker 端口只绑 `127.0.0.1`（防绕过 ufw）」两条硬规则：`ss -tlnp` 仅 `127.0.0.1:22887` 监听，上传目录 `/tmp/sjtu-ow-rel-358` 已删除。
2. **全链路独立探测**
   - 在 BeroHost-DE 完全停机后执行 `verify-live-358.mjs`，排除任何旧源站残留响应可能：24 个公网桌面/移动视图、MCP 91 工具、微信/Google/GitHub OIDC 授权跳转、邮箱登录/注册接口及飞书 SMTP 465 SSL 登录（`235`）全部实测通过，人工核对了线上首页、登录页、注册页实拍截图。
3. **凭据零泄露检查**
   - 检查 `sjtu-ow` 与 `machine-management` 工作区及提交内容，零明文密钥、零环境变量口令。

## 发现的问题

无。

## 判断里最没把握的

- 真实用户收信投递与第三方扫码回调最后一步依赖外部个人邮箱/微信客户端交互，本次按惯例通过 `smtp.feishu.cn:465` SSL `235` 登录成功与 OIDC 授权地址生成探针验证到外部边界。

## 文档更新

- 已更新 `docs/operations.md`、`handoff/STATUS.md`（归档 355 至 `handoff/archive/status-recent-355.md`），并同步 `Uniseem/machine-management` 与 `syntrofic/secret`。
