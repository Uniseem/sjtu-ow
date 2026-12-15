# 362 部署 361 轮正式镜像（`362-46fe21f`）至 RackNerd 并同步线上 SEO 站点描述

## 背景

用户在第 361 轮指令末尾明确要求：「仍然是所有东西自己决策，搞好了就发版部署，我睡觉去了，别来烦我。」
第 361 轮（`46fe21faf5638f6dc558ca5f645a0d0a030de2d5`）已完成战队独立「教练组」组别（迁移 `00044`）、34 张官方 `2400w` 高清栏目轮播、4 段官网 `720p` H.264 静音压缩视频首页自动轮换、游戏 ID 无需后缀与非必填框内提示、全站防卡顿与多浏览器性能优化及全面 SEO 增强。本轮构建 `362-46fe21f` `linux/amd64` 生产镜像，在 RackNerd 正式站先备份后平滑滚动升级至 schema `44`（完整保留线上已有真实用户、头像与已发布文章），并同步更新线上 `site_settings.site_description` SEO 描述与三仓台账。

## 本轮范围

### 做什么
1. **远端构建并校验 `362-46fe21f` `linux/amd64` 生产镜像**：在 GitHub Actions 临时分支基于 `46fe21faf5638f6dc558ca5f645a0d0a030de2d5` 的 `git archive` 干净源码树构建 `server` 与 `web` 镜像，完成非 root 资产与视频/横幅文件校验、schema `44` `migrate`、`bootstrap`、`reconcile` 探针后在 RackNerd 下载校验并立即删除临时分支。
2. **RackNerd 升级前备份与平滑滚动发版（schema `43 -> 44`）**：
   - 备份现行 `sjtu-ow-next-data`、`sjtu-ow-next-media`、`docker-compose.json` 与 `360-966a68d` 镜像 ID。
   - 加载 `362-46fe21f` 镜像并清理临时包，逐个优雅停止 `worker` 与 `server`，执行 `migrate` 升级至 schema `44`，拉起新容器并确认既有真实用户（`#2 星河`）与两条已发布暴雪官方资讯完整无损。
3. **同步线上 `site_settings` SEO 描述与公网全链路验收**：
   - 通过管理密钥更新线上 `site_settings.site_description` 为覆盖交大、上海交大、上海交通大学、守望先锋、SJTU-OW 的完整 SEO 简介。
   - 核验双域名三路径 `/healthz`、`sjtuow reconcile`、`/sitemap.xml`、`/robots.txt`，并用无头 Chrome 在 `1440×900` 与 `390×844` 下验收线上首页官网视频自动播放与轮换、四大栏目 10 图 `2400w` 按需轮播、战队页「教练组」组别切换、全站零 CPU 重绘动画及 SEO JSON-LD。
   - 同步更新 `sjtu-ow`、`Uniseem/machine-management` 与 `syntrofic/secret`。

### 明确不做什么
- 不清空、不覆盖线上 SQLite 数据库或媒体卷。
- 不在任何输出、文件或提交中回显明文密钥。
