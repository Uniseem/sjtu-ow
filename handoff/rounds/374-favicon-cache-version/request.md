# 374：为站点与后台图标链接补齐版本指纹 `?v=374` 穿透边缘与浏览器缓存

## 问题背景

第 373 轮上线 `373-787b88d` 后经国内 NetLab（`38.58.57.247`）线上实测发现：虽然 RackNerd 源站 `/static/img/favicon.svg`、`favicon.ico`、`apple-touch-icon.png` 及页面内带哈希的 `/assets/brand-crest-B_tTmP7d.svg` 均已更新为交大 × 守望先锋融合矢量校徽，但国内反向代理边缘与回访浏览器对无查询参数的 `/static/img/favicon.*` 仍持有 `public, max-age=86400`（24 小时）缓存。

按 `AGENTS.md`「关联缺陷及阻塞验收的已有问题一并修复，不逐项询问」与「不做全局清理」原则，在前后台 HTML `<head>` 图标链接及 Caddy `/favicon.ico`、`/apple-touch-icon.png` 跳转地址上添加应用层版本指纹 `?v=374`，确保国内外所有访客标签页图标即时刷新。
