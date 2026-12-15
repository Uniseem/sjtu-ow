# 338 复核结果

## 结论

自查通过。

## 验证记录

1. Go 全套静态检查（`gofmt`、`go vet`、`staticcheck`、`govulncheck`）与全部 15 个包单元测试通过。
2. `sjtuow apigen` 生成的前端契约与 `docs/api-reference.md` 无手改漂移。
3. Web 全套 `pnpm test`（`vue-tsc`、205 条 site 单测、根与 admin 测试、SSR 客户端/服务端构建及包体预算）通过。
4. macOS Chrome 真实浏览器验收 `browser-check.mjs` 输出 `BROWSER-CHECK-OK`。
5. 两处变异测试（隐藏战队过滤、自定义头像优先级）均精准触发单测失败并在还原后恢复通过。

## 发现的问题

- **必须修**：无。
- **建议修**：无。

## 判断里最没把握的

- 真实用户若先被加入战队、之后被停用账号，且队员条目上未填写自定义 `name`，公开接口会跳过该条目以避免暴露已停用账号；若队员条目上填了自定义 `name`，则会退化为无 `user_id` 链接的展示条目。该边界与成员墙停用隐藏规则一致。

## 文档更新

- `docs/design-next.md`：追加「战队数据化与管理密钥维护（338）」。
- `docs/api-reference.md`：`sjtuow apigen` 自动更新。
- `handoff/STATUS.md`：更新头部轮次与摘要。
