# 366 自查记录（review）

## 范围与合规核查
- [x] **冷缓存 `.c-nojs` 报警与水合阻塞根治**：`expandSSRManifest` 将 `?vue&...` 子键与客户端静态 `imports` 传递闭包在启动时合并，`<head>` 中所有 `modulepreload` 均位于 `<link rel="stylesheet">` 之前，避免 21MB TTF 字体流抢占单条 HTTP/2 连接阻塞 JS 水合。
- [x] **字体合规**：未裁剪、未转码、未删减 7 字重原始 HarmonyOS Sans `.ttf` 文件（严格遵守 330/331 许可证与设计约束）。
- [x] **首页背部视频首屏自动播放**：SSR 直出 `is-active`（`opacity: 1`）首段 `<video autoplay muted playsinline preload="auto">` + 同源首帧 `poster`，双槽解码后平滑交叉淡入，含省电模式首次交互解锁与看门狗兜底轮换。
- [x] **页头景深对焦与纯 GPU 动态背景**：恢复 `CStageCarousel` 首帧呼吸对焦与切换时的 `blur(16px) -> blur(0) -> filter: none` 镜头拉焦，明暗页面背景全部使用 `inset: -360px` 合成层 `transform: translate3d(±360px, ∓360px, 0)` 与 `c-arena-drift` 驱动，零主线程 `background-position` 软件重绘；文章页 `.c-toc--side` `position: sticky` 吸顶实测不受 `.c-curtain` `overflow: clip` 影响。
- [x] **门禁与测试**：`web/apps/site/server.ts` 276 行（`<= 300` 行），严格 CSP 字符串与零内联样式保持不变，`pnpm test` 全量 219 项单测与生产构建、3 组双向变异测试、无头 Chrome 1440/390 E2E 与截图目视核验全部通过。

## 结论
自查通过，可立即提交双推并进入第 367 轮打包上线 RackNerd 正式站。
