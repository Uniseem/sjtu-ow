# 314 复核结果

## 结论

自查；通过。

## 验证记录

1. **对照设计原文与安全边界逐项核对**：
   - 核对 `docs/design-next.md` 第 7.9、7.11、7.12 条与 `docs/design-details.md` 第 4 章：本轮删减的均属复述标题/标签/状态的冗余小字、空闲常驻教学提示、伪荣誉胶囊与伪编号；所有必要的法律声明（非交大官网与暴雪版权）、注册协议与跨境存储勾选、邮箱可见范围、待验证邮箱提示、专属日历地址防外泄警告、本地/对象存储备份保留期清理后果、账号注销不可恢复说明、报名资料前置条件、8 秒无脚本横幅及 `Shift+右键` 原生菜单提示均逐一核实保留。
   - 核对第 313 轮用户拍板的全部特征（首页大尺寸双层旋转交大校徽、昼夜天际线场景、55 英雄头像 / 24 官方海报 / 20 战术活动封面回退库、`1:1` 方形头像端置 + 主色渐变 `mask-image` 卡片）：均完整保留。
   - 核对 `guards.test.ts` 与 `admin/src/guards.test.ts`：自动保存空闲隐藏采用原生 HTML `:hidden` 属性而非 `v-show`，保持全站零 `:style` / `style=""` 内联样式、零 Tailwind 色板类、零未知 `c-*`/`l-*`/`b-*` 类。
2. **变异测试（「拆掉就会红」）**：
   - 执行 `scratch/mutate-314.mjs`：分别破坏 `MemberDetail.vue` 联系方式类型枚举兜底、`Teams.vue` 去除虚构 `I-01` 编号及 `CCommentComposer.vue` 去除重复审校小字，三次均被 `vitest` 捕获红灯（`exit=1`），恢复后重跑整组全绿。
3. **整组、真浏览器、检测器与截图复验**：
   - `sh scripts/check.sh` 退出码 `0`（Go 全套、`apigen`、Web `typecheck`、`site` `240/240`、根级 `20/20`、`admin` `26/26`、首页壳 gzip `98,542` 字节 `BUDGET-OK`）。
   - `web/apps/site/browser-check.mjs`（含评论 `23/23`）与 `web/apps/admin/browser-check.mjs`（`33/33`）均退出码 `0`。
   - `impeccable detect --cdp` 80 组实时 DOM 复验确认 `web/` 53 处真实质量告警全部清零；9 张 `STRICT_CSP=1` 亮/暗/`375px` 实拍截图人工逐张核验无截断残句、无空面板横条、无水平溢出、无坏图与无控制台报错。

## 发现的问题

- **自查中发现并已当轮修复**：
  1. 首次看图检查 `prod-member-detail-dark.png` 发现：① 本人资料已填满时 `data-owner-panel` 仍包裹 `.c-panel`，导致单颗 `[编辑资料]` 按钮右侧拖出近千像素空面板；② `.c-row--plain` 网格首列 `1fr` 将 `<span class="c-tag">QQ</span>` 撑成通栏宽条。已改为仅在有缺项提示时加 `.c-panel`，并将标签与号码共同放入 `.c-row__main.flex.items-center.gap-3`，复拍截图确认紧邻对齐。
  2. 首次看图检查 `prod-tournaments-dark.png` 发现 `报名中` 分组内仅带 `仅限交大` 的卡片在标题上方多出一行 `c-media__meta`，导致同行相邻卡片标题高度错位 `24px`。已将 `报名中` 分组的 `参加条件：仅限交大` 收归下方时间事实列表，复拍确认同行卡片标题像素级水平对齐。
- **建议后续关注（非本轮范围）**：
  - 冻结旧站 `static/css/error.css` 在系统深色模式下的主按钮文字颜色（`var(--color-surface)`）对比度偏低，待旧站解冻或用户授权后可改为纯白 `#ffffff`。

## 判断里最没把握的

- 静态校队页（`web/apps/site/src/data/teams.ts`）目前已清空非真实荣誉的占位胶囊（`honors: []`），模板保留了 `v-if="squad.honors.length"` 渲染逻辑；后续社团补充真实赛事名次后直接填入数组即可自动展示。

## 文档更新

- `docs/design-next.md`：更新第 7.11 条界面删减细则与第 9 节变更记录（314）。
- `docs/design-details.md`：更新第 4.2、4.4、4.6 节成员海报卡窄屏规则、列表去重与个人主页联系方式紧邻排布说明。
- `handoff/STATUS.md` 与 `handoff/archive/status-recent-311.md`：更新头部当前状态、前台迁移 314 摘要与最近 3 轮列表，将 311 移入历史归档。
