# 366 修复冷缓存脚本加载超时报警、首页视频不播放、恢复页头景深对焦与纯 GPU 动态背景

## 背景

用户在线上访问时反馈四项问题并附截图（底部弹出 `页面脚本没有加载成功，部分按钮暂时用不了，请刷新`）：
> 「修复问题。以及那个背景的景深效果好像没了，然后首页背部的视频也不会播放，以及页面背景怎么变成静态的了」

经通过国内分流节点（NetLab `38.58.57.247`）无头 Chrome 冷缓存网络瀑布实测复现，四项问题的根因均已精确定位：
1. **底部弹出 `页面脚本没有加载成功` 暨水合阻塞 >18s**：
   - `web/apps/site/assets.ts` 的 `assetsForPage()` 仅按精确模块 ID 查 `ssr-manifest.json`，未匹配 `@sjtu-ow/ui` `<script setup>` 组件带 `?vue&type=script...` 后缀的键，也未递归展开客户端 `.vite/manifest.json` 的静态 `imports` 依赖链（如 `Home.js` 依赖的 `CPagehead.js`、`CStageCarousel.js`、`PostCard.js`、`SquadCard.js`），且 `documentHTML()` 未在 `<head>` 样式表前 `modulepreload` 入口脚本。
   - 结果在冷缓存首次访问时，`index.css`（`+857ms`）先触发 5 个 `VeryHigh` 优先级的 `HarmonyOS_SansSC_*.ttf` 字体流（共约 40MB 原始 / 21MB gzip），把 `+897ms` 才被发现的几个 1–2KB 子 JS 模块挤在单条 HTTP/2 连接队尾排队超 18s，`router.isReady()` 迟迟无法完成水合，8 秒时触发 `.c-nojs` 警告条，且页面交互与客户端挂载的首页视频全部被卡住。
2. **首页背部视频不播放**：
   - 除上述水合被字体流阻塞外，`CHeroVideoCarousel.vue` 此前使用 `v-if="clientReady"` 延迟到客户端才插入 `<video>`（导致视频请求排在 21MB 字体流之后），且初始 `.c-hero-video__layer` 为 `opacity: 0`，部分浏览器省电/后台媒体策略会对 `opacity: 0` 的视频推迟解码或拒绝 `play()`，而 `catch` 分支在 `activeSlot === null` 时又令轮换看门狗失效。
3. **页头背景景深效果消失**：361 轮重写 `CStageCarousel.vue` 时去掉了横幅切换时的镜头由虚入实景深对焦（`blur(16px) + scale(1.15)` → `blur(0) + scale(1)` 缓推平移）及离场微虚交棒，且首张横幅在首次切换前静止不动。
4. **页面背景变成静态**：361 轮移除 `background-position` 动画时直接删掉了明暗舞台战术底纹、极光光晕与斜切接缝流光的动态效果，而未改用零重绘的 GPU `transform: translate3d` 合成层动画替代。

## 本轮范围

### 做什么
1. **彻底消除脚本被字体流阻塞与 `.c-nojs` 误报警**：
   - 在 `web/apps/site/assets.ts` 新增 `expandSSRManifest(ssrManifest, clientManifest)`，在服务启动时一次性将客户端 `manifest.json` 的传递 JS/CSS 依赖及 `?vue&...` 查询键归并到裸模块路径。
   - 在 `web/apps/site/server.ts`（保持 `<= 300` 行）的 `<head>` 中，将入口脚本与当前页面全部传递 `modulepreload` 置于 `<link rel="stylesheet">` 之前，让浏览器预加载扫描器在解析 CSS 触发大体积 TTF 字体前先把整套 ~85KB JS 全部拉完；在 `entry-client.ts` 执行伊始即标记 `js-booting` 隐藏 `.c-nojs` 误报。
2. **修复首页视频首屏即播与跨浏览器稳健轮换**：
   - `CHeroVideoCarousel.vue` 在 SSR HTML 直接渲染首段 `<video ref="videoA" class="c-hero-video__layer is-active" autoplay muted playsinline preload="auto">`（带首帧高清 `poster` 与 `opacity: 1`，消除水合前空白、`opacity: 0` 媒体节流与字体流抢占）。
   - 水合时保持属性零抖动接管，显式置位 `defaultMuted = true` / `muted = true`，待下一段备用视频触发 `playing` 解码出帧后再切换 `activeSlot` 交叉淡入，并增加省电模式首次用户交互自动解锁播放与无条件看门狗轮换回退。
3. **恢复页头镜头景深对焦轮播（Rack-Focus Depth of Field）**：
   - 在 `CStageCarousel.vue` 双槽按需 `img.decode()` 与离屏暂停基础上，补齐首屏镜头呼吸缓推与每次切换时的由虚入实景深对焦（`c-stage-rack-in`：`blur(16px) scale(1.15)` → `blur(0)` → `filter: none` 清晰驻留平移）及旧帧离场微虚（`c-stage-rack-out`）。
4. **以纯 GPU `transform: translate3d` 恢复全站动态战术背景与斜线流光**：
   - 明亮舞台（`.c-curtain`、`.l-stage:not(.is-night)`）与深色舞台（`.c-tm-arena`、`.l-stage.is-night`、紧凑深色 `.c-pagehead`、`#main:has(.c-auth)`）均采用超出 `360px` 裁剪边界的合成层，以整数瓦片周期 `transform: translate3d(±360px, ∓360px, 0)` 与极光呼吸 `translate3d + scale3d` 驱动无接缝循环漂移，并恢复斜切接缝流光 `c-seam-glint`；在保持 Chrome / Edge / Firefox / Safari 零主线程整页重绘的同时恢复完整动态视觉。
5. **验收与发版**：补齐单测、双向变异测试、本地与公网 NetLab 冷缓存无头 Chrome 瀑布实测，紧接 367 轮构建镜像平滑部署至 RackNerd 正式站。

### 明确不做什么
- 不删减或修改 HarmonyOS Sans 7 字重原始 TTF 文件（严格遵守 330/331 字体许可证与设计决定）。
- 不新增第三方依赖，不破坏严格 CSP。
