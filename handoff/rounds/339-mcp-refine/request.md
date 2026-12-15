# 339 MCP 工具精简与说明完善

## 背景

用户查看当前 MCP 体系后要求精简暴露工具并完善说明。此前 `/api/mcp` 将所有非 `/api/auth/`、`/api/admin/api-keys` 的路由全量导出，混入了前端 UI 辅助接口、已退役角色接口与运维备份测试接口，且大量工具缺少中文描述（甚至直接回退到内部限流注释），同时 2 MiB 请求体上限阻碍了经 MCP 上传较大图片。

## 本轮范围

**做什么**：
1. 更新 `docs/design-next.md` 记录 339 轮 MCP 精简与说明规范。
2. 优化 `server/internal/mcp/mcp.go`：
   - 精简 `defaultSkip`：剔除前端 UI 辅助接口、已退役角色管理接口、运维备份/测试接口及个人数据导出接口。
   - 为全部保留工具补全清晰中文说明（`describe`），停止回退展示内部限流备注 `rt.NoLimitStr`。
   - `initialize.instructions` 按个人密钥与管理密钥分流输出。
   - 放宽 `maxRequest` 至 `24 MiB`，支持经 MCP 上传 base64 图片。
3. 更新并扩充 `server/internal/mcp/mcp_test.go`：装配完整模块路由（`accounts`、`apikeys`、`content`、`media`、`tournaments`、`backoffice`、`mcp`），断言：
   - 噪声/退役路由均不出现在工具列表；
   - **每一个**暴露出的工具都有非空中文描述且不含内部限流备注；
   - 个人密钥与管理密钥的 `instructions` 正确分流，且管理密钥可见战队管理工具。

**明确不做什么**：
- 不改动现有 HTTP API 路由、权限门禁或前端页面代码。
- 不部署到正式站。

## 验收标准

- `cd server && gofmt / go vet / staticcheck / govulncheck / go test ./...` 全绿。
- 变异测试：从 `describe` 删掉一条现存工具说明，确认新单测立即变红，还原后恢复绿灯。
