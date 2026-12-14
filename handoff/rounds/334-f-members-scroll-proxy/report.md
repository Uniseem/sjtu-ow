# 334 实现报告

## 结论

完成。自查通过，未部署（正式站仍为 332-f65a563；本轮含 Go 改动，上线需用户授权）。

## 逐条结果

1. **「请求体是空的」**：在本地预览 3000 端口的个人资料页取消任一位置即复现（PATCH 400「请求体是空的」）。根因是独立运行的 SSR 转发 `/api/*` 时没带请求体。新增 `web/apps/site/forward-api.ts`：缓存请求体后连同请求头（去掉逐跳头）转给 Go，响应同样去掉逐跳头与编码头、重算长度，多个 `Set-Cookie` 分别保留；`server.ts` 改为调用它（也让 `server.ts` 守住 300 行上限）。新增 `src/forward-api.test.ts`（假 Go 回显：PATCH 带体、GET 无体、两个 Cookie）。**正式站不受影响**：那里由 Caddy 直接把 `/api/*` 交给 Go。
2. **成员页筛选条**：`Members.vue` 删除筛选条与相关代码，`section-loaders.ts` 不再把 `?role=` 传给接口，删除 `memberFilter`；「全部成员」改为 `<ul>`。测试改为断言没有筛选条、旧 `?role=` 链接显示分组和全部成员。
3. **随机顺序**：Go `ShowcaseMembers` 在缓存结果之后对 `Members` 的副本做 `math/rand/v2` 打乱，缓存里的原数组不动；分组顺序不变。新增 `TestShowcaseMembersComeInRandomOrder`（25 次请求同一批 8 人、至少两种顺序）。接口与生成物无变化。
4. **回到顶端**：`router.ts` 新增 `scrollFor` 并在浏览器端设为 `scrollBehavior`：有保存位置（前进/后退）就恢复，有锚点滚到锚点并让开 96px，其余回到顶端。`routes.test.ts` 新增测试。
5. `docs/design-next.md` 新增「成员页与页面跳转（334）」。

## 验收输出

本机运行，Node v22.24.0，Go 1.26.12。

- `cd web && pnpm test`：退出码 0。站点 `Tests 204 passed (204)`；`首页壳 gzip：HTML 2847 + CSS 26069 + JS 68374 = 97290 字节`；根 `Tests 24 passed (24)`；后台 `Tests 9 passed (9)`。
- Go：`gofmt -l .` 空、`go vet`、`staticcheck` 通过、`go test -count=1 ./...` 15 个包 ok；`apigen` 重跑无差异。
- 变异（均已还原）：转发不带体 → 转发测试失败；去掉 `scrollBehavior` → 路由测试失败；去掉打乱 → Go 测试报「25 requests all came in one order」。
- 浏览器实测（3000 端口，成员会话）：个人资料两次位置切换 PATCH 均 200、状态「已保存」、无 4xx；成员页无筛选条，连开 3 次得到 3 种顺序；成员页滚到 1200 点进成员主页 `scrollY=0`，后退回到 1200；新闻列表滚动后点进文章 `scrollY=0`；顶栏从滚动的文章页去「战队」`scrollY=0`。
- `impeccable detect --json --changed`：`[]`；`/members/`、`/members/1/` 两档视口 0 条。

## 说明

- 本地预览现在 3000 端口也能保存；后台 SPA 仍只在 `3001`（模拟 Caddy 的本地转发）可用。

## 改动文件

- `web/apps/site/forward-api.ts`（新增）、`web/apps/site/server.ts`、`web/apps/site/src/{router,section-loaders,member-domain}.ts`、`web/apps/site/src/pages/Members.vue`
- `web/apps/site/src/{forward-api,routes,member-showcase}.test.ts`
- `server/internal/accounts/{accounts.go,profile_test.go}`
- `docs/design-next.md`、`handoff/rounds/334-f-members-scroll-proxy/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-331.md`
