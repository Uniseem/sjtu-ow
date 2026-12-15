# 353 实现报告

## 结论

完成，自查通过，未部署。已按用户预览 352 后的截图与三点反馈完成全部修复：拓宽文章/说明页白卡与目录版心、消除首行文字距白卡顶边的 `96px` 巨幅空白，并在置顶状态（`scrollY ≤ 8px`）实现跨页面斜线**视口坐标零突变 + 角度 + 斜线色彩 + 幕布顶层底色**同步非线性缓动，非置顶状态（`scrollY > 8px`）保持原滚回顶部与常规斜线过渡处理不变。整组单测、生产构建、变异测试与无头 Chrome 逐帧坐标/RGB 核验全部通过，本地预览 `http://127.0.0.1:3000/` 已热重启生效。

## 逐条结果

1. **放宽文章阅读面板与独立说明页版心，消除狭窄压抑感**：
   - 将阅读外框 `.ow-front .c-reading` 最大版心放宽至 `82rem`（`1312px`），在桌面 `≥1280px` 带目录（`.c-reading--toc`）时采用 `minmax(0, 1fr) 17rem` + `2rem` 列间距：在 `1440px` 与 `1920px` 视口下实测正文白卡宽 `928px`（`58rem`）、右侧目录宽 `272px`（`17rem`）、整体跨度 `1232px`，与上方页头版心自然对齐，消除原先 `720px` 窄盒（正文仅 `608px`）两侧大面积悬空与脱节感。
   - 无目录文章与关于/协议/隐私说明页（`.c-reading > .c-article`、`.c-sheet`）放宽至 `60rem`（`960px`），并解除 `.c-article > *`（原 `44rem`）与 `.ow-front .c-prose`（原 `40rem`）的内部二次锁宽，使正文在白卡内边距内自然舒展。

2. **消除白卡顶部与首行文字之间的巨幅空白**：
   - 根因：`.c-article` 原有 `3rem`（`48px`）顶部内边距，且 346 轮 `.ow-front .c-prose h2 { margin: var(--fs-48) 0 var(--fs-16) }` 选择器权重 `(0,2,1)` 高于 `.c-prose > :first-child { margin-top: 0 }` `(0,2,0)`，在首标题上又叠加了 `48px` 顶外边距（合计 `96px` 空洞）；`.c-sheet` 还继承了 `.c-article .c-prose { margin-top: 3rem }`。
   - 修复：将桌面端白卡内边距收敛至 `2.25rem 2.75rem 2.75rem`（移动端 `1.5rem 1.25rem 2rem`），并显式设置 `.ow-front .c-prose { margin-top: 0 }` 与 `.ow-front .c-prose > :first-child, .ow-front .c-prose > :first-child > :first-child { margin-top: 0 }`。实测首标题顶边距白卡顶边框由 `96px` 降至均衡的 `37px`（移动端 `25px`）。

