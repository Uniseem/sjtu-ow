# 364 自查复核（Review）

按 `AGENTS.md`、`docs/operations.md` 与 `handoff/REVIEW-GUIDE.md` 逐项复核：

1. **生产安全与零数据破坏**：
   - 未在 RackNerd 本机执行任何编译或 `docker build`；镜像由 GitHub Actions `49647010279` 从干净 `git archive` 树构建并经 SHA-256 校验后导入，导入后立即删除临时文件与远端临时分支。
   - 升级前按序 `stop -t 30` 优雅停止 `worker` 与 `server` 并建立完整快照 `/root/sjtu-ow-backups/release-364-before-upgrade-20261215-210805Z/`；线上既有真实用户 `#2 星河` 及其自定义头像、段位、游戏 ID 与两条已发布暴雪官方资讯完整无损。
   - 已等待旧 worker 120 秒租约自然过期并确认新 `sjtu-ow-next-worker-1`（`364-7c12120`）接管运行、心跳正常。
2. **公网双线与真实交互验收**：
   - 双域名×三路径 6 条 `/healthz`、`sjtuow reconcile` 及公网无头 Chrome `1440×900` / `390×844` 真实点击复制 `星河#56731` 与文章页下滑回到顶部实测全部通过（`ALL_LIVE_364_CHECKS_PASSED`）。

结论：**通过**。
