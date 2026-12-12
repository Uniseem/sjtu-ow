# 313 实现报告

## 结论

完成（本地 Go/Web 整组门禁、前台真浏览器回归、`STRICT_CSP=1` 生产构建亮暗双模式与 375px 移动端视觉验收全部通过，自查通过；按用户指示本轮提交双推并核验 CI，暂不部署正式站）。

## 逐条结果

1. **设计文档与版权声明先行更新**：
   - 更新 `docs/design-next.md`（第 3 节视觉与架构基线）与 `docs/design-details.md`（2.4 默认头像图库、4.2/4.4/4.6 成员展示与个人主页、6.1 文章卡与赛事默认封面），记录首页大尺寸双层旋转交大校徽与昼夜动态场景保留规则、本地同源三套默认素材回退库，以及 `1:1` 方形头像经主色提取与 `mask-image` 零接缝延展为长方形卡片的规格。
   - 更新 `THIRD_PARTY_NOTICES.md`，补充暴雪娱乐《守望先锋》（Overwatch®）官网英雄头像与原画海报的著作权与商标归属声明（与页脚版权声明一致）。
2. **全量官网英雄头像/海报预下载压缩与 20 款战术矢量活动封面库生成**：
   - 新增可复现同步生成脚本 `handoff/rounds/313-f-visual-craft-and-ow-assets/sync-ow-assets.mjs`：
     - 从《守望先锋》国服官网配置抓取并经无头 Chrome Canvas 压缩转码全部 **55 位官方英雄 `1:1` 方形头像**（`256×256` 保留透明通道 WebP，共 `968 KB`）至 `web/apps/site/public/assets/ow/avatars/<slug>.webp`；
     - 抓取并压缩 **24 张官方 16:9 无字高清原画与动画海报**（`960×540` WebP，共 `1.0 MB`）至 `web/apps/site/public/assets/ow/posters/poster-01.webp` … `poster-24.webp`；
     - 生成 **20 款守望先锋 × 交大战术矢量活动封面**（`1600×900` SVG，涵盖混合赛、占领要点 99:99、运载目标、TS-1 机动推进、闪点五区、双败对阵树、团战脉冲、三职责协同、混合进攻、冲突战线、闵行×徐汇双校区对抗等，共 `80 KB`）至 `web/apps/site/public/assets/ow/tactical/event-01.svg` … `event-20.svg`。
   - 上述静态文件均位于 `public/assets/ow/`（构建后进入 `dist/client/assets/ow/` 与 `/var/assets/assets/ow/`），不进入首屏 JS/CSS 包体积，完全满足 `img-src 'self' data:` 严格 CSP。
3. **默认封面/英雄头像接入、主色提取升级与方转长零接缝渐变卡片实现**：
   - `web/apps/site/server.ts`：静态服务 `MIME` 补齐 `.webp`（`image/webp`）与 `.jpg` / `.jpeg`（`image/jpeg`），保证 `X-Content-Type-Options: nosniff` 下本地 WebP 静态图正常加载与 Canvas 取色。
   - `web/packages/shared/src/pictures.ts`：新增 `HERO_SLUGS`（55 英雄）、中英英雄名映射 `heroAvatarByName()`、用户 ID 确定性回退 `heroAvatarPlaceholder()`，并将 `coverPlaceholder(id, kind)` 升级为文章回退 24 张官网海报、活动回退 20 款战术矢量封面。
   - `web/apps/site/src/card-tone.ts`：升级为色环向量（`cos` / `sin`）加权主色采样，新增中低色度暖桃肤色像素降权（`0.015 < h < 0.12 && chroma < 0.56 && l > 0.3 → 0.08×`），将主色压深至宝石暗调区间（相对亮度 `0.045..0.095`，白字对比度 `≥ 7.2:1`），同时经同源样式表 `sheet.insertRule` 注入 `--tone-bg` 与透明英雄立绘背光 `--tone-mid`，全程零内联 `style` 属性。
   - `web/packages/styles/input.css`、`MemberCard.vue`、`MemberWideCard.vue`、`MemberDetail.vue`、`Teams.vue`、`TournamentDetail.vue`、`Home.vue`、`data/teams.ts`、`BrandMark.vue`：
     - 升级顶栏与页脚 `BrandMark.vue` 为交大齿轮刻度 + 守望裂环战术折线标志，`.c-sectionhead > h2::before` 升级为 `14°` 交大红×守望橙双斜切战术标识，增强首页大尺寸双层旋转交大校徽在昼夜天际线背景上的层次；
     - `/members/` 分组竖卡（`.c-mcard--poster`）顶部停靠完整 `1:1` 方形头像、全部成员宽卡（`.c-mcard--wide`）与 `/teams/` 静态校队阵容卡右侧停靠完整 `1:1` 方形头像、`/members/<id>/` 页头横幅右侧停靠完整 `1:1` 方形头像（未上传头像均回退官网英雄方形头像，报名池 `TournamentDetail.vue` 同步补齐上传头像与英雄头像回退），均采用 CSS `mask-image` 在方形内侧边缘到达前将 alpha 平滑衰减至 `0`，消除五官裁切与亚像素接缝；个人主页头衔标签同步升级为磨砂半透明白字胶囊。
