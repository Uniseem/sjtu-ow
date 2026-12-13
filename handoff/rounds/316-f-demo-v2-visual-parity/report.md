# 316 实现报告

## 结论

完成。按用户要求将真实站点的完整视觉底座一次性拉齐至 Demo v2（`sjtu-ow-redesign-demo.html`）：内置同源 `Chakra Petch` 战术数字/英文字体、切换浅色暖纸白与深色冷蓝黑语义色板、升级毛玻璃吸顶顶栏、全局浮卡边框阴影与悬停微浮、首页 Hero 黄金比例与底部毛玻璃数据条、左右分栏战术主打活动大卡及两列校队大卡；全 Web 门禁、前台 `browser-check.mjs` 及实图目视核对全部通过，未部署至正式站。

## 逐条结果

1. **内置同源 `Chakra Petch`（600/700）**：落盘至 `web/apps/site/public/assets/fonts/chakra-petch-{600,700}.woff2`（`10,040` / `9,868` 字节，仅拉丁/数字子集），更新 `THIRD_PARTY_NOTICES.md`（SIL OFL 1.1），在 `input.css` 声明 `@font-face` 并绑定至 `--font-figure`、`--font-numeric` 与 `.c-brand`。
2. **Demo v2 双套语义色板与毛玻璃顶栏**：更新 `web/packages/styles/input.css` 浅色（`#f5f4f0`/`#ffffff`/`#a2352f`/`#e07b18`）与深色（`#0c1018`/`#141b27`/`#1c2535`/`#be443c`/`#f79e2e`）及 `--shadow-card`/`--shadow-card-hover`，同步更新 `web/styles.test.mjs`；`.c-masthead` 升级为 `86%` 半透明底 + `backdrop-filter: blur(14px)` + 底边框。
3. **全局浮卡质感升级**：将 `.c-media`（所有新闻卡与活动卡）以零 DOM 侵入方式升级为 `14px` 圆角、`1px solid var(--color-line)` 边框、多层柔和阴影与悬停 `-2px` 微浮 + 图片微缩放浮卡；`.c-row` 补齐统一浮面底色与过渡。
4. **首页 Hero、主打活动大卡与板块对齐**：收束 `.c-hero` 高度为 `clamp(27rem, 58svh, 36rem)`，新增「成员名录」次按钮，底部 `.c-hero__foot` 升级为半透明毛玻璃数据条；`.c-feature` 升级为左右分栏横向大卡并移除旧深底 `.c-feature .c-status` 白字覆盖，确保浅色白卡与深色暗卡状态对比度清晰；首页新闻改为三列带摘要浮卡网格，战队改为两列浮卡网格。

## 验收输出

- **全 Web 门禁与构建预算**：`cd web && pnpm test` → 退出 `0`（`vue-tsc --noEmit` 零报错、`site` 201/201、根 Vitest 19/19、`admin` 全绿、生产构建与 `budget.mjs` 通过）。
- **前台真浏览器验收**：`cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` → 退出 `0`（`BROWSER-CHECK-OK`）。
- **生产态实图目视核对**（`http://127.0.0.1:3000/` 真实 Go + SSR 联调）：
  - `316-home-dark`、`316-home-light`、`316-members-dark` 均确认 `fontsLoaded: 2`、`inlineStyles: 0`、`overflow: false`；目视检查发现浅色主打活动 `.c-feature .c-status` 旧白字覆盖偏淡，已即时移除并复跑全量构建。

## 设计偏差

无。

## 未完成 / 顺带发现 / 需要确认

- **未部署**：313–316 均已在本地完成并验证，待用户确认后部署至 `BeroHost-DE`。

## 改动文件

- `docs/design-next.md`、`THIRD_PARTY_NOTICES.md`
- `web/apps/site/public/assets/fonts/chakra-petch-{600,700}.woff2`
- `web/packages/styles/input.css`、`web/styles.test.mjs`、`web/apps/site/src/pages/Home.vue`
- `handoff/rounds/316-f-demo-v2-visual-parity/{request,report,review}.md`、`handoff/archive/status-recent-313.md`、`handoff/STATUS.md`
