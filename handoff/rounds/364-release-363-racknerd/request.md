# 364 部署 363 轮正式镜像（`364-7c12120`）至 RackNerd 并完成公网双视口验收

## 背景

延续用户「所有东西自己决策，搞好了就发版部署，我睡觉去了，别来烦我」的授权，在第 363 轮（`7c121206583a95bcd37d921a56c288b30f92fcf1`）完成成员详情页游戏 ID（及公开联系方式）右侧一键复制按钮与文章阅读页下滑浮现「回到顶部」悬浮按钮并通过 CI（`49646027964`）后，本轮构建 `364-7c12120` `linux/amd64` 生产镜像，在 Syntrofic RackNerd 正式站完成升级前备份与平滑滚动更新，并在公网验收两项新交互及线上既有数据无损。

## 本轮范围

1. **远端构建并校验 `364-7c12120` 生产镜像**：在 GitHub Actions 临时构建分支基于 `7c121206583a95bcd37d921a56c288b30f92fcf1` 的 `git archive` 干净源码树构建 `sjtu-ow-next-{server,web}:364-7c12120`（`linux/amd64`），执行非 root 容器探针与 schema `44` 自检后在 RackNerd 校验 SHA-256 导入，立即删除远端与本地临时构建分支及临时包。
2. **RackNerd 升级前快照备份与平滑滚动发版**：备份 `sjtu-ow-next-data`、`sjtu-ow-next-media`、`docker-compose.json` 与 `362-46fe21f` 镜像 ID；按序优雅停止 `worker` 与 `server`，更新镜像标签至 `364-7c12120`，确认 `migrate`（schema `44`）并拉起容器（`proxy` 不中断）。
3. **公网双视口验收与三仓台账同步**：核验双域名×三路径 `/healthz`、`sjtuow reconcile`、既有真实用户 `#2 星河`（`/members/2/` 游戏 ID `星河#56731` 右侧复制按钮实测点击复制与吐司提示）及已发布暴雪官方资讯页（`/news/overwatch-season-6-chasing-shadows/` 与 `/terms/` 下滑浮现「回到顶部」按钮与点击平滑回顶），同步 `Uniseem/machine-management` 与 `syntrofic/secret`。
