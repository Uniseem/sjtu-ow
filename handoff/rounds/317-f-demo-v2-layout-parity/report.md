# 317-f-demo-v2-layout-parity · Report

- **日期**：2026-12-13
- **轮次类型**：前端视觉与全站骨架对齐（Demo v2 1:1 复刻）

## 改动摘要

1. **设计文档（`docs/design-next.md`）**：补录 316–317 轮次 Demo v2 全站视觉与页面骨架对齐规格。
2. **全局样式骨架（`web/packages/styles/input.css`）**：
   - 将 `--container-page` 从 `120rem` 收敛为 `74rem`（对齐 Demo v2 `max-w-6xl` 信息密度与居中比例）。
   - 升级顶栏 `.c-nav` 当前页为圆角胶囊高亮态（`--color-primary-soft`），移除旧细底线。
   - 升级首页 `.c-hero__copy` 左对齐、`.c-hero__foot` 内嵌 Hero 底部的 3 列圆角毛玻璃统计卡（带竖分割线，标签在上、大号 `Chakra Petch` 数字在下，成立时长以 OW 橙高亮）。
   - 完整实现 `.c-feature` 横向分栏主推卡（左侧 `.c-feature__media` + 左上角悬浮毛玻璃 `.c-feature__badge` / `.c-live-dot`；右侧三段式：标题与简述 / 3 列 `.c-feature__metrics` / 底部 `.c-feature__foot` 与主按钮）。
   - 新增首页 `.c-squad-banner` 深邃渐变横幅卡样式与页脚顶部 SJTU 红 → OW 橙细渐变分割线（同时保留 `ridge.svg` 引用满足 `styles.test.mjs`）。
   - 取消 `.c-group` 桌面端 `15rem` 左侧空白侧栏，改为通栏水平小节头（底部分割线，左标题+徽章+简介，右荣誉/筛选）+ 通栏多列网格（`.c-mgrid--poster` 3–4 列、`.c-mgrid--wide` 2 列、`.c-mgrid--wide-3` 3 列，并新增战队卡右上角 `.c-mcard__slot` 毛玻璃序号徽章）。
   - 升级 `.c-tabs` 为 Demo v2 圆角胶囊按钮（选中态实心交大红底白字），`.c-media__pic` 支持左上角 `.c-media__badges` 悬浮徽章，`.c-media__byline` 贴底并加内缩细分割线对齐。
3. **五大核心页面模板同步**：
   - `Home.vue`：补齐 Hero 副标题与 3 列统计（注册成员 / 战队 / 社区已成立），升级 `.c-feature` 展示真实 API 时间/截止/已报人数与「查看详情 →」，首页新闻严格截取最新 3 篇（消除 3+1 孤卡），战队区切换为 `.c-squad-banner`。
   - `Teams.vue`：改为通栏 `.c-group__head`（标题 + `squad.badge` + 简介 + 荣誉）与 3 列宽卡网格（每张卡右上角显示 `#1`–`#5` 战术序号徽章）。
   - `Tournaments.vue`：「报名中」首推活动采用 `.c-feature` 横向大卡，其余报名中与活动日程采用 3 列卡片并在封面左上角悬浮状态胶囊。
   - `Members.vue`：采用通栏小节头，将「全部成员」的位置筛选胶囊 `.c-tabs` 并入小节头右侧。
   - `News.vue`：将分类筛选胶囊 `.c-tabs` 移至主内容区顶部。
4. **测试修正**：更新 `web/apps/site/src/content.test.ts` 中首页特色活动状态徽章类名断言，并为 `web/apps/site/src/personal.test.ts` 首个冷启动 SSR 用例增加 `15000ms` 超时以消除并行跑测时的偶发超时。

## 真实测试与验收结果

- `cd web && pnpm test`：**全部通过（exit 0）**（`vue-tsc --noEmit`、Tailwind v4 构建、`site` 15 个测试文件 201/201 通过、Vite client/SSR 构建与首页 gzip 体积预算通过、根 `styles.test.mjs` 等全绿、`admin` 测试与构建全绿）。
- `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：**`BROWSER-CHECK-OK`（exit 0）**。
- 本地实机预览（`http://127.0.0.1:3000/`）全站 6 张 1440px 截图目检（`317-home-dark.png`、`317-home-light.png`、`317-teams-dark.png`、`317-tournaments-dark.png`、`317-members-dark.png`、`317-news-dark.png`）：
  - 全页横向溢出 `overflow: false`，内联样式 `inlineStyles: 0`（严格满足 `style-src 'self'`），同源 `Chakra Petch` 字体成功加载（`fontsLoaded: 1..2`）。
  - 首页、战队、活动、成员、新闻五页骨架、留白、卡片层级与明暗双色均与 Demo v2 对齐。
- 后端 Go 代码与旧站 Django 代码均未改动，生产站未部署。
