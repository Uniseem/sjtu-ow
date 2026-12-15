# 339 实现报告

## 结论

完成（Go/Web 全套检查与变异验证通过，未部署到正式站）。

## 逐条结果

1. **设计更新**：在 `docs/design-next.md` 新增「MCP 工具精简与说明完善（339）」。
2. **工具精简**：在 `server/internal/mcp/mcp.go` 的 `defaultSkip` 中剔除 17 个不适合暴露给 AI 助手的路由：
   - 纯前端 UI 辅助：`GET /api/admin/navigation`、`GET /api/admin/home`、`GET /api/admin/articles/{id}/preview-page`、`POST /api/admin/markdown/preview`、`GET /api/admin/tournaments/editor-defaults`、`GET /api/admin/tournaments/{id}/copy-preview`、`GET /api/me/agenda`。
   - 已退役角色接口（335 起无管理员角色）：`GET /api/admin/roles`、`POST /api/admin/roles/{id}/restrictions`、`DELETE /api/admin/roles/{id}/restrictions/{rule}`、`PATCH /api/admin/users/{id}/roles`。
   - 部署运维与测试接口：`GET/PATCH /api/admin/settings/backup`、`POST /api/admin/settings/backup/secret`、`POST /api/admin/settings/test-storage`、`POST /api/admin/settings/test-email`。
   - 整包账号导出：`GET /api/me/export`。
3. **全量工具说明与防泄露**：补全 `describe` 映射表覆盖全部保留工具（90 个管理密钥工具 / 约 35 个个人密钥工具）；删除 `rt.NoLimitStr` 回退逻辑，不再向模型暴露「后台，有能力的门」「由客户端防抖」等内部备注。
4. **身份分流引导与传图上限**：`initialize.instructions` 拆分为 `baseInstructions` 与 `adminInstructions`，管理密钥额外获得站点页、战队、活动生命周期指引，个人密钥不再看到无权调用的管理指引；`maxRequest` 从 `2 MiB` 放宽到 `24 MiB` 以兼容经 MCP 上传 base64 图片。
5. **单测守护**：`server/internal/mcp/mcp_test.go` 装配全站 6 个模块路由，强制断言过滤路由不出现、每个暴露工具均有中文说明且无内部备注泄露、引导文案按身份分流。

## 验收输出

- `sh scripts/check.sh`：Go 段（`gofmt`/`go vet`/`staticcheck`/`govulncheck` 0 漏洞/`go test ./...`/`apigen` 无漂移）与 Web 段（`pnpm test` 全部通过）整体退出 0（`== 全部通过`）。
- 变异验证：删掉 `describe["POST /api/admin/teams"]` 后 `go test -run TestToolsFollowTheKeysRights ./internal/mcp/...` 立即失败（`tool post_admin_teams is missing a Chinese summary in describe`，退出 1）；还原后通过（退出 0）。

## 设计偏差

无。

## 未完成 / 顺带发现 / 需要确认

- 仅本地完成并推送，尚未部署到正式站。

## 改动文件

- `docs/design-next.md`
- `server/internal/mcp/mcp.go`
- `server/internal/mcp/mcp_test.go`
- `handoff/STATUS.md`
- `handoff/rounds/339-mcp-refine/{request,report,review}.md`
