# 第 382 轮任务说明：管理密钥隐藏用户注册邮箱、完善 MCP Skill 上手引导与页脚 GitHub 入口

## 任务目标

1. **管理密钥隐私收口**：禁止管理员 API 密钥（及所有管理接口）查看或按邮箱搜索其他用户的注册邮箱，仅隐藏注册邮箱，不影响活动报名板的游戏 ID 与联系方式等业务信息：
   - `GET /api/admin/users/search`：不再返回 `u.email`（置空），查询条件移除 `u.email LIKE`。
   - `GET /api/admin/users/{id}`：始终清空返回对象中的 `Email` / `EmailNorm`（保留注销判断 `is_deleted`）。
   - `GET /api/admin/member-groups/{id}` 及成员分组写接口返回值：不再返回成员邮箱。
   - `GET /api/admin/member-groups/{id}/people`：不再按邮箱搜索，也不再返回邮箱。
   - `GET /api/admin/log`（`AuditQuery`）：`actor_email` 固定返回空串。
2. **Skill 引导升级**：更新 `skills/sjtu-ow-mcp/SKILL.md`，要求 AI 在帮用户安装并配置好 MCP / 密钥后，主动核验身份并用通俗中文告知用户这把密钥能做什么及示例指令，同时注明隐私边界。
3. **页脚 GitHub 入口**：在站点页脚 `SiteFooter.vue` 的 `SJTU-OW` 品牌标志正下方添加带 GitHub 图标的仓库链接（`https://github.com/Uniseem/sjtu-ow`）。
4. **测试与提交**：补充 Go 单测与前端 `shell.test.ts` 断言，提交并推送 `origin` 与 `gitlab` 触发 CI 验证，随后进入 383 轮发版上线。
