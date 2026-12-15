# 352 实现报告

## 结论

完成，自查通过，未部署。已将 347–351 轮中理解偏差的四处视觉与交互机制（视差遮盖与斜线归属、跨路由斜线方向/高度连续缓动、满幅战术动态背景、页头景深轮播闭环）全部重做并通过单元测试、变异验证与无头浏览器实测；本地预览 `http://127.0.0.1:3000/` 已热重启至最新构建产物。

## 逐条结果

1. **斜切幕布遮盖架构（`.c-curtain`）与三层滚动视差**：
   - 去掉底层页头（`.c-pagehead--stage`、`.c-cover`、`.c-stage`、`.c-career`、`.c-pagehead` 及首页 `.c-hero`）自切底边的 `c-seam--*` `clip-path`，页头保持完整矩形吸顶（`position: sticky; top: 0; z-index: 0`）并增加底部遮盖余量，背景画面向下延伸 `3.5rem` 防止上移露底。
   - 页头内部拆出两档慢速上移视差：背景画面/轮播在 `0–640px` 滚动区间上移 `3rem`（约 `0.075×` 滚速），页头标题与信息层在 `0–520px` 区间上移 `4.75rem` 并伴随轻微退隐（`opacity -> 0.32`，约 `0.15×` 滚速）；原生使用合成器线程 `animation-timeline: scroll(root block)`，不支持该特性的浏览器由 `App.vue` 被动 `requestAnimationFrame` 回退驱动 `--head-scroll`。
   - 下方内容区统一由 100% 满视口宽度的 `.c-curtain`（`z-index: 2; margin-top: calc(-1 * var(--seam-max))`）承载，**斜切 `clip-path: polygon(0 var(--seam-l), 100% var(--seam-r), 100% 100%, 0 100%)` 与 `2.25px` 沿线流光边（`.c-curtain::after`）长在幕布顶边**。滚动时整块带斜切边与流光的幕布以 `1.0×` 速度从底下往上滑起盖住页头；通过 `.c-curtain--flush` / `.c-curtain--arena` 让战队竞技场与活动列表深色主推块直接涂满到斜切线，彻底消除深色接缝处的浅色三角漏缝。
   - 页脚 `.c-footer` 改为反向斜切 `(--footer-l, --footer-r)` 并以负外边距叠压在内容底部之上，消除战队页、首页深色尾段与登录页底部的浅色漏缝。

