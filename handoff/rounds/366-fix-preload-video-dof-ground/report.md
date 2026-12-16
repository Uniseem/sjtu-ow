# 366 报告：修复冷缓存脚本加载超时报警、首页视频不播放、恢复页头景深对焦与纯 GPU 动态背景

## 做了什么

### 1. 根因复现与修复：消除冷缓存 `.c-nojs` 误报警与 18s+ 水合阻塞
- **线上冷缓存瀑布复现**：通过国内分流节点（NetLab `38.58.57.247`）无头 Chrome 冷缓存访问 `https://sjtu.ow-shanghaiuniversity.com/` 抓包确认：`/` HTML（`+752ms`）与 `index.css`（`+857ms`）完成后，CSS `@font-face` 立即触发 5 个 `VeryHigh` 优先级的 `HarmonyOS_SansSC_*.ttf` 字体流（每个原始 ~8.1MB、gzip ~4.2MB，合计 ~21MB 传输量）。由于 `web/apps/site/assets.ts` 的 `assetsForPage()` 仅按精确模块路径查 `ssr-manifest.json`（未匹配 `@sjtu-ow/ui` `<script setup>` 组件带 `?vue&type=script&setup=true&lang.ts` 后缀的键，也未递归展开客户端 `.vite/manifest.json` 的静态 `imports` 依赖图），且 `documentHTML()` 未在 `<head>` 样式表前预加载入口脚本，`CPagehead.js`（1.8KB）、`CStageCarousel.js`（1.4KB）、`PostCard.js`（1.2KB）、`SquadCard.js` 等子模块在 `+897ms` 才被入口脚本发现并以 `High` 优先级排在 21MB `VeryHigh` 字体流队尾阻塞逾 18s。`router.isReady()` -> `app.mount("#app")` 迟迟无法执行，8s 时弹出 `.c-nojs`（`页面脚本没有加载成功，部分按钮暂时用不了，请刷新`），同时客户端挂载的首页视频元素数为 `0`。
- **修复实现**：
  - [assets.ts](web/apps/site/assets.ts)：新增 `expandSSRManifest(ssrManifest, clientManifest)`，在 SSR 服务启动时一次性将 `?vue&...` 查询键归并到裸 `.vue` 模块 ID，并沿客户端 `.vite/manifest.json` 静态 `imports` 递归收集全部传递 JS 分块与 CSS（严格排除动态按需 `dynamicImports` 路由分块）。
  - [server.ts](web/apps/site/server.ts)（276 行，`<= 300` 行）：接入 `expandSSRManifest`，并在 `documentHTML()` `<head>` 中将入口脚本 `<link rel="modulepreload" href="${entry}">` 及页面全部传递 `preloads` 置于 `<link rel="stylesheet">` **之前**，使浏览器预加载扫描器在解析 CSS 触发大体积 TTF 字体流前优先拉齐当前页全部 ~85KB JS 模块，完整保留 7 字重未裁剪 HarmonyOS Sans `.ttf` 文件。
  - [entry-client.ts](web/apps/site/src/entry-client.ts) 与 [input.css](web/packages/styles/input.css)：入口模块开始执行即在 `<html>` 置位 `js-booting`（挂载完成切为 `js-ready`，异常 `catch` 移除 `js-booting`），彻底消除正常加载期间的 `.c-nojs` 误报警，同时保留真无脚本/脚本崩溃时的 12s 兜底提示。

### 2. 首页背部视频 SSR 首屏即播与跨浏览器稳健轮换
- [CHeroVideoCarousel.vue](web/packages/ui/src/CHeroVideoCarousel.vue)：
  - 首段视频 `<video ref="videoA" class="c-hero-video__layer is-active" autoplay muted playsinline preload="auto">` 直接在 SSR HTML 中渲染（`opacity: 1` + 首帧同源 WebP `poster`），不再用 `v-if="clientReady"` 延迟到水合后创建，既让 `.mp4` 流在字体队列前尽早启动，也避免浏览器对 `opacity: 0` 视频推迟解码或静默拒绝 `play()`。
  - 水合后显式置位 `el.defaultMuted = true`、`el.muted = true`、`el.playsInline = true`；备用槽 `videoB` 预载元数据并在解码播放成功后与 `videoA` 做 `opacity` 交叉淡入；若操作系统省电策略拦截未交互视频，自动挂载一次性被动事件（`pointerdown` / `touchstart` / `keydown`）解锁播放，并由无条件看门狗定时器保底推进海报与章节轮换；`prefers-reduced-motion: reduce`、标签页隐藏与滚出视口时自动暂停。

