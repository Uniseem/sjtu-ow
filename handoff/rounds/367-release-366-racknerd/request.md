# 367 构建 367-63ff55e 镜像并滚动升级至 Syntrofic RackNerd 正式站

## 背景

第 366 轮（提交 `63ff55e82dd2149ecc54aa10fc58a30b30304041`，CI Run `49751607235` 全绿）已完成冷缓存传递 `modulepreload` 优先级修复（消除 21MB 字体流阻塞导致的 `.c-nojs` 误报警）、首页视频 SSR 首屏自动播放、页头镜头景深对焦轮播及纯 GPU `transform: translate3d` 明暗动态战术背景。按用户当轮明确授权，直接打包第 367 轮生产镜像并部署至 Syntrofic RackNerd 正式站（`https://sjtu.ow-shanghaiuniversity.com` 与 `https://sjtu-ow.syntrofic.com`）。

## 本轮范围

### 做什么
1. **构建生产镜像**：从 `63ff55e` 干净 `git archive` 树在 GitHub Actions `ubuntu-latest` 构建 `sjtu-ow-next-server:367-63ff55e` 与 `sjtu-ow-next-web:367-63ff55e`（`linux/amd64`），探针校验二进制与前端构建产物（含 SSR 扩展清单与官方首页视频资产）后生成 `images.tar.gz` 与 `SHA256SUMS`，并在构建结束后立即删除临时分支。
2. **升级前完整快照备份与平滑滚动升级**：
   - 在 RackNerd 校验 SHA256 并预导入镜像；按序 `docker stop -t 30` 优雅停止 `sjtu-ow-next-worker-1` 与 `sjtu-ow-next-server-1`。
   - 快照 `sjtu-ow-next-data`、`sjtu-ow-next-media`、`rollback.compose.json` 与 `previous-images.txt`（`364-7c12120`）至 `/root/sjtu-ow-backups/release-367-before-upgrade-<UTC>/`。
   - 更新 `/opt/syntrofic/sjtu-ow/docker-compose.json` 镜像标签为 `367-63ff55e`，执行 `migrate` 并启动 `web`、`server`、`worker`，确认新 `worker` 接管租约并刷新心跳。
3. **公网双域名六路径与国内 NetLab 节点冷缓存实测**：
   - 核验双域名 × 三入口（RackNerd 源站、国内 NetLab `38.58.57.247`、海外 Cloudflare SaaS）共 6 条 HTTPS `/healthz` 路径及 `sjtuow reconcile`。
   - 通过强制指向国内分流节点 NetLab（`38.58.57.247`）的全新冷缓存无头 Chrome 访问 `https://sjtu.ow-shanghaiuniversity.com/`，实测验证水合在 `< 6s` 内完成、全程 `.c-nojs` 不出现、首页背部视频立即自动播放，并校验 `/news/` 景深拉焦与明亮 GPU 动态背景、`/teams/` 深色竞技场 GPU 动态背景及文章页吸顶目录与回到顶部按钮。
4. **同步三仓运维台账**：更新本站 `handoff/STATUS.md`、`machine-management` 与 `syntrofic/secret`。

### 明确不做什么
- 不在 RackNerd 上编译，不改动或覆盖线上 SQLite 真实数据，不做全局 `docker system prune`，不向任何仓库写入明文密钥。
