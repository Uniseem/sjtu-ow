# 375 报告：构建 375-7b0ae63 镜像上线 RackNerd 并通过国内边缘全链路验收

## 做了什么

1. **生产镜像构建（GitHub Actions Run `49782715448`）**：
   - 从第 374 轮已通过 CI（Run `49782485150`）的干净源码提交 `7b0ae63` `git archive` 树构建 `linux/amd64` 镜像：
     - `sjtu-ow-next-server:375-7b0ae63`（`sha256:c203df9aa8e90de8def6752870107e7788330c678613e662578dc4290da0efd4`）
     - `sjtu-ow-next-web:375-7b0ae63`（`sha256:480c1ea2d63e0d702b2efa06c05c3e8745e976351dd91b93b375082855fb851e`）
   - `images.tar.gz` SHA-256：`be6134ce2164331aa466a893432728f2d31a7f45fba8a0fe0cf7564a12423cb8`，临时分支 `release-build/375-7b0ae63` 已自动删除。
2. **RackNerd 升级前完整快照备份与平滑滚动升级**：
   - 校验 SHA-256 并加载新镜像，按序 `docker stop -t 30` 停止 `worker` 与 `server`。
   - 将 `sjtu-ow-next-data`、`sjtu-ow-next-media`、`rollback.compose.json` 与 `previous-images.txt`（`373-787b88d`）完整快照至 `/root/sjtu-ow-backups/release-375-before-upgrade-20261216-111259Z/`（`current-data-media.tar.gz` SHA-256 `081eb338e14cc1020f05a0780d0008410c65306ad23b55cc497c7100d74cc385`）。
   - 更新 `/opt/syntrofic/sjtu-ow/docker-compose.json` 至 `375-7b0ae63`，确认 SQLite schema `45` 后拉起 `web`、`server`、`worker` 并清理临时目录。
3. **三仓运维台账同步**：
   - 同步更新 `machine-management`（`服务/sjtu-ow/README.md`、`变更记录.md`）与 `syntrofic/secret`（`services/sjtu-ow/README.md`、`servers/racknerd.md`、`push-log/2026-12-16-007.md`）。

## 验证结果

1. **双域名六路径 `/healthz`、`reconcile` 与 `worker` 租约**：
   - `sjtu.ow-shanghaiuniversity.com` 与 `sjtu-ow.syntrofic.com` 经 RackNerd 源站、国内 NetLab（`38.58.57.247`）、境外 Cloudflare for SaaS 共 6 条 HTTPS `/healthz` 全部返回 `200` `{"status":"ok"}`，`sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`），新 `worker` 正常接管租约并刷新心跳。
2. **国内 NetLab（`38.58.57.247`）无头 Chrome 全量交付物实测与截图核验**：
   - 线上首页与页脚 `BrandMark` 交大 × 守望先锋矢量校徽渲染清晰，`<link rel="icon" href="/static/img/favicon.svg?v=374">` 经国内 NetLab 拉取 `200` 且直接命中 `#1F4E9E / #F99E1A / #41454B` 新矢量校徽（无需清理共享边缘节点全局缓存）；
   - 线上首页主标题「上海交通大学 / 守望先锋社区」冰银钢蓝与暖阳熔金橙双层金属渐变及斜切辉光横条正常生效；
   - 线上页脚底部 `.c-footer__legal` 非官方与暴雪版权声明小字已移除，`/about/`「关于我们」页面已展示 HarmonyOS Sans 字体说明；
   - 既有真实用户（`#2 星河`）与两条暴雪官方资讯完整保留，`/api/members` 正常返回 `heroes: []` 字段。
