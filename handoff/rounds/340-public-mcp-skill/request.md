# 340 在公开仓库内置 SJTU-OW MCP Agent Skill

## 背景

用户希望在公开仓库中提供一个标准 Agent Skill，后续把管理密钥交给管理员（或普通成员自用）时，只需让对方对自己的 AI 说一句安装该仓库 skill 即可直接接入并使用 SJTU-OW MCP 服务。

## 本轮范围

**做什么**：
1. 在仓库标准目录 `skills/sjtu-ow-mcp/SKILL.md` 新增公开 Agent Skill，涵盖 MCP 接入配置（`https://sjtu.ow-shanghaiuniversity.com/api/mcp`）、管理密钥与个人密钥区分、`base_version` 乐观锁与安全确认规则，以及文章、图片、战队（真实用户 + 虚构队员与头像）、站点页面、活动、成员分组、用户与设置的全套 MCP 工具工作流。
2. 在 `README.md` 入口表增加该 Skill 链接与一键安装提示。
3. 补齐本轮文档与 `handoff/STATUS.md` 并推送。

**明确不做什么**：
- 不改动前后端业务代码与数据库迁移，不部署到正式站。

## 验收标准

- `skills/sjtu-ow-mcp/SKILL.md` 符合 Agent Skills YAML frontmatter 规范（`name`、`description`），所有工具名与 339 轮 `server/internal/mcp/mcp.go` 实际暴露的工具名完全一致。
- GitHub Actions CI 通过。
