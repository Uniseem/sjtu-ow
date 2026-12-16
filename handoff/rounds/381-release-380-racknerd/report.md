# 第 381 轮发版报告：部署 381-0d04933 至 RackNerd 正式站并实测全站沉重缓动滚轮

## 构建与升级快照

- **干净源码树镜像构建**：从 `0d04933` 归档构建 `linux/amd64` 生产镜像（GitHub Actions Run `49800995177`，临时分支已自动清理）：
  - `sjtu-ow-next-server:381-0d04933`：`sha256:f095ee5630daf39ab4592d8f521214c21656614fad27d898de215aa0a4e4f05c`
  - `sjtu-ow-next-web:381-0d04933`：`sha256:d818983df6e62bba97dd715ca2b855311fae491ddebecb3656a8787f6ae1c124`
  - `images.tar.gz` SHA-256：`cf85e4aa3770d6af4f882c44f1539decbd81f96c57b012ae7c77448acd4c75de`
- **升级前快照备份**：保存在 RackNerd `/root/sjtu-ow-backups/release-381-before-upgrade-20261216-125441Z/`（权限 `0700`）：
  - `current-data-media.tar.gz`（停写后打包）：`3aabb05546b04c197c3d3d5810dbc83eb2411b84f4ec715c17725acb5a64bc3b`
  - `rollback.compose.json`：`fbc017777c1ad78b16f81a17a87687feac766dab7476bda19c9d9aa5ca854aa1`
  - `previous-images.txt`（`379-88b375b`）：`6fb0dd8efb37658d73d4a357cc9a11369062a774e66f9d9017e72b64874cb7cd`

## 滚动升级与线上验收

- **服务与租约接管**：`web`、`server`、`worker` 平滑滚动升级至 `381-0d04933`（SQLite schema `45`）；`sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`）；`120s` 旧租约过期后新 `worker` 于 `2026-12-16T12:57:17Z` 稳定接管；双域名六路径 `/healthz` 全部返回 `{"status":"ok",...}`；磁盘可用约 `63.9 GiB`（`50%`）。
- **双路线上无头 Chrome 实测（`verify-live-381.mjs`）**：
  - **国内 NetLab 边缘（`38.58.57.247` 直连）**：`<html class="ow-smooth-wheel">` 已激活，鼠标滚轮实测呈平滑重质指数上升曲线（`9 -> 18 -> 27 -> 35 -> 42 -> 58 ... -> 316`），首页启动前 `3s` 零备用视频 `hero-01.mp4` 抢跑，零站点 CSP/JS 报错。
  - **境外 Cloudflare for SaaS（`198.18.8.60` 直连）**：首页 `DOMContentLoaded: 690ms`、整页 `load: 929ms`，滚轮同样呈现 `9 -> 18 -> 27 -> 35 -> 42 -> 49 ... -> 316` 沉重缓动轨迹，零 CSP/JS 报错。
