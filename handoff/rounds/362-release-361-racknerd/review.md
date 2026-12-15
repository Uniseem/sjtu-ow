# 362 自查复核（Review）

按 `AGENTS.md`、`docs/operations.md` 与 `handoff/REVIEW-GUIDE.md` 逐项复核：

1. **生产安全与零数据破坏**：
   - 未在 RackNerd 本机编译或执行 `docker build`；生产镜像由 GitHub Actions `49640869280` 从干净源码树构建并经 SHA-256 校验后导入，导入后立即删除 `/tmp/release-362`。
   - 升级前已完成数据卷、媒体卷、Compose 配置与上一版镜像 ID 的完整快照备份（`/root/sjtu-ow-backups/release-362-before-upgrade-20261215-203409Z/`）。
   - 严格按 `worker` → `server` 逐个 `stop -t 30` 优雅停止 SQLite 写进程后再执行 `migrate`（schema `43 -> 44`）；既有真实用户 `#2 星河` 及其头像、段位与两条已发布文章完整无损。
2. **安全与零明文**：
   - 管理密钥仅在内存中读取用于调用 `PATCH /api/admin/settings`，未写入任何脚本、日志、报告或提交记录；临时发布构建分支已删除。
3. **公网双线与浏览器实测**：
   - 双域名×三路径（RackNerd 源站、国内 NetLab、境外 Cloudflare for SaaS）共 6 条 `/healthz`、`sjtuow reconcile`、视频 HTTP `206` Range、`/sitemap.xml`、`/robots.txt` 与无头 Chrome 1440/390 公网实测全部通过（`ALL_LIVE_362_CHECKS_PASSED`）。

结论：**通过**。