3. **置顶状态（`scrollY ≤ 8px`）零突变斜线位置 + 角度 + 颜色同步缓动，非置顶状态保持原逻辑**：
   - **站内链接统一走 SPA 导航**：在 `web/apps/site/src/entry-client.ts` 增加冒泡阶段 `onInternalLinkClick`，将文章卡片、面包屑、分类栏、关于页标签、页脚等同源站内普通 `<a href>` 点击统一接入 `router.push`（保留 `leave.ts` 捕获阶段未保存拦截、`<SLink>`、修饰键新开标签、同页 `#hash` 目录跳转、`download`、`rel="external"` 以及 `/api`、`/admin`、`/accounts/logout` 原行为不变）。
   - **注册长度与颜色 `@property` 及栏目专属色板**：在 `input.css` 注册 `--curtain-offset`（`<length>`）、`--seam-color`（`<color>`）、`--seam-glint-color`（`<color>`）、`--curtain-top-bg`（`<color>`）；为各路由配置专属斜线主色、高光流光色与幕布顶层底色（活动琥珀金 `#f59e2e`、新闻冰钴蓝 `#58a6ff`、战队竞技橙 `#ff7a1a` + `#0d1322`、成员交大绯红 `#d64d44`、文章珊瑚红 `#db5b4f`、成员主页青碧 `#3fc49d` 等；活动列表含开放报名主推深色块时由 `.is-curtain-night-top` / `.c-curtain--night-top` 同步至 `#151c2e`）。
   - **零第 0 帧纵坐标跳变恒等补偿**：各页头底部补白加入 `+ max(0px, var(--curtain-offset, 0px))`，幕布 `.c-curtain` 顶部负外边距加入 `+ min(0px, var(--curtain-offset, 0px))`。由恒等式 $\max(0,\Delta)+\min(0,\Delta)\equiv\Delta = H_{\text{old}} - H_{\text{new}}$，无论从高页头切到矮页头（$\Delta > 0$，如 `新闻 -> 战队` $\Delta = +94\text{px}$）还是从矮页头切到高页头（$\Delta < 0$，如 `战队 -> 新闻` $\Delta = -94\text{px}$、`新闻 -> 文章详情` $\Delta = -90\text{px}$），切换后第 1 帧斜线左右端点的视口纵坐标 $(Y_L, Y_R)$ 与旧页保持 **`0.00px` 零突变**。
   - **置顶态 vs 非置顶态严格分流**：
     - 切换前 `window.scrollY ≤ 8`（置顶状态）：`App.vue` 在新页面 `@vue:mounted` 首帧绘制前同步激活 `.is-top-morph`，锁定旧页实时计算出的 `--curtain-offset: Δ`、`--seam-l/r`、`--footer-l/r`、`--seam-color`、`--seam-glint-color`、`--curtain-top-bg`，再放开沿 `680ms cubic-bezier(0.4, 0, 0.2, 1)` 同步平滑渐变到位（整页刷新回退路径同样按 `sessionStorage` 中的 `atTop` 标志遵循一致规则）。
     - 切换前 `window.scrollY > 8`（非置顶状态）：移除 `.is-top-morph` 与 `--curtain-offset` 补偿，按原方式滚回页面顶部并仅做常规斜线角度过渡，底色与斜线色即刻随新页生效。

## 验收输出

### 1. Web 类型检查、单元测试与三处生产构建（`task-489`，退出码 0）

```text
$ cd web && pnpm test
$ pnpm typecheck && pnpm --filter @sjtu-ow/site test && vitest run && pnpm --filter @sjtu-ow/admin test
$ vue-tsc --noEmit
$ tailwindcss -i ./input.css -o ./dist/site.css --minify (Done in 99ms)
site vitest: Test Files 16 passed (16), Tests 202 passed (202)
site client build: ✓ built in 1.05s
site ssr build: ✓ built in 1.29s
root vitest: Test Files 3 passed (3), Tests 13 passed (13)
admin vitest: Test Files 3 passed (3), Tests 5 passed (5)
admin build: ✓ built in 1.69s
Exit code: 0
```

### 2. 变异测试必红验证（人为破坏相邻栏目斜线变色、`isViewportAtTop(8)` 边界与 `hasNightTopCurtain`，退出码 1）

```text
$ cd web/apps/site && pnpm vitest run src/seams.test.ts
 ❯ src/seams.test.ts (8 tests | 2 failed)
   × adjacent main navigation sections strictly alternate direction and shift seam colour
     → /tournaments/ -> /news/ colour: expected '#f59e2e' not to be '#f59e2e'
   × top-of-page threshold and dynamic night-top detection distinguish states accurately
     → expected false to be true
Exit code: 1（恢复 seams.ts 后重跑 cd web && pnpm test 退出码 0）
```

### 3. 无头 Chrome 1440 / 1920 / 390 版心、顶距及置顶/非置顶逐帧实测（`task-470`，退出码 0）

