# 376 轮状态摘要归档

**376（2026-12-16，已随 377 部署）**：将 `/about/` 页面标题与全站导航统一改为「关于站点」，按「前后端架构」「网络配备」「站点功能」三节重写默认正文（保留 HarmonyOS Sans 开源字体说明且不暴露源站直连 IP 与运维端口），绘制并内嵌两张高分屏 Excalidraw 手绘风格架构图（`/assets/ow/about/arch-fullstack.{webp,excalidraw}`、`arch-network.{webp,excalidraw}`）；同时启用全新 `/assets/ow/crest-*` 标签页图标路径族（`crest-favicon.svg` `sizes="any"` 置首）并将 Caddy `/favicon.ico`、`/apple-touch-icon.png` 改为 `302` 跳转至新路径，彻底避开回访浏览器与边缘节点对旧 `/static/img/favicon.*` 的残留缓存。Go 与前端全量单测、双向变异及无头 Chrome 视觉 E2E 全绿。见 [376 报告](../rounds/376-about-site-excalidraw-and-favicon/report.md)。
