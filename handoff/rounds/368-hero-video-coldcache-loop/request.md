# 368 消除国内冷缓存字体下载窗口内首页背景视频首段播完后的衔接停顿

## 背景

第 367 轮将 `367-63ff55e` 部署上线后，经国内分流节点 NetLab（`38.58.57.247`）无头 Chrome 冷缓存瀑布实测：首屏水合与首段背景视频 `hero-02.mp4` 起播已从 `>18s` 降至 `<4.2s`，但当 `hero-02.mp4`（时长 `4.92s`）播放至末尾触发 `ended` 准备切往第 2 段 `hero-01.mp4` 时，因 3 个中文字重 TTF（共约 12.6MB gzip，`VeryHigh` 优先级）尚在下载中且 `videoB` 此前仅声明 `preload="metadata"`，导致 `videoB.play()` 挂起等待字体队列排空，首页视频在 `t = 6.3s..16s` 期间短暂停在首段末帧。

## 本轮范围

### 做什么
1. 在 `@sjtu-ow/shared/pictures` 新增 `shouldReplayHeroClip(activeReadyState, standbyReadyState)`，并在 `CHeroVideoCarousel.vue` 的 `preloadStandby` / `advanceFrom` 中接入：
   - 备用槽挂载预热时将 `preload` 提升为 `"auto"`（保持浏览器 `Low` 媒体优先级，不抢占首屏 JS/CSS 与字体）。
   - 当前段播放结束时，若备用槽尚未缓冲至可连续解码（`readyState < 3`）而当前段已在内存缓冲完毕（`readyState >= 2`），立即从 `0s` 无缝重播当前段，直至备用槽缓冲完成（`readyState >= 3`）再平滑交叉淡入下一段，确保国内冷缓存访客从首屏起全程零停帧。
2. 补齐 `behaviour.test.ts` 单测与双向变异测试，紧接 369 轮部署至 RackNerd 并通过 NetLab 冷缓存 15s 连续播放实测验收。
