# 第 384 轮任务说明：首页首屏轮播视频与海报升级至原生 1080p 高清

## 任务目标

1. 从《守望先锋》官网主视觉原片（`F2P_Trailer_bug.mp4`，`1920×1080` 30fps 20.5 Mbps）按原有 4 个章节精确切分并重编码为原生 `1920×1080` H.264 High Profile（~5.0–5.6 Mbps、`faststart`、静音无音轨，单段 2.5–3.0 MiB）与 `1920×1080` WebP 首帧海报（107–192 KiB）。
2. 文件名改为 `hero-01..04-1080p.{mp4,webp}`，配合 `/assets/*` 一年 `immutable` 缓存策略彻底绕开旧 720p 缓存；更新 `web/packages/shared/src/pictures.ts` 与 `THIRD_PARTY_NOTICES.md`。
3. 通过全量前端单测与构建后提交推送，并滚升 `web` 镜像至 RackNerd 正式站。
