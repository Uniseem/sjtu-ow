# 367 报告：构建 367-63ff55e 镜像并滚动升级至 Syntrofic RackNerd 正式站

## 做了什么

1. **干净源码树生产镜像构建（GitHub Actions Run `49752280624`）**：
   - 从第 366 轮已通过 CI（Run `49751607235`）的提交 `63ff55e82dd2149ecc54aa10fc58a30b30304041` 经 `git archive` 在 GitHub Actions `ubuntu-latest` 构建 `linux/amd64` 镜像：
     - `sjtu-ow-next-server:367-63ff55e`（`sha256:334325be5f8fbe0cd0266f6ac68710c1de6fc077b74e3579f370a2f892b84a77`）
     - `sjtu-ow-next-web:367-63ff55e`（`sha256:98dc52484ddb6290901421763c7c25a3fd0b11407cf7753f2c59a96b89096e0d`）
   - `images.tar.gz` SHA-256：`b162df08a4e27a7cee1fc11e280b1bb74f4d31a6da75127402232b49bfb4df92`，构建完成后临时分支 `release-build/367-63ff55e` 已立即删除。
2. **RackNerd 升级前完整快照备份与滚动升级**：
   - 在 RackNerd 校验 SHA-256 并预加载新镜像，按序 `docker stop -t 30` 优雅停止 `sjtu-ow-next-worker-1` 与 `sjtu-ow-next-server-1`。
   - 将 `sjtu-ow-next-data`、`sjtu-ow-next-media`、`rollback.compose.json` 与 `previous-images.txt`（`364-7c12120`）完整快照至 `/root/sjtu-ow-backups/release-367-before-upgrade-20261216-082329Z/`（`current-data-media.tar.gz` SHA-256 `39dd7484d6d4608f8e0f69b2db07c8a4f123313ac9286446271c3b8e64efbde7`）。
   - 更新 `/opt/syntrofic/sjtu-ow/docker-compose.json` 至 `367-63ff55e`，确认 SQLite schema `44` 后启动 `web`、`server`、`worker` 并清理 `/tmp/release-367`；新 `worker` 在旧租约到期后正常接管并持续刷新心跳。

## 验证结果与线上冷缓存深挖发现

1. **双域名六路径 `/healthz` 与 `reconcile`**：
   - `sjtu.ow-shanghaiuniversity.com` 与 `sjtu-ow.syntrofic.com` 经 RackNerd 源站（`104.223.113.108`）、国内 NetLab（`38.58.57.247`）、境外 Cloudflare for SaaS（`198.18.8.60`）共 6 条 HTTPS `/healthz` 全部返回 `200` `{"status":"ok"}`（四项全绿）。
   - `sjtuow reconcile` 三项 `[PASS]`（`articles_published: 2`），宿主机根分区可用约 `66.1 GiB`（已用 `48%`）。
2. **国内 NetLab（`38.58.57.247`）真实冷缓存瀑布实测**：
   - 线上 `/` SSR HTML 已在 `<link rel="stylesheet">` 前输出全部 `7` 条传递 `modulepreload` 与直出 `<video autoplay>`；全新冷缓存无头 Chrome 经 NetLab 访问时，全部 7 个首屏 JS 模块与首段视频 `hero-02.mp4`（`895KB`）均在 3 个中文字重 TTF（合计 ~12.6MB gzip）启动前拉取完毕，`jsReady` 从此前 `>18s` 降至 **`1.9s–4.2s`**，首段视频在 **`1.6s–3.9s`** 即开始自动播放，且样式加载后全程 `.c-nojs` 处于隐藏状态。
   - **追加发现（紧接第 368/369 轮一并打磨闭环）**：在 NetLab 冷缓存首次访问期间，首段 `hero-02.mp4`（时长 `4.92s`）播放至末尾（约 `t = 6.3s`）触发 `ended` 切往第 2 段 `hero-01.mp4` 时，因 `hero-01.mp4`（`Low` 优先级）仍排在 `12.6MB` `VeryHigh` 优先级的 `HarmonyOS_SansSC_*.ttf` 队列之后尚未缓冲出帧（`readyState === 0`），`videoB.play()` 处于挂起等待，导致画面在 `t = 6.3s..16s` 字体下完前短暂停在首段末帧。下一轮（368）立即在 `CHeroVideoCarousel.vue` 增加「备用槽 `readyState < 3` 时无缝重播当前已缓冲视频直至备用槽就绪」保护并随 369 轮平滑上线。
