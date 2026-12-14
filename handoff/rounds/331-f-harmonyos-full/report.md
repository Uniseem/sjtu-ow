# 331 实现报告

## 结论

完成。自查通过，未部署；正式站仍为 312-e19ec16。

## 逐条结果

1. **核对官方包**：`HarmonyOS-Sans.zip` 与 `HarmonyOS-Sans-v3.zip` 都只有静态字重（各 7 档），没有可变字重文件；v3 包另附 `LICENSE.txt`（与 330 收录的 OpenHarmony `LICENSE_Fonts` 只差行尾空格，且文件尾部填充了空字节，故继续用干净的文本版）。v3 包中与 330 已收录的 6 个文件哈希完全一致。
2. **收录全量**：新增 SC Thin/Light/Medium/Semibold/Black 与 Latin Thin/Light/Black，`harmonyos/` 共 14 个原始 TTF + 许可证（约 58 MB）。
3. **样式**：`input.css` 与 `error.css` 都改为 7 档 × 2（Latin + SC）共 14 条 `@font-face`，100/300/400/500/600/700/900 各用对应文件，`local()` 名逐个对照字体内部名（14 个全部匹配）。
4. **测试**：哈希钉住 14 个文件；新增断言「样式表声明的文件集合 = 全部钉住的文件」，少声明一档即失败。

## 验收输出

本机运行，Node v22.24.0。

- `cd web && pnpm test`：退出码 0。站点 `Tests 201 passed (201)`；`首页壳 gzip：HTML 2847 + CSS 26016 + JS 68342 = 97205 字节`；根 `Tests 23 passed (23)`；后台 `Tests 9 passed (9)`。
- `node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：退出码 0，`BROWSER-CHECK-OK`。
- 变异：删掉 SC Medium 的 `@font-face` → 字体测试失败，已还原并复跑通过。
- 浏览器实测（请求均 200）：首页加载 Latin/SC 的 Regular、Semibold、Bold（400/600/700 两类全部 loaded）；个人中心另加载 SC Medium（500）；后台加载 Latin/SC Medium 等。500/600 档汉字确实用上 Medium/Semibold，不再借用 Regular/Bold。
- `impeccable detect --json --changed`：`[]`。
- 服务端未改，Go 段未重跑（CI 覆盖）。

## 需要知道

- 首页首访中文字体约 25 MB（3 档，gzip 约 17 MB），比 330 多一档；之后长期缓存。未用到的字重（Thin、Light、Black）不会被下载，只占仓库与镜像体积。
- 仓库字体目录约 58 MB。

## 改动文件

- `web/apps/site/public/assets/fonts/harmonyos/*`（新增 8 个文件）
- `web/packages/styles/{input,error}.css`、`web/styles.test.mjs`
- `THIRD_PARTY_NOTICES.md`、`docs/design-next.md`
- `handoff/rounds/331-f-harmonyos-full/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-328.md`
