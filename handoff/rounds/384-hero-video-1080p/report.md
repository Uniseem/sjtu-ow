# 第 384 轮实现报告：首页首屏轮播视频与海报升级至原生 1080p 高清

## 改动摘要

- **1080p 高清重编码与海报提取**（`web/apps/site/public/assets/ow/videos/hero-01..04-1080p.{mp4,webp}`）：
  - `hero-01-1080p.mp4`：`1920×1080`，`4.52s`，`5468 kbps`，`2.9 MiB`；`hero-01-1080p.webp`：`1920×1080`，`107 KiB`
  - `hero-02-1080p.mp4`：`1920×1080`，`4.95s`，`5016 kbps`，`3.0 MiB`；`hero-02-1080p.webp`：`1920×1080`，`129 KiB`
  - `hero-03-1080p.mp4`：`1920×1080`，`4.55s`，`5253 kbps`，`2.9 MiB`；`hero-03-1080p.webp`：`1920×1080`，`192 KiB`
  - `hero-04-1080p.mp4`：`1920×1080`，`3.65s`，`5665 kbps`，`2.5 MiB`；`hero-04-1080p.webp`：`1920×1080`，`155 KiB`
- **缓存版本切换**：移除旧 720p `hero-01..04.{mp4,webp}`，更新 `web/packages/shared/src/pictures.ts` 中的 `HOME_HERO_VIDEOS` 指向 `-1080p` 文件名，确保 `/assets/*` 的 `immutable` 边缘/浏览器缓存立即刷新；同步更新 `THIRD_PARTY_NOTICES.md`。

## 验证结果

- `pnpm --filter @sjtu-ow/site test` 全绿（18 个测试文件 / 227 项测试通过，Tailwind + Vite Client + Vite SSR 构建通过）。
