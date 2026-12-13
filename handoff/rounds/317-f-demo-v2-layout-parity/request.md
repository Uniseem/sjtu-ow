# 317-f-demo-v2-layout-parity · Request

- **日期**：2026-12-13
- **轮次类型**：前端视觉与页面骨架对齐（Demo v2 全页 1:1 复刻）
- **背景与用户反馈**：用户实机查看 316 轮次后的本地预览（`http://127.0.0.1:3000/` 及 `/teams/`、`/tournaments/`、`/members/`、`/news/`）后指出「你这个还是和 demo 差距很大啊」。经逐页同屏对比 Demo v2（`sjtu-ow-redesign-demo.html`）与线上实机截图，定位出 6 项结构级视觉差距：
  1. **首页 Hero 统计栏**：实际页的 `.c-hero__foot` 贴在 Hero 底部外缘且仅 2 列左挤，缺少 Demo v2 的「Hero 内嵌圆角毛玻璃 3 列带竖分割线数据卡（注册成员 / 战队 / 社区已成立）」与 Hero 副标题。
  2. **首页特色活动卡 `.c-feature` 与活动页首推**：实际页右侧仅有 3 行零散文字导致大片空黑，且活动页「报名中」未设主推大横卡；Demo v2 左侧封面带左上角悬浮毛玻璃状态徽章（含橙色脉冲点），右侧为完整三段式（标题 + 简述 / 3 列时间与人数 / 底部说明与红色「查看详情 →」按钮）。
  3. **首页新闻数量与卡片底部对齐**：实际页显示 4 篇导致 3+1 孤卡；应截断为 3 篇正好铺满 1 行，且 `.c-media__byline` 底部带细分割线统一贴底对齐。
  4. **战队页与成员页 `.c-group` 左侧 15rem 死留白侧栏**：旧 `.c-group` 桌面端采用 `15rem 1fr` 左右分栏，导致左侧大片死黑留白、右侧卡片被挤压变形；Demo v2 全部采用**通栏水平小节头（底部分割线，标题+徽章+简介在左，荣誉/筛选在右）+ 通栏多列网格**（战队 3 列带 `#1`~`#5` 序号徽章，成员骨干 3–4 列海报卡 + 全部成员宽卡）。
  5. **筛选栏 `.c-tabs` 与导航激活态**：实际页仍为旧下划线文字链接；Demo v2 采用圆角胶囊按钮（选中态交大红实底白字，未选态表面色+边框）与导航栏圆角胶囊激活态。
  6. **全站容器宽度与页脚分割线**：容器统一收敛为 `72rem`（对齐 Demo v2 `max-w-6xl`），页脚顶部以红橙渐变细线替代旧山脊遮罩。

## 本轮改动范围

- `docs/design-next.md`：记录 317 轮次全站骨架对齐规格。
- `web/packages/styles/input.css`：更新 `.l-container`、`.c-nav`、`.c-hero` / `.c-hero__foot` / `.c-stats`、`.c-feature`、`.c-tabs`、`.c-group`、`.c-mgrid`、`.c-media__byline`、`.c-squad-banner`、`.c-footer`。
- `web/apps/site/src/pages/Home.vue`、`Teams.vue`、`Tournaments.vue`、`Members.vue`、`News.vue`：同步结构级布局与真实字段展示。
- 严格遵守 `style-src 'self'`（零内联样式）、不改动后端 Go API、不改动旧站 Django 代码、不部署生产。

## 验收标准

1. `cd web && pnpm test` 全绿（含 `styles.test.mjs`、`guards.test.ts`、`ui.test.ts`、`content.test.ts`、`build` 与预算检查）。
2. `web/apps/site/browser-check.mjs` 全绿。
3. 重启本地预览 `http://127.0.0.1:3000/`，截取 `/`, `/teams/`, `/tournaments/`, `/members/`, `/news/` 的暗色与浅色截图并与 Demo v2 人工肉眼复核无明显结构落差。
4. 双推 `origin` + `gitlab` 并确认精确提交 SHA 的 GitHub Actions CI 全绿。