4. **单测更新与变异验证**：
   - 更新 `web/apps/site/src/ui.test.ts`（覆盖 `PostCard` / `CTournamentCard` 新默认封面路径及全部 `55 + 24 + 20 = 99` 个内置静态资源的存在性与非空校验）与 `web/apps/site/src/member-showcase.test.ts`（覆盖宝石暗调亮度区间、暖肤色降权测试及无头像成员 SSR 默认英雄头像回退）。
   - 对新增的 3 条核心规则执行变异测试（移除肤色降权、放宽 `MAX_LUMINANCE` 至 `0.35`、篡改英雄 slug），3 项变异均按预期触发单测失败（退出码 `1`），恢复后重跑全绿（退出码 `0`）。

## 验收输出

1. **全量 `sh scripts/check.sh`（Go 整组 + `apigen` + Web 整组）**（任务 `task-466`，退出码 `0`）：
   - Go（`go1.26.0 darwin/arm64`）：`gofmt -l .` 为空、`go vet ./...`、`staticcheck ./...`、`govulncheck ./...`（`No vulnerabilities found. Your code is affected by 0 vulnerabilities.`）、`go test ./...` 17 个有测试包全部 `ok`、`go run ./cmd/sjtuow apigen` + `git diff --exit-code -- ../web/packages/api/src/gen` 退出 `0`。
   - Web（Node `v24.22.3`、`pnpm v11.20.0`）：
     - `pnpm typecheck`（`vue-tsc --noEmit`）退出 `0`；
     - `@sjtu-ow/site`：`17 passed (17)`、`239 passed (239)`，Vite 客户端与 SSR 生产构建成功；
     - `node budget.mjs`：`首页壳 gzip：HTML 3495 + CSS 22254 + JS 72837 = 98586 字节（脚本上限 122880，合计上限 307200）` → `BUDGET-OK`；
     - 根级 `vitest run`：`2 passed (2)`、`20 passed (20)`；
     - `@sjtu-ow/admin test`：`6 passed (6)`、`26 passed (26)`。
2. **前台真浏览器回归 `browser-check.mjs`**（任务 `task-466`，退出码 `0`）：
   - `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：`COMMENTS-BROWSER-CHECK 23/23`、`BROWSER-CHECK-OK`（零运行时异常、零 CSP 违规、水合零替换）。
3. **`STRICT_CSP=1` 生产构建多页面亮暗双模式与 375px 移动端无头 Chrome 审计**（任务 `task-466`，退出码 `0`）：
   - 依次实测并截图核对 `/`（暗/亮）、`/tournaments/`（暗）、`/news/`（亮）、`/teams/`（暗）、`/members/`（暗/亮 + `375px` 移动端）、`/members/1/`（暗）共 9 个视图：
     - 全部 `broken: []`（静态英雄头像、官网海报、战术 SVG 封面及昼夜天际线底图 `naturalWidth > 0`）、`inlineStyles: 0`、`overflow: false`、`ready: true`（`js-ready`）、`Exceptions: 0`、`ConsoleErrors: 0`；
     - 同源 CSSOM 动态注入实测生效（如 `sq-1` `--tone-bg: rgb(66, 57, 115)` / `--tone-mid: rgb(74, 58, 156)`，`sq-2` `--tone-bg: rgb(105, 51, 24)` / `--tone-mid: rgb(188, 80, 26)`，`mp-3` `--tone-bg: rgb(110, 35, 32)` / `--tone-mid: rgb(178, 41, 36)`）。

## 设计偏差

无。所有视觉调整均先经用户交互原型（Demo v2）确认并先行写入 `docs/design-next.md` 与 `docs/design-details.md`。

## 未完成 / 顺带发现 / 需要确认

- 按用户本轮指示，已完成本地全量验收并提交双推核验远端 CI，**未部署正式站（`BeroHost-DE`）**；后续如需发版上线，再按 `docs/operations.md` 备份生产数据后构建更新镜像。
- 用户工作区原有的 `AGENTS.md` 单行更新（允许本机直接运行编译与测试）已按用户确认随本轮一并提交。

## 改动文件

- `AGENTS.md`（用户确认随本轮一并提交）
- `docs/design-next.md`、`docs/design-details.md`、`THIRD_PARTY_NOTICES.md`
- `web/apps/site/public/assets/ow/avatars/*.webp`（55 个英雄头像）
- `web/apps/site/public/assets/ow/posters/poster-01.webp` … `poster-24.webp`（24 张官方海报原画）
- `web/apps/site/public/assets/ow/tactical/event-01.svg` … `event-20.svg`（20 款战术矢量活动封面）
- `web/apps/site/server.ts`
- `web/packages/shared/src/pictures.ts`
- `web/packages/ui/src/BrandMark.vue`
- `web/packages/styles/input.css`
- `web/apps/site/src/card-tone.ts`
- `web/apps/site/src/data/teams.ts`
- `web/apps/site/src/components/MemberCard.vue`、`web/apps/site/src/components/MemberWideCard.vue`
- `web/apps/site/src/pages/Home.vue`、`web/apps/site/src/pages/Teams.vue`、`web/apps/site/src/pages/MemberDetail.vue`、`web/apps/site/src/pages/TournamentDetail.vue`
- `web/apps/site/src/ui.test.ts`、`web/apps/site/src/member-showcase.test.ts`
- `handoff/rounds/313-f-visual-craft-and-ow-assets/{request.md,report.md,review.md,sync-ow-assets.mjs}`
- `handoff/archive/status-recent-310.md`、`handoff/STATUS.md`
