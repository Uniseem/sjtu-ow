# 373 报告：构建 373-787b88d 镜像并滚动升级至 Syntrofic RackNerd 正式站

## 做了什么

1. **生产镜像构建（GitHub Actions Run `49780497033`）**：
   - 从第 372 轮已通过 CI（Run `49780107606`）的干净源码提交 `787b88dd1aec1f6cb8471d7a738cffd8a0a986fd` `git archive` 树构建 `linux/amd64` 镜像：
     - `sjtu-ow-next-server:373-787b88d`（`sha256:d08efae87d8f872e17b7bdfdddcb204fd1d205531e16e4e42e32b583993b56b0`）
     - `sjtu-ow-next-web:373-787b88d`（`sha256:bd7f3072f9a284ff1e3aec6657db8c46ae51fc51d1935ccebe7c0dfd6494e270`）
   - `images.tar.gz` SHA-256：`029fa02b97306bf55d873df1f0ef1462352514efd09ab3f0e5f15da138170acd`，临时分支 `release-build/373-787b88d` 已自动清理。
2. **RackNerd 升级前完整快照备份、SQLite `00045` 迁移、维护页同步与「关于我们」发布**：
   - 校验 SHA-256 并加载新镜像，按序 `docker stop -t 30` 停止 `sjtu-ow-next-worker-1` 与 `sjtu-ow-next-server-1`。
   - 将 `sjtu-ow-next-data`、`sjtu-ow-next-media`、`rollback.compose.json`、`maintenance.html.bak` 与 `previous-images.txt`（`371-1f09319`）完整快照至 `/root/sjtu-ow-backups/release-373-before-upgrade-20261216-110056Z/`（`current-data-media.tar.gz` SHA-256 `9bd284520c00b22df1533378a9911dc9beb92a41b9e1052ef953497c98bbf6e7`）。
   - 同步更新宿主机 `/opt/syntrofic/sjtu-ow/deploy/error_pages/maintenance.html`（新徽标 + 移除底部小字），执行 `migrate` 将 SQLite 平滑迁移至 schema `45`（`00045_user_heroes`），拉起 `web`、`server`、`worker`，并通过本机管理密钥将线上 `/about/`「关于我们」页面更新发布至 version `5`（新增 HarmonyOS Sans 字体说明并精简声明）。

## 验证结果与线上边缘缓存发现

1. **双域名六路径 `/healthz`、`reconcile` 与 `worker` 租约接管**：
   - `sjtu.ow-shanghaiuniversity.com` 与 `sjtu-ow.syntrofic.com` 经 RackNerd 源站、国内 NetLab（`38.58.57.247`）、境外 Cloudflare for SaaS 共 6 条 HTTPS `/healthz` 全部返回 `200` `{"status":"ok"}`，`sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`），新 `worker` 于 `2026-12-16T11:03:35Z` 正常接管租约并刷新心跳。
2. **国内 NetLab 无头 Chrome 巡检与静态图标边缘缓存发现**：
   - 线上首页顶栏/页脚 `BrandMark`（带哈希的 `/assets/brand-crest-B_tTmP7d.svg`）、首页主标题双层金属渐变、无底部免责小字页脚、`/about/` HarmonyOS Sans 字体说明以及 `/api/members` 既有真实成员 `heroes: []` 字段均已生效。
   - 同时实测发现：RackNerd 源站 `/static/img/favicon.svg` 已更新为新矢量校徽，但国内 NetLab 边缘节点对无版本号的 `/static/img/favicon.*` 仍持有 `max-age=86400` 的旧缓存（且回访浏览器也会缓存旧无参数图标 URL），携带 `?v=...` 查询参数即可立即穿透边缘与浏览器缓存命中新图标；将在紧随的第 374/375 轮为 `<link rel="icon">` 加上版本指纹 `?v=374` 并完成收口上线。
