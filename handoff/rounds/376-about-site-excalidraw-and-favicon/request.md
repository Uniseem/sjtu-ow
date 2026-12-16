# 第 376 轮任务说明：「关于站点」三节重构（含两张 Excalidraw 架构图）与浏览器标签页图标彻底换新

## 用户需求

2026-12-16 用户要求：

1. 重写 `/about/` 页面为 `# 关于站点`，包含三个二级章节：
   - `## 前后端架构`：简要说明，不用太繁杂，配一张 Excalidraw 画的架构图；
   - `## 网络配备`：说明部署位置、国内外分流架构及 DNS 分流解析，配一张 Excalidraw 画的架构图；
   - `## 站点功能`：陈述性语气说明（同时保留前轮迁入的 HarmonyOS Sans 开源字体说明）。
2. 修复浏览器标签页图标（用户截图显示 Chrome 标签页 `首页 · 上海交通大学...` 仍显示旧红底白折线图标）。

## 根因与方案

1. **标签页图标残留旧缓存根因与根治**：
   - 浏览器对裸 `/favicon.ico` 的历史 `301 -> /static/img/favicon.ico` 跳转、边缘节点对裸 `/static/img/favicon.*` 的 24h 缓存，以及 `<head>` 中 `favicon.ico` 排在无 `sizes="any"` 的 SVG 之前，会导致回访浏览器命中旧红底折线图标。
   - 在 `web/apps/site/public/assets/ow/` 下生成全新路径族：`crest-favicon.svg`、`crest-icon-64.png`、`crest-icon-32.png`、`crest-favicon.ico`（16/32/48 多尺寸）、`crest-apple-180.png`；前台 `main.ts`、后台 `index.html`、前后端错误页 `error-page.ts`/`api.go`、维护页 `maintenance.html` 统一将 `crest-favicon.svg`（`sizes="any"`）置于首位并全套引用新路径；`deploy/Caddyfile.new`（及后续 377 部署时宿主机 `/opt/syntrofic/sjtu-ow/deploy/Caddyfile`）将 `/favicon.ico` 与 `/apple-touch-icon.png` 改为 `302` 跳转至 `/assets/ow/crest-favicon.ico` 与 `/assets/ow/crest-apple-180.png`。
2. **「关于站点」内容与两张 Excalidraw 架构图**：
   - 全站 `/about/` 页面默认标题与导航文案统一为「关于站点」。
   - 生成两份标准 `.excalidraw` 源文件（`arch-fullstack.excalidraw`、`arch-network.excalidraw`）并经 `rough.js` 风格双描边贝塞尔曲线、斜线排线浅彩填充、手绘箭头与内嵌字体在无头浏览器高分屏（`2400px` 宽）光栅化为跨平台一致的高清 WebP 图（`/assets/ow/about/arch-fullstack.webp`、`/assets/ow/about/arch-network.webp`），视觉检视确认无重叠、无裁切。
   - 更新 `bootstrapSitePageBodies["about"]` 为三节精炼正文，网络配备章节只陈述海外云主机拓扑、域名 CNAME 与境内外智能 DNS 分流机制，不暴露源站直连 IP 与 SSH 端口。
