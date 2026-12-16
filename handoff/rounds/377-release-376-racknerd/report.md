# 第 377 轮发版报告：部署 377-8619b06 至 RackNerd 正式站、重载网关图标路由并发布新版「关于站点」

## 构建与升级快照

- **干净源码树镜像构建**：从 `8619b06` 归档构建 `linux/amd64` 生产镜像（GitHub Actions Run `49788237484`，临时分支已自动清理）：
  - `sjtu-ow-next-server:377-8619b06`：`sha256:321f43f9831b02f1230aeae3840cff19637c864d5d92addd79dd8e5ccb4e3cb6`
  - `sjtu-ow-next-web:377-8619b06`：`sha256:3999782318243fbe01dc448d88fa817beb8cd1030a228105ac138c543f08380c`
  - `images.tar.gz` SHA-256：`aa5434fd8c0ef8610bfc9398595db4d831700effb2d15178b59e7a8109dcf1da`
- **升级前快照备份**：保存在 RackNerd `/root/sjtu-ow-backups/release-377-before-upgrade-20261216-114345Z/`（权限 `0700`）：
  - `current-data-media.tar.gz`（停写后打包）：`7d68f17c5090e7a8853a5674bf28f14efac885b0f135fd3c79dbce9ab5df0696`
  - `rollback.compose.json`：`d961ca20c80a4c8647586c2ed6cb115cf0c1dd37c06a73eb7e61bf4a8cf53bd0`
  - `Caddyfile.bak`：`cc3d7d9b4c23cd4cfc33cafef392cfe0650a689e661ec3f2d00fd1c770a3d9c5`
  - `previous-images.txt`（`375-7b0ae63`）：`c41047106a9c014cdb0d00380958335d16b355df825bfb3e7d483c4418678944`

## 滚动升级与线上配置同步

1. **容器栈与网关更新**：
   - 更新宿主机 `/opt/syntrofic/sjtu-ow/deploy/error_pages/maintenance.html` 与 `/opt/syntrofic/sjtu-ow/deploy/Caddyfile`（`/favicon.ico` 与 `/apple-touch-icon.png` 改为 `302` 跳转至 `/assets/ow/crest-favicon.ico` 与 `/assets/ow/crest-apple-180.png`），经 `caddy validate` 校验通过后重启 `sjtu-ow-next-proxy-1`（因 `admin off` 关闭了管理端口）。
   - `web`、`server`、`worker` 平滑滚动升级至 `377-8619b06`（SQLite schema `45`），旧租约到期后新 `worker` 于 `2026-12-16T11:45:56Z` 稳定接管运行；磁盘可用约 `64.7 GiB`（`50%`）。
2. **线上「关于站点」（`/about/`）发布**：
   - 使用容器内管理密钥（`admin-api-key`）将线上 `/about/`（`id=2`）更新并发布至 `version=7`，标题更新为「关于站点」，正文包含「前后端架构」（配 Excalidraw 架构图 `/assets/ow/about/arch-fullstack.webp`）、「网络配备」（配 Excalidraw 网络分流架构图 `/assets/ow/about/arch-network.webp`）与陈述性语气的「站点功能」（含未修改版 HarmonyOS Sans 开源字体排印说明）。

## 线上全链路验收结果

- **数据库自检（`sjtuow reconcile`）**：`综合自检结果: [PASS]`、`PRAGMA integrity_check: [PASS]`、`PRAGMA foreign_key_check: [PASS]`，线上既有 2 篇已发布资讯与真实用户完整无损。
- **双域名六路径 `/healthz`**：`sjtu.ow-shanghaiuniversity.com` 与 `sjtu-ow.syntrofic.com` 分别经 RackNerd 源站、国内 NetLab 边缘节点与 Cloudflare for SaaS 边缘节点探测全部返回 `{"status":"ok",...}`（含 `worker_heartbeat.ok=true`）。
- **国内 NetLab 边缘链路无头 Chrome 实测**：
  - `https://sjtu.ow-shanghaiuniversity.com/favicon.ico` 返回 `HTTP/2 302 Location: /assets/ow/crest-favicon.ico`；`<head>` 首位图标为 `<link rel="icon" href="/assets/ow/crest-favicon.svg" type="image/svg+xml" sizes="any">`，全部 5 个 `/assets/ow/crest-*` 资源均返回 `200` 新校徽。
  - `https://sjtu.ow-shanghaiuniversity.com/about/` 正常渲染 `<h1>关于站点</h1>`、页脚与顶部切换栏「关于站点」及三个二级章节，两张 `2340px` 高分屏 Excalidraw WebP 架构图完整加载解码，零站点 CSP 或运行时报错，零敏感源站 IP / 端口暴露。
