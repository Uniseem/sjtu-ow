# 374 轮状态摘要归档

**374（2026-12-16，已随 375 部署）**：针对 373 线上实测发现的国内 NetLab 边缘与回访浏览器对无版本号 `/static/img/favicon.*` 的 24 小时缓存，在前后台 `<link rel="icon">` / `<link rel="apple-touch-icon">` 及 Caddy `/favicon.ico`、`/apple-touch-icon.png` 跳转地址上添加 `?v=374` 版本指纹并补齐 SSR `<head>` 单测断言，`pnpm test` 全绿。见 [374 报告](../rounds/374-favicon-cache-version/report.md)。
