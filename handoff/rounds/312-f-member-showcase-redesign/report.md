# 312 实现报告

## 结论

本地实现、设计文档更新、Go/Web 全套检查与浏览器视觉实测完成，待推送、构建 Linux 镜像并发布至 BeroHost-DE 后补记上线结果。

## 逐条结果

1. **设计文档先行更新**：
   - 更新 `docs/design-next.md` 与 `docs/design-details.md`（4.2、4.4、4.6、4.7 节），明确成员展示与个人页页头采用「全幅背景图 + 边缘自动取色深邃电影感暗调渐变」与多选位置/段位新规则。
2. **CSP 安全的自动取色与 CSSOM 引擎**：
   - 新增 `web/apps/site/src/card-tone.ts`：客户端通过 `48×48` 离屏 Canvas 按区域（`bottom` / `left` / `all`）加权采样图像边缘主色，`normalizeDeepTone` 统一压深至 WCAG 高对比暗色阶（相对亮度 `≤ 0.055`），再经同源外部样式表 `sheet.insertRule` 注入 `[data-tone="..."] { --tone-bg: rgb(...); }`，全程零内联 `style` / `:style`，兼容 `style-src 'self'`；首屏 SSR 及无头像成员由 `hue-1`–`hue-5` 预置 `.c-tone-hue-*` 零闪烁兜底。
3. **混合构图卡片与个人主页横幅**：
   - `web/packages/styles/input.css` 新增 `.c-mgrid--poster` / `--wide`、`.c-mcard--poster`（4:5 竖向海报卡自下而上 6 段渐变）、`.c-mcard--wide`（X/Twitter 文章式左文右图 7 段横向渐变卡 + 右上角磨砂编号角标）与 `.c-stage.c-stage--member:not(.c-stage--plain)`（桌面头像偏右并双向渐变融于背景，保留双层山脊天际线）。未修改 `.c-roster`、`.c-person` 与 `@theme` 色板。
   - 重构 `MemberCard.vue`、`Members.vue`、`MemberDetail.vue` 并新增 `MemberWideCard.vue`：分组用竖向海报卡、全部成员用横向宽卡；去除 `compact` 限制以完整展示全部所选位置；无分组或筛选态隐藏冗余/死锚点导航；锚点升级 `scroll-mt-24` 避让 64px 顶栏；位置筛选、卡片及面包屑均改用 `<SLink>`。
4. **段位与后端口径修复**：
   - `web/apps/site/src/team-domain.ts` 补齐 `rankStrength()`（对齐 Go 端翡翠分值顺序），无 `main_role` 时多选位置平权并自动选取已选/全局最高有效段位。
   - `server/internal/accounts/accounts.go` `MemberDetail` 分组查询补齐 `AND g.name<>''` 与列表口径对齐（非测试 Go 代码总计 `17,643` 行 ≤ `17,644` 行上限）。
5. **单测补充**：
   - 新增 `web/apps/site/src/member-showcase.test.ts`，覆盖 `memberPlay()` 翡翠/回退规则、`card-tone.ts` 亮度钳制与边缘采样区分，以及 `/members/` 与 `/members/<id>/` SSR 渲染与零内联样式。

## 本地验收输出

- **Go 整组**：`gofmt -l .` 为空、`go vet ./...`、`staticcheck ./...`、`govulncheck ./...`（0 漏洞）、`go test ./...`、`go run ./cmd/sjtuow apigen` + `git diff --exit-code -- ../web/packages/api/src/gen` 全部退出 `0`。
- **Web 整组**：
  - `vue-tsc --noEmit` 通过；
  - `pnpm --filter @sjtu-ow/styles build` 通过；
  - `pnpm --filter @sjtu-ow/site exec vitest run --maxWorkers=2` 17/17 文件通过（含 `guards.test.ts` 10/10 与 `member-showcase.test.ts`；注：本机重负载下默认高并发曾使 `handle.test.ts`/`personal.test.ts` 出现 5s 冷导入超时，`--maxWorkers=2` 下全部通过）；
  - `pnpm --filter @sjtu-ow/site build` 与 `node budget.mjs` 通过（`BUDGET-OK`：HTML `3268` + CSS `21822` + JS `72617` = `97707` 字节 ≤ 300KB/120KB）；
  - 根级 `vitest run`（`styles.test.mjs` 7/7 + `client.test.ts` 13/13）与 `@sjtu-ow/admin test` 通过。
- **浏览器回归与视觉实测**：
  - `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` 通过（`COMMENTS-BROWSER-CHECK 23/23`、`BROWSER-CHECK-OK`，零 CSP 违规、水合零替换）。
  - 在 `STRICT_CSP=1` 生产构建下以无头 Chrome 分别对接本地 Go 服务（`127.0.0.1:49493`）与含分组/彩色头像桩数据实测 `/members/`（桌面 1280px 浅深色、手机 375px、位置筛选 SPA）及 `/members/<id>/`：动态取色 `--tone-bg` 正常更新（如 `mp-101` `rgb(88, 35, 25)`、`mp-102` `rgb(21, 66, 74)`、`mp-103` `rgb(41, 25, 88)`），`inlineStyles: 0`、`csp: []`、`errors: []`、`overflow: false`。

## 上线

待推送并完成 BeroHost-DE 发版后补记（本轮连同 311 尚未发布的全部改动一并构建发布）。

## 改动文件

- `docs/design-next.md`、`docs/design-details.md`
- `server/internal/accounts/accounts.go`
- `web/packages/styles/input.css`
- `web/apps/site/src/card-tone.ts`
- `web/apps/site/src/components/MemberCard.vue`、`web/apps/site/src/components/MemberWideCard.vue`
- `web/apps/site/src/pages/Members.vue`、`web/apps/site/src/pages/MemberDetail.vue`
- `web/apps/site/src/team-domain.ts`、`web/apps/site/src/member-showcase.test.ts`
- `handoff/rounds/312-f-member-showcase-redesign/{request,report,review}.md`、`handoff/STATUS.md`