2. **基于 `@property (--seam-l, --seam-r)` 的真实跨路由非线性缓动**：
   - 新增 `web/apps/site/src/seams.ts`，集中定义所有路由的确定性斜线参数：主导航相邻栏目严格反向（活动 `/` `2.5rem`、新闻 `\` `3.25rem`、战队 `/` `3.75rem`、成员 `\` `2.25rem`），同向栏目高度各异；详情页与所属列表页反向；「关于/协议/隐私」与「个人中心」相邻标签页同样反向交替；首页保持对称水平基准并为页脚赋予独立斜切。
   - 在常驻外壳 `App.vue` 的 `.c-route-stage` 上注册 `@property --seam-l` / `--seam-r` / `--footer-l` / `--footer-r`（`<length>`），以 `760ms cubic-bezier(0.65, 0, 0.35, 1)` 连续插值：
     - SPA 反向导航（如 `活动 -> 新闻`）平滑跷板翻转；
     - SPA 同向导航（如 `活动 -> 战队`）保持同向平滑拉伸高度，不再反向假翻；
     - 整页 `<a>` 跳转（如点文章卡片进文章详情）经 `sessionStorage` 快照衔接上一页实时像素值平滑过渡；
     - 首屏打开、刷新或同页分类筛选（`/news/?category=…`）因路由斜线键相同不触发假动画。
   - `.c-curtain::after` 采用四点平行四边形 `polygon(0 var(--seam-l), 100% var(--seam-r), 100% calc(var(--seam-r) + 2.25px), 0 calc(var(--seam-l) + 2.25px))` 实时锁死在斜边上，缓动变形全程亮线随边弯曲不脱节，同时补齐了 350 误删的 `@keyframes c-seam-glint`。

3. **满幅无缝战术动态背景（浅色与深色舞台全覆盖）**：
   - 浅色舞台（`.c-curtain` 与首页浅色 `.l-stage`）：铺满整个视口宽度，组合 `360×360` 无边界截断的战术斜切平行四边形/站标折角/准星刻度 SVG、`110deg` 细建筑制图线与 `118deg` 冷钢蓝/守望琥珀/交大红柔光漫流（22 秒双层视差周期，肉眼清晰可辨且不抢卡片与正文）。
   - 深色舞台（战队 `.c-tm-arena`、首页深色 `.l-stage.is-night`、紧凑深色页头 `.c-pagehead`）：钴蓝与绯红琥珀双柔光漂移 + 深色战术 HUD 网格流动；首页带 329 翼形边的活动区块在保持翼形轮廓与 5px 边框完全不变的前提下，在 `::after` 面层对齐五层 `background-size` / `background-repeat` 接入战术流动；登录/注册等账号页在主视觉插画上仅叠加双团呼吸柔光，不遮画中人物面部。

4. **页头景深轮播闭环修复与高清横幅**：
   - 在 `@keyframes c-stage-slide` 内同步调度 `z-index`（入场对焦段 `z-index: 3`、退场段 `z-index: 2`、待命段 `z-index: 1`），使第 5 张切回第 1 张与其余切换拥有完全一致的模糊放大→清晰对焦手递手过程；将静止段改为连续微幅推镜平移，首张偏移设为 `-4s` 使首屏即刻清晰。
   - `pictures.ts` 的 `sectionCarousel()` 对本地已有 `2400w` 资源的英雄横幅（`kiriko`、`mercy`、`reinhardt`、`tracer`）优先选用 `2400.webp`。

5. **测试与变异验证**：
   - 新增 `web/apps/site/src/seams.test.ts`（7 项测试），更新 `content.test.ts`、`member-showcase.test.ts`、`ui.test.ts`；全部受 `prefers-reduced-motion: reduce` 控制可退回静态。

## 验收输出

### 1. Web 类型检查、测试与三处生产构建（`task-280`，退出码 0）

```text
$ cd web && pnpm test
$ pnpm typecheck && pnpm --filter @sjtu-ow/site test && vitest run && pnpm --filter @sjtu-ow/admin test
$ vue-tsc --noEmit
$ tailwindcss -i ./input.css -o ./dist/site.css --minify (Done in 78ms)
site vitest: Test Files 16 passed (16), Tests 201 passed (201)
site client build: ✓ built in 1.01s
site ssr build: ✓ built in 1.25s
root vitest: Test Files 3 passed (3), Tests 13 passed (13)
admin vitest: Test Files 3 passed (3), Tests 5 passed (5)
admin build: ✓ built in 1.56s
Exit code: 0
```

### 2. 变异测试必红验证（人为破坏相邻方向交替、同向高度区分与同页刷新抑制，退出码 1）

```text
$ cd web/apps/site && pnpm vitest run src/seams.test.ts
 ❯ src/seams.test.ts (7 tests | 4 failed)
   × adjacent main navigation sections strictly alternate diagonal direction
     → /tournaments/ -> /news/: expected 'a' not to be 'a'
   × same-direction main sections have distinct heights so same-direction jumps still ease
     → expected 2 to be 3
   × detail routes reverse direction relative to their parent list route
     → expected 'a' not to be 'a'
   × cross-document snapshot handoff bridges different routes but ignores refreshes and stale entries
     → expected { key: 'news', left: '0px', …(2) } to be null
