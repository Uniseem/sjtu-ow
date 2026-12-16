# 369 构建 369-943f1ec 镜像并滚动升级至 Syntrofic RackNerd 正式站

## 背景

第 368 轮（提交 `943f1ec99a4d13968f7212ed92bf1257a7579020`，CI Run `49754637515` 全绿）已补齐国内冷缓存中文字重 TTF 下载窗口内首页背景视频备用槽未缓冲完时的当前段无缝重播保护（`shouldReplayHeroClip` + `preload="auto"`），消除首段视频播完后等待备用视频的衔接停顿。按用户当轮明确授权，直接打包 `369-943f1ec` 镜像并平滑部署至 Syntrofic RackNerd 正式站，完成国内 NetLab 冷缓存全链路连续播放与视觉验收，并同步三仓台账。

## 本轮范围

1. 在 GitHub Actions 从 `943f1ec` 干净源码树构建 `sjtu-ow-next-{server,web}:369-943f1ec`（`linux/amd64`），探针校验后立即删除临时分支。
2. 在 RackNerd 建立升级前快照备份（含 `current-data-media.tar.gz`、`rollback.compose.json`、`previous-images.txt` `367-63ff55e`）后平滑滚动升级容器，确认新 `worker` 租约接管与双域名六路径 `/healthz`、`reconcile` 全绿。
3. 使用全新冷缓存无头 Chrome 经国内 NetLab（`38.58.57.247`）实测：首屏水合 `<6s`、全程无 `.c-nojs` 警告条、首页视频自动播放且跨越首段 `4.92s` 边界连续 `7s` 采样 `0` 停帧、`/news/` 页头景深拉焦与明亮 GPU 动态背景、`/teams/` `#0d1322` 深色竞技场 GPU 动态背景及文章页回到顶部与手机端零溢出。
4. 同步本站 `handoff/STATUS.md`、`machine-management` 与 `syntrofic/secret`。
