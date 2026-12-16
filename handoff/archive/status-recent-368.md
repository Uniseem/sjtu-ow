# 368 最近轮次归档摘要

**368（2026-12-16，已随 369 部署）**：针对 367 轮国内 NetLab 冷缓存实测发现的「12.6MB 中文字重 TTF 下载窗口内第 2 段备用视频未缓冲完导致首段视频播完后短暂等待」细节，在 `@sjtu-ow/shared/pictures` 新增 `shouldReplayHeroClip` 并接入 `CHeroVideoCarousel.vue`：备用槽后台提升为 `preload="auto"`（保持 `Low` 媒体优先级不抢占首屏 JS/CSS），当前段结束时若备用槽 `readyState < 3` 而当前段已缓冲就绪（`readyState >= 2`），立即从 `0s` 无缝重播当前段直至备用槽缓冲完成再交叉淡入下一段。单测、双向变异与 Web 全套构建全部通过。见 [368 报告](../rounds/368-hero-video-coldcache-loop/report.md)。
