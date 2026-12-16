# 368 报告：消除国内冷缓存字体下载窗口内首页背景视频首段播完后的衔接停顿

## 做了什么

1. **冷缓存备用视频未缓冲完时的当前段无缝循环重播**：
   - [pictures.ts](web/packages/shared/src/pictures.ts)：新增纯函数 `shouldReplayHeroClip(activeReadyState, standbyReadyState)`，当当前播放槽已解码可播（`readyState >= 2`）而备用槽仍排在大体积中文字体队列后尚未缓冲出连续帧（`readyState < 3`）时返回 `true`。
   - [CHeroVideoCarousel.vue](web/packages/ui/src/CHeroVideoCarousel.vue)：
     - `preloadStandby` 在挂载并指向下一段视频后将备用 `<video>` 的 `preload` 提升为 `"auto"`（浏览器仍按 `Low` 媒体优先级排在首屏 JS/CSS 与字体后后台拉流）。
     - `advanceFrom` 在当前段触发 `ended` 或看门狗到期时，若 `shouldReplayHeroClip` 为 `true`，不挂起等待备用槽 `play()`，而是立即将当前已完整缓冲在内存中的视频归零（`currentTime = 0`）无缝重播，待备用槽完成缓冲（`readyState >= 3`）后在下一章节边界平滑交叉淡入第 2–4 段视频，彻底消除国内冷缓存首次访问约 `t = 6.3s..16s` 的末帧停顿。
2. **测试与双向变异验证**：
   - [behaviour.test.ts](web/apps/site/src/behaviour.test.ts)：新增 `shouldReplayHeroClip` 边界单测（覆盖 `(4, 0) -> true`、`(2, 2) -> true`、`(4, 3) -> false`、`(4, 4) -> false`、`(0, 0) -> false`）。
   - 双向变异测试：将 `standbyReadyState < 3` 变异为 `< 0` 后单测立即失败（退出码 `1`），恢复后全绿（`0`）。
   - `cd web && pnpm test` 全量 220 项单测与 SSR/CSR/管理端生产构建全部通过。