Exit code: 1（恢复 seams.ts 后重跑退出码 0）
```

### 3. 无头 Chrome 1440 / 390 多页面截图与动态物理核验（`task-285`，退出码 0）

```text
[SHOT] 01-home-top.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":0,"seamL":"28px","seamR":"28px","footerL":"38px","footerR":"0px"}
[SHOT] 02-home-scroll-380.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":380,"seamL":"28px","seamR":"28px","footerL":"38px","footerR":"0px"}
[SHOT] 03-tournaments-top.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":0,"seamL":"40px","seamR":"0px","footerL":"0px","footerR":"30px"}
[SHOT] 04-tournaments-scroll-240.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":240,"seamL":"40px","seamR":"0px","footerL":"0px","footerR":"30px"}
[SHOT] 05-news-top.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":0,"seamL":"0px","seamR":"52px","footerL":"39px","footerR":"0px"}
[SHOT] 06-news-scroll-260.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":260,"seamL":"0px","seamR":"52px","footerL":"39px","footerR":"0px"}
[SHOT] 07-teams-top.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":0,"seamL":"60px","seamR":"0px","footerL":"0px","footerR":"45px"}
[SHOT] 08-teams-bottom-footer.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":1733,"seamL":"60px","seamR":"0px","footerL":"0px","footerR":"45px"}
[SHOT] 09-members-top.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":0,"seamL":"0px","seamR":"36px","footerL":"27px","footerR":"0px"}
[SHOT] 10-article-detail.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":0,"seamL":"50px","seamR":"0px","footerL":"0px","footerR":"37.5px"}
[SHOT] 11-member-detail-top.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":0,"seamL":"32px","seamR":"0px","footerL":"0px","footerR":"24px"}
[SHOT] 12-member-detail-scroll-260.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":260,"seamL":"32px","seamR":"0px","footerL":"0px","footerR":"24px"}
[SHOT] 13-about-top.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":0,"seamL":"0px","seamR":"32px","footerL":"24px","footerR":"0px"}
[SHOT] 14-login-top.png {"innerWidth":1440,"scrollWidth":1440,"scrollY":0,"seamL":"0px","seamR":"32px","footerL":"24px","footerR":"0px"}
[SHOT] 15-mobile-tournaments.png {"innerWidth":390,"scrollWidth":390,"scrollY":0,"seamL":"25px","seamR":"0px","footerL":"0px","footerR":"18.75px"}
[SHOT] 16-mobile-teams.png {"innerWidth":390,"scrollWidth":390,"scrollY":0,"seamL":"37.5px","seamR":"0px","footerL":"0px","footerR":"28.125px"}
[SHOT] 17-mobile-news-scroll.png {"innerWidth":390,"scrollWidth":390,"scrollY":180,"seamL":"0px","seamR":"32.5px","footerL":"24.375px","footerR":"0px"}
[PARALLAX] {"art0":0,"words0":0,"art260":-19.5,"words260":-38,"curtainDelta":-260}
[CAROUSEL_5_TO_1] {"s1Z":3,"s5Z":2,"s1Opacity":0.94644,"s5Opacity":1,"s1Filter":"blur(3.69629px)"}
[SPA_OPPOSITE_MORPH] {"before":{"l":40,"r":0},"mid":{"l":33.1191,"r":8.94522},"after":{"l":0,"r":52}}
[SPA_SAME_DIR_MORPH] {"before":{"l":40,"r":0},"mid":{"l":42.3876,"r":0},"after":{"l":60,"r":0}}
[MPA_CROSS_DOC_MORPH] {"mpaMid":{"path":"/news/hello-ow/","l":4.02016,"r":47.819},"mpaAfter":{"path":"/news/hello-ow/","l":50,"r":0}}
ALL_BROWSER_VERIFICATIONS_PASSED
```

### 4. 本地预览热重启与其它未跑项

- `http://127.0.0.1:3000/news/`：热重启 `dist/server/server.js` 后内置浏览器复验 HTTP 200，`.c-curtain` 已生效、0 失败请求。
- Go 段本机未验证（本机无 Go 工具链，且本轮未触碰 `server/`），推送后核验 GitHub Actions CI 整组（`go` + `web`）。
- 远程测试机 `remote-check.sh`：未验证。
- 正式站部署：未执行（未经用户部署授权）。

## 设计偏差

无。首页活动区块已拍板的 329 轮翼形边轮廓保持不变；其余前台视觉按 342 轮起用户授予的前台视觉自主打磨要求执行。

## 未完成 / 顺带发现 / 需要确认

- **顺带发现并已在本轮修掉**：350 轮删除 347/349 样式块时误把 `@keyframes c-seam-glint` 一并删掉，导致 350/351 中引用的斜线微光实际未运行；本轮已补齐并实测运行。
- **顺带发现并已同步**：本地 `:3000` 独立 SSR 进程在启动时一次性读取 `manifest.json` 并缓存静态资源，重构建后已热重启使其指向最新构建产物。

## 改动文件

- `web/apps/site/src/seams.ts`（新增）
- `web/apps/site/src/seams.test.ts`（新增）
- `web/apps/site/src/App.vue`
- `web/apps/site/src/pages/News.vue`
- `web/apps/site/src/pages/Members.vue`
- `web/apps/site/src/pages/Teams.vue`
- `web/apps/site/src/pages/Tournaments.vue`
- `web/apps/site/src/pages/ArticleDetail.vue`
- `web/apps/site/src/pages/TournamentDetail.vue`
- `web/apps/site/src/pages/MemberDetail.vue`
- `web/apps/site/src/pages/StandardPage.vue`
- `web/apps/site/src/pages/TournamentSignup.vue`
- `web/packages/ui/src/MeLayout.vue`
- `web/packages/shared/src/pictures.ts`
- `web/packages/styles/input.css`
- `web/apps/site/src/content.test.ts`
- `web/apps/site/src/member-showcase.test.ts`
- `web/apps/site/src/ui.test.ts`
- `handoff/STATUS.md`
- `handoff/archive/status-recent-349-to-339.md`（归档旧最近轮次摘要）
- `handoff/rounds/352-f-parallax-seams-and-grounds/`（`request.md`、`report.md`、`review.md`）
