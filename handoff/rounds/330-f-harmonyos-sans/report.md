# 330 实现报告

## 结论

完成。自查通过，未部署；正式站仍为 312-e19ec16。

## 逐条结果

1. **许可证**：核对 HarmonyOS Sans Fonts License Agreement（OpenHarmony 官方仓库 `LICENSE_Fonts`），允许嵌入未修改副本，条件为显著注明、不得修改、不得单独分发、保留协议。据此只用官方字体包原始 TTF（不子集化、不转 woff2），页脚加「字体使用 HarmonyOS Sans」，`harmonyos/LICENSE.txt` 随字体，`THIRD_PARTY_NOTICES.md` 用 HarmonyOS Sans 条目替换 Chakra Petch 条目。
2. **文件**：`web/apps/site/public/assets/fonts/harmonyos/` 下 Latin Regular/Medium/Semibold/Bold 与 SC Regular/Bold（字体内部版本 2.400），删除 `chakra-petch-{600,700}.woff2`。
3. **样式**：`input.css` 换成 8 条 `@font-face`（每档字重各一条 Latin、一条 SC，同名同字重；拉丁/数字/西文标点与汉字/中文标点用 `unicode-range` 分开，`local()` 优先），`--font-body` 改为 `var(--font-harmony), var(--font-fallback)`，`--font-numeric`/`--font-figure` 跟随正文；后台共用同一份样式。`error.css` 同样换成 400/600/700 三档；维护页内联副本重新生成（不含 `@font-face`，字体栈里仍列出本机名）。`server.ts` 本地静态服务补 `.ttf` 类型。
4. **踩坑**：第一版给 SC 文件写了字重区间（`100 500`、`600 900`），Chrome 只把描述符完全相同的 `unicode-range` 字体拼成一组，结果汉字一直没有加载 SC 文件、退回系统字体（`document.fonts.load` 对汉字返回空）。改为每档字重都同时声明 Latin 与 SC 两条后，汉字正常加载；同一个文件声明在两档字重里也只请求一次。
5. **测试**：`styles.test.mjs` 钉住 6 个文件的 SHA-256、检查许可证文件、样式表里的字体地址只能是这 6 个文件、不再出现 Chakra Petch 和 woff2、正文字体栈；`shell.test.ts` 检查页脚声明。

## 验收输出

本机运行，Node v22.24.0。

- `cd web && pnpm test`：退出码 0。站点 `Tests 201 passed (201)`；`首页壳 gzip：HTML 2847 + CSS 25879 + JS 68354 = 97080 字节`；根 `Tests 23 passed (23)`；后台 `Tests 9 passed (9)`。
- `node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：退出码 0，`BROWSER-CHECK-OK`。
- 变异：给 `HarmonyOS_Sans_Regular.ttf` 末尾追加 1 字节 → 测试报「is not the official file」，已还原（哈希复核一致）。
- 浏览器实测：首页请求 Latin Regular/Semibold/Bold 与 SC Regular/Bold 全部 200；`document.fonts` 中 400/600/700 两类字体均为 loaded；画布测宽与系统字体不同。后台（`/admin/`）与 404 页同样加载 HarmonyOS 文件，计算字体栈首位为 `HarmonyOS Sans Web`。
- `impeccable detect --json --changed`：`[]`；`/`、`/members/`、`/news/cup-2026-open/` 两档视口 `0 findings`。
- 截图目检：首屏标题与按钮、成员名片。
- 服务端未改，Go 段未重跑（CI 覆盖）。

## 需要知道

- 首次访问要下载约 17 MB 中文字体（gzip 实测约 11 MB），之后按 `/assets/` 一年缓存；Caddy 每次现场压缩 8 MB 文件会占用一些服务器 CPU。若部署后发现负载高，可在镜像构建时给字体生成预压缩副本并开启 `precompressed`（传输编码，不改字体本身）。
- 仓库增加约 17.5 MB 二进制文件。

## 改动文件

- `THIRD_PARTY_NOTICES.md`、`docs/design-next.md`
- `web/apps/site/public/assets/fonts/harmonyos/*`（新增）、`web/apps/site/public/assets/fonts/chakra-petch-*.woff2`（删除）
- `web/packages/styles/{input,error}.css`、`deploy/error_pages_new/maintenance.html`、`web/apps/site/server.ts`、`web/apps/site/src/components/SiteFooter.vue`
- `web/styles.test.mjs`、`web/apps/site/src/shell.test.ts`
- `handoff/rounds/330-f-harmonyos-sans/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-327.md`
