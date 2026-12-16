# 374 报告：为前后台图标链接补充 `?v=374` 版本指纹穿透 24h 边缘与浏览器缓存

## 做了什么

1. 更新 `web/apps/site/src/main.ts` 与 `web/apps/admin/index.html` 的 `<link rel="icon">` / `<link rel="apple-touch-icon">` 为 `/static/img/favicon.ico?v=374`、`/static/img/favicon.svg?v=374`、`/static/img/apple-touch-icon.png?v=374`。
2. 更新 `deploy/Caddyfile.new` 中 `/favicon.ico` 与 `/apple-touch-icon.png` 的跳转为 `302` 至 `?v=374`（避免浏览器永久锁死 `301` 旧重定向）。
3. 在 `web/apps/site/src/shell.test.ts` 新增 SSR `<head>` 图标版本指纹断言。

## 验证结果

- `cd web && pnpm test`（含 `vue-tsc`、`@sjtu-ow/site`、`@sjtu-ow/admin` 全量单测与构建）全部通过。