### 3. 恢复页头镜头景深对焦轮播（Rack-Focus Depth of Field）
- [CStageCarousel.vue](web/packages/ui/src/CStageCarousel.vue) 与 [input.css](web/packages/styles/input.css)：
  - 保留双槽 DOM + 后台 `img.decode()` + `IntersectionObserver` 滚出视口暂停，杜绝 10 层并发滤镜开销。
  - 首张横幅挂载即运行 `c-stage-initial-pull`（`blur(10px) scale3d(1.09, 1.09, 1)` -> `18%` 对焦清晰并在后 `82%` 置 `filter: none` 缓推平移）；每 `5.2s` 切换下一张已解码横幅时，入场帧运行 `c-stage-rack-in`（`blur(16px) scale3d(1.16, 1.16, 1)` 由虚入实对焦至清晰缓推），离场帧同步运行 `c-stage-rack-out`（`blur(0)` -> `blur(9px)` 微虚淡出交棒）。

### 4. 纯 GPU `transform: translate3d` 恢复全站明暗动态战术背景与斜切流光
- [input.css](web/packages/styles/input.css) 与 [docs/design-next.md](docs/design-next.md)：
  - **明亮舞台**（`.c-curtain:not(.c-curtain--arena)`、首页浅色 `.l-stage:not(.is-night)`）：底面铺设三色斜向环境光晕渐变，`::before` 采用超出裁剪框 `inset: -360px` 的独立合成层承载 `360×360` `--tactical-pattern-light` 与水平/垂直周期严格整除 `360px`（`127.2792px × √2 = 180px`）的 `135deg` 制图细格，仅通过 `transform: translate3d(360px, -360px, 0)`（`c-gpu-ground-light`）在合成线程无缝循环漂移，并恢复顶部斜切接缝流光 `c-seam-glint`。
  - **深色舞台**（`/teams/` `.c-tm-arena`、首页 `.l-stage.is-night` / `.c-wings`、紧凑深色 `.c-pagehead`、登录注册 `#main:has(.c-auth)`、页脚 `.c-footer`）：以合成层 `c-arena-drift`（极光 `translate3d + scale3d` 呼吸漂移）与 `inset: -360px` `c-gpu-ground-dark`（`transform: translate3d(-360px, -360px, 0)`）驱动深色战术几何底纹，零 `background-position` 主线程软件重绘，同时经实测确认 `.c-curtain` 的 `overflow: clip` 不影响文章详情页右侧 `.c-toc--side` 的 `position: sticky` 吸顶目录。

## 验证结果

1. **Web 全量测试与生产构建**：
   - `cd web && pnpm test`（含 `vue-tsc --noEmit`、17 个测试文件共 219 项单测、SSR/CSR 生产构建、根契约测试与管理端测试构建）：**全部通过（退出码 `0`）**。
   - `web/apps/site/server.ts` 行数：`276` 行（`<= 300` 行门禁通过），严格 CSP 无内联样式回归。
2. **三组双向变异测试**（`mutate-366.mjs`）：
   - 变异 1：跳过 `server.ts` 启动时的 `expandSSRManifest` -> `shell.test.ts` 失败（退出码 `1`），恢复后全绿（`0`）。
   - 变异 2：移除 `CHeroVideoCarousel.vue` 首段 `<video>` 的 SSR `is-active` 激活类 -> `ui.test.ts` 失败（退出码 `1`），恢复后全绿（`0`）。
   - 变异 3：将 `CStageCarousel.vue` 切换入场的 `is-racking` 景深对焦类改坏 -> `ui.test.ts` 失败（退出码 `1`），恢复后全绿（`0`）。
3. **本地 Go API + Node SSR + 无头 Chrome 双视口端到端实测与截图目视检查**（`verify-366.mjs`）：
   - `/` 原始 SSR HTML 在 `<link rel="stylesheet">` 之前输出 `>= 4` 条传递 `modulepreload`（含入口与 `CPagehead` 等子模块），且直出 `<video ... class="c-hero-video__layer is-active" src="/assets/ow/videos/hero-02.mp4" autoplay muted playsinline>`。
   - 桌面 `1440×900` 访问 `/`：`.c-nojs` 处于 `display: none`，首页视频立即自动播放（`paused === false`、`currentTime > 0.15`、`opacity === "1"`），`c-gpu-ground-light` 合成层动画激活。
   - 访问 `/news/`：首帧镜头对焦缓推激活，`5.2s` 切换至第 2 张官方横幅时捕获 `.is-racking` + `.is-leaving` 由虚入实景深交棒，明亮战术动态背景 `c-gpu-ground-light` 与斜线流光 `c-seam-glint` 同时运行。
   - 访问 `/teams/`：680ms 顶栏平滑过渡落定于 `#0d1322` 深色竞技场，`c-arena-drift` 与 `c-gpu-ground-dark` 双 GPU 动态层运行。
   - 访问 `/news/tactics-guide/` 滚动至 `720px`：右侧 `.c-toc--side` 吸顶目录稳固锁定在视口顶部（`top` 在 `45..140px`），右下角「回到顶部」按钮浮现；手机 `390×844` 四页面横向溢出均为 `0`，全程 `0` 控制台错误。
