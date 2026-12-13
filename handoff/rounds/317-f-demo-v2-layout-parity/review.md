# 317-f-demo-v2-layout-parity · Review

- **日期**：2026-12-13
- **结论**：通过

## 核查要点

1. **视觉与 Demo v2 一致性**：实机比对 6 张截图（首页暗/浅 + 战队/活动/成员/新闻暗色），此前指出的 6 项结构落差（Hero 外挂 2 列条、`.c-feature` 右侧空洞、首页新闻 3+1 孤卡、`/teams/` 与 `/members/` 左侧 15rem 空侧栏、旧下划线 Tab、120rem 过宽容器）已全部根除。
2. **CSP 与安全边界**：全站零 `:style` / `style=""` 内联样式（实机检测 `inlineStyles: 0`），无外部字体或 CDN 请求，仅使用真实后端接口已有字段。
3. **测试与兼容性**：`pnpm test`（含 `ui.test.ts` 73 项、`guards.test.ts`、`styles.test.mjs`、预算门禁）与 `site/browser-check.mjs` 全绿。
4. **文档与流程**：`docs/design-next.md` 先行更新，未触碰旧站 Django 代码与生产环境。
