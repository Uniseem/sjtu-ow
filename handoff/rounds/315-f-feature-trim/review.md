# 315 复核结果

## 结论

自查通过。

## 验证记录

1. 复跑 Go 全量 `go test ./...`、`go vet ./...`、`staticcheck ./...` 与 `sjtuow apigen`，退出 `0`，确认已删除包与路由无残留引用，且现有 SQLite 迁移历史未做任何破坏性修改。
2. 复跑 `cd web && pnpm test`（`vue-tsc --noEmit` + `site` 201/201 + 根 Vitest 19/19 + `admin` 全绿 + SSR/客户端构建 + `budget.mjs`），退出 `0`。
3. 复跑前台 `browser-check.mjs`（`BROWSER-CHECK-OK`）与后台 `browser-check.mjs`（`33/33 ADMIN-BROWSER-CHECK-OK STUB-API`），退出 `0`。
4. 执行 3 项变异测试（`SiteHeader` 搜索框、`Profile` 游戏 ID 列表、`router` `/_styleguide/*` 404 拦截），M2 实际抓出了 `personal.test.ts` 误匹配 `ow-state` JSON 的弱断言缺陷，修正为 `<main>` DOM 断言后 3/3 全部抓红并还原。
5. 以 `NODE_ENV=production STRICT_CSP=1` 启动生产 SSR 服务并截取 4 张关键视图（首页暗色、个人资料桌面浅色/375px 暗色、我的报名与账号暗色），实图目视核对无横向溢出、无内联样式、无控制台错误。

## 发现的问题

- **必须修（已修）**：
  - `/_styleguide/` 移除原路由后落入普通页 `/:slug/` 兜底路由，已在 `router.ts` 显式配置 `/_styleguide/:pathMatch(.*)*` 返回 404。
  - `personal.test.ts` 原对整页 HTML 做字符串包含断言会被 `<script id="ow-state">` 掩盖，已收紧为 `<main>` 内 DOM 断言并通过变异测试验证。
- **建议修**：无。

## 判断里最没把握的

- 后台 `browser-check.mjs` 使用本地 stub API 验证，真实 Go 后端与后台 SPA 联调流程在部署后建议按常规冒烟复核一次。

## 文档更新

- 更新 `docs/design-next.md`（315 变更记录）。
- 自动生成更新 `docs/api-reference.md` 与 `web/packages/api/src/gen/`。
- 归档 312 至 `handoff/archive/status-recent-312.md` 并更新 `handoff/STATUS.md`。
