# 374 自查记录（review）

- [x] `server.ts` 的 `staticImgPath` 使用 `new URL(url, ...).pathname`，完全兼容 `?v=374` 查询参数并继续命中内存静态缓存与 ETag。
- [x] Caddy `file_server` 同样按 `path` 映射磁盘文件而将完整 URI（含 `?v=374`）作为下游边缘与浏览器缓存键，无需触碰共享边缘节点全局缓存即可即时刷新全网标签页图标。
- [x] `pnpm test` 全绿，立即双推并由第 375 轮滚动更新 RackNerd。