```text
[READING] 00-article-1440-top.png {"innerWidth":1440,"scrollWidth":1440,"sheetWidth":928,"topGapPx":37,"tocWidth":272,"totalSpan":1232}
[READING] 01-article-1440.png {"innerWidth":1440,"scrollWidth":1440,"sheetWidth":928,"topGapPx":37,"tocWidth":272,"totalSpan":1232}
[READING] 02-article-1920.png {"innerWidth":1920,"scrollWidth":1920,"sheetWidth":928,"topGapPx":37,"tocWidth":272,"totalSpan":1232}
[READING] 03-about-1440.png {"innerWidth":1440,"scrollWidth":1440,"sheetWidth":960,"topGapPx":37,"tocWidth":0,"totalSpan":960}
[READING] 04-article-390.png {"innerWidth":390,"scrollWidth":390,"sheetWidth":358,"topGapPx":25,"tocWidth":0,"totalSpan":358}
[TOP_MORPH_NEWS_TO_TEAMS] {
  "before":       {"path":"/news/",  "yL":354,    "yR":406,    "offset":0,       "seamColor":"rgb(88, 166, 255)",  "surfaceColor":"rgb(237, 240, 245)"},
  "frame1":       {"path":"/teams/", "yL":354,    "yR":406,    "offset":94,      "seamColor":"rgb(88, 166, 255)",  "surfaceColor":"rgb(237, 240, 245)"},
  "mid":          {"path":"/teams/", "yL":339.78, "yR":344.97, "offset":54.7062, "seamColor":"rgb(158, 148, 159)", "surfaceColor":"rgb(143, 148, 157)"},
  "spaAlive": true,
  "settledTeams": {                  "yL":320,    "yR":260,    "offset":0,       "seamColor":"rgb(255, 122, 26)",  "surfaceColor":"rgb(13, 19, 34)"}
}
[REVERSE_AND_PLAIN_ANCHOR_SPA] {
  "beforeNews":     {"path":"/teams/",         "yL":320,    "yR":260,    "offset":0,        "seamColor":"rgb(255, 122, 26)",  "surfaceColor":"rgb(13, 19, 34)"},
  "frame1News":     {"path":"/news/",          "yL":320,    "yR":260,    "offset":-94,      "seamColor":"rgb(255, 122, 26)",  "surfaceColor":"rgb(13, 19, 34)"},
  "settledNews":    {"path":"/news/",          "yL":354,    "yR":406,    "offset":0,        "seamColor":"rgb(88, 166, 255)",  "surfaceColor":"rgb(237, 240, 245)"},
  "frame1Article":  {"path":"/news/hello-ow/", "yL":354,    "yR":406,    "offset":-90,      "seamColor":"rgb(88, 166, 255)",  "surfaceColor":"rgb(237, 240, 245)"},
  "midArticle":     {"path":"/news/hello-ow/", "yL":437.63, "yR":428.71, "offset":-36.2483, "seamColor":"rgb(166, 121, 150)", "surfaceColor":"rgb(237, 240, 245)"},
  "settledArticle": {"path":"/news/hello-ow/", "yL":494,    "yR":444,    "offset":0,        "seamColor":"rgb(219, 91, 79)",   "surfaceColor":"rgb(237, 240, 245)"},
  "spaAlive": true
}
[NON_TOP_SWITCH] {"scrolledY":360,"settledScrollY":0,"offset":0,"isTopMorph":false,"surfaceImmediate":"rgb(13, 19, 34)","seamColorImmediate":"rgb(255, 122, 26)"}
ALL_ROUND_353_VERIFICATIONS_PASSED
```

### 4. 本地预览热重启与未跑项

- 本地预览 `http://127.0.0.1:3000/`：已终止旧进程并重新拉起 `dist/server/server.js`（`task-499`），加载最新构建静态产物。
- Go 段本机：未验证（本轮仅改 `web/` 与 `handoff/`，推送后通过 GitHub Actions CI `go` + `web` 整组校验）。
- 远程测试机 `remote-check.sh`：未验证。
- 正式站部署：未执行（未经用户部署授权）。

## 设计偏差

无。首页已拍板的 329 轮翼形边（`.c-wings`）未作任何改动；非置顶切换严格维持 352 轮现有行为。

## 未完成 / 顺带发现 / 需要确认

- **自查顺带发现并已修复**：首次验证 `.is-top-morph` 时发现仅通过 `el.classList.add("is-top-morph")` 命令式写类名会在同一微任务内被 Vue 模板 `:class` 响应式重渲染覆盖清空；已改为 `activeTopMorph` 响应式绑定与同步 DOM 操作双同步，复验确认正反向 $\Delta = \pm 94\text{px}$、$\Delta = -90\text{px}$ 首帧坐标跳变均为 `0.00px`。

## 改动文件

- `web/packages/styles/input.css`
- `web/apps/site/src/seams.ts`
- `web/apps/site/src/seams.test.ts`
- `web/apps/site/src/App.vue`
- `web/apps/site/src/entry-client.ts`
- `web/apps/site/src/pages/Tournaments.vue`
- `handoff/STATUS.md`
- `handoff/archive/status-recent-350.md`（归档超出 3 条上限的 350 轮摘要）
- `handoff/rounds/353-f-article-width-and-top-seam-morph/`（`request.md`、`report.md`、`review.md`）
