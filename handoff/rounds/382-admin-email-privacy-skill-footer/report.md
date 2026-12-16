# 第 382 轮实现报告：管理密钥隐藏用户注册邮箱、完善 MCP Skill 引导与页脚 GitHub 入口

## 改动摘要

1. **后端管理接口注册邮箱隐藏**：
   - `server/internal/backoffice/backoffice.go`：`searchUsers` 去掉 `u.email LIKE` 条件并不再查出/返回 `u.email`。
   - `server/internal/accounts/accounts.go`：`GetUserDetail` 在计算 `isDeleted` 后清空 `u.Email` 与 `u.EmailNorm`；`groupDetail` 与 `SearchGroupPeople` 不再查询、匹配或返回 `u.email`。
   - `server/internal/platform/api/api.go`：`AuditQuery` 不再返回 `u.email`（`actor_email` 固定为空串）。
   - 活动报名板 `GET /api/admin/tournaments/{id}/board` 未改动，继续按设计提供游戏 ID、分路与段位信息。
2. **MCP Skill 上手引导**：
   - `skills/sjtu-ow-mcp/SKILL.md`：新增「1.1 安装与配置完成后：必须主动告诉用户能做什么」与「用户隐私边界」规则，区分管理密钥（`owadmin_…`）与个人密钥（`owk_…`）分别给出可执行的自然语言示例。
3. **页脚 GitHub 图标与链接**：
   - `web/apps/site/src/components/SiteFooter.vue` 与 `web/packages/styles/input.css`：在 `<BrandMark />` 下方新增 `.c-footer__repo` 链接（含 GitHub SVG 图标，指向 `https://github.com/Uniseem/sjtu-ow`，新标签打开 `rel="noopener noreferrer"`）。

## 验证结果

- 前端单测与构建：本机运行 `pnpm --filter @sjtu-ow/site test` 全绿（18 个测试文件 / 174 项测试通过，Tailwind CSS + Vite Client + Vite SSR 构建通过）。
- Go 后端单测：本机未安装 Go，已补充 `admin_test.go`、`profile_test.go`、`backoffice_test.go` 隐私回归断言，推送后由 GitHub Actions CI 全量验证。
