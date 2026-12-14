# 325 实现报告

## 结论

完成（本轮范围：全站壳 + 首页 + 活动/新闻/成员/战队四个列表页）。自查通过，未部署；正式站仍为 312-e19ec16。

## 逐条结果

1. **设计文档先行**：`docs/design-next.md` 第 9 节加 325 变更记录，文末新增「OW 官网式舞台视觉（325）」11 条（依据、色彩、几何、舞台与接缝、顶栏、首页、栏目页头、卡片、按钮与筛选、主题、页脚、未覆盖范围）。
2. **令牌与主题**：
   - `web/packages/styles/input.css` 新增 `:root.ow-front` 令牌块：浅色舞台语义色、交大红行动色、OW 黄 `--ow-yellow`、海军蓝夜色带令牌、圆角收为 2/3/4px、单档淡阴影、`--masthead-h`、接缝描边色。后台不带 `.ow-front`，`@theme` 与深色块原样保留（`styles.test.mjs` 的调色板与深色块断言照旧通过）。
   - 夜色带令牌映射的选择器加上 `.is-night` 与 `.c-media`，深色舞台和深色卡里的标签、链接、线条自动取夜色值。
   - `server.ts` 的页面外壳改为 `<html lang="zh-Hans" class="ow-front" data-theme="light">`，不再加载 `/theme.js`（文件保留给后台）；`main.ts` 的 `theme-color` 固定为舞台海军蓝。删除前台 `ThemeMenu.vue`、`theme.ts`，`dropdowns.ts` 去掉 `.c-theme`。
3. **全站壳**：
   - 顶栏 `SiteHeader.vue`：悬浮浅色横条（手机距边 8px、桌面 12px，高 56px，4px 圆角），当前导航项交大红字加 3px 底线，加载条贴横条下沿并改为交大红；抽屉下拉自横条右缘，去掉颜色模式。
   - 页脚 `SiteFooter.vue`：最深海军蓝 `#0c111d`，四列链接；底部恢复 320 版的五句站点声明（含「游戏图片版权归暴雪娱乐所有」），去掉间隔号改为间距排列，履行 `THIRD_PARTY_NOTICES.md` 约定的页脚版权标注。
4. **首页** `Home.vue`：满屏首屏（`max(36rem, 100svh)`，从顶栏下方铺起），默认主视觉为 OW2 官网首屏静态图（`public/assets/ow/key-art/heroes-lineup-{1280,2400}.webp`，`srcset`），后台设置首页大图时仍用上传图；底部居中两行大标题、主次按钮、社区数字一行。之后为活动（深色舞台、上下接缝、左图右文主打活动）、新闻（浅色舞台、三张深色卡、「全部新闻」居中次按钮）、战队（深色舞台、每队一块横牌列出阵容常用英雄头像）。删除校徽水印与 `c-upcoming` 等旧结构。
5. **四个列表页**：页头统一为 `c-pagehead--stage is-night`（居中大标题、底部接缝；后台设置栏目横幅时以 38% 透明度铺在海军蓝上），正文在浅色舞台。
   - 活动：报名中的主打活动接在页头同一块深色舞台里（黄牌「报名中」，原可见小标题改为读屏标题），其余活动为深色卡，状态黄牌/墨牌在封面左上，时间在卡底。
   - 新闻：分类筛选移到页头标题下方。
   - 成员：分组与全部成员都改为 OW 英雄名录卡（白色 3px 外框、钢蓝方形头像位、黄牌头衔、底部名牌与位置/段位），去掉 `#001` 编号与取色渐变底；312 要求的「完整展示多选位置与最高段位」保持（未用紧凑模式）。
   - 战队：队员同款名录卡，队长黄牌，常用英雄一行。
6. **组件样式**：在 `@layer components` 末尾新增「Front site」一节（舞台、接缝、顶栏、抽屉、页脚、前台按钮/筛选覆盖、黄牌 `c-plate`、区块与页头标题、首屏、主打活动、深色卡、战队横牌、分组、名录卡、悬停仅图片放大、焦点框），同时删除被替换的旧块（顶栏/搜索框残留、账号区、昼夜场景、抽屉、页脚、页头图片蒙层、双斜切标题标识、分组、取色渐变卡、首屏/统计/主打活动/战队横幅、旧卡片网格与卡片）。`input.css` 由 7151 行变为 6807 行（删除约 1570 行旧样式，新增约 1220 行）。
7. **测试与验收脚本同步**（验收所需修正）：`handle.test.ts`、`shell.test.ts`（无颜色模式菜单、外壳带 `ow-front`）、`member-showcase.test.ts`（名录卡类名、无编号、黄牌头衔）、`content.test.ts`（页头无场景图、黄牌 live 类、Vue SSR 类序无关的匹配）、`guards.test.ts`（示例类改为本轮类名）、`ui.test.ts`（`CPagehead` 夹具：栏目无默认场景、首页为主视觉）、`styles.test.mjs`（脊线图引用随页脚删除，改为断言所有图片地址为绝对地址或 data）、`browser-check.mjs`（颜色模式菜单一项改为「系统深色 + 后台留下的 `ow-theme=dark` 不改变前台色板」）。
8. 素材与说明：`THIRD_PARTY_NOTICES.md` 补 `key-art/` 来源与用途；`.gitignore` 加 `.impeccable/`（设计技能的简报与截图工作文件）。

## 验收输出

本机直接运行（AGENTS 允许本机编译测试）。Node v22.24.0，Go 1.26.12。

- `cd web && pnpm test`：退出码 0。`vue-tsc --noEmit` 通过；`@sjtu-ow/site` `Test Files 15 passed (15)`、`Tests 201 passed (201)`；构建与 `budget.mjs`：`首页壳 gzip：HTML 2788 + CSS 22278 + JS 68252 = 93318 字节（脚本上限 122880，合计上限 307200）`；根 vitest `Tests 19 passed (19)`；`@sjtu-ow/admin` `Tests 9 passed (9)`。（日志中的 `render failed /about/ TypeError: a bug in a component` 是既有的 500 页测试故意制造的错误。）
- `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：退出码 0，`BROWSER-CHECK-OK`。
- 变异：临时把外壳改回 `<html lang="zh-Hans">` 后重建并重跑 `browser-check.mjs`，退出码 1：`✗ 前台色板被深色模式改变: {"attr":null,"front":false,"ground":"rgb(12, 16, 24)","bar":"rgb(245, 247, 250)"}`；已还原并重建。
- Go 段（服务端未改）：`gofmt -l .` 为空，`go vet ./...` 通过，`staticcheck ./...` 通过，`govulncheck ./...` 报「your code doesn't appear to call these vulnerabilities」，`go test ./...` 全部 ok（cached）。
- `impeccable detect --json --changed`：`[]`。
- `impeccable detect --json --viewport 1440x900` 与 `--viewport 390x844` 实时扫描 `/`、`/tournaments/`、`/news/`、`/members/`、`/teams/`：两档均 `0 findings`。
- `impeccable first-viewport http://127.0.0.1:3000/ --thesis .c-hero --action ".c-hero__actions .c-btn--primary"`：1440×900 与 390×844 均为 thesis 100% 在首屏、主按钮完整在首屏且可点击。
- Playwright（本机 Chrome）交互实测：新闻卡悬停 `{"deltaTop":0,"img":"matrix(1.045, 0, 0, 1.045, 0, 0)","shell":"none"}`；手机抽屉展开截图、键盘焦点截图目检（发现深色卡焦点框取了卡内浅粉色，已改为交大红后复验）。
- 本地预览：临时 Go API（`sjtuow migrate` + `seed` + 本轮手写的演示数据，库在 `/tmp/sjtu-ow-preview/`，不进仓库）+ 生产 SSR `http://127.0.0.1:3000/`。1440×900 全页截图逐页目检首页与四个列表页，390×844 目检首页与成员页；文章详情、活动详情、成员主页、登录、关于页目检无破相（仍为旧版式）。

## 设计偏差

- 与 324 的「去除所有小字」：新闻/活动卡底部保留分类与日期（14px）、页脚底部恢复五句站点声明（14px）。前者是官网卡片的常规信息，后者是 313 约定的版权标注义务；均写入 design-next 325 第 7、10 条。
- 312 的「取色渐变名片」被 325 的名录卡取代（design-next 325 第 7 条），取色脚本 `card-tone.ts` 仍供成员主页横幅使用。
- 新闻分类筛选在没有分类时仍显示单个「全部」（保持原行为与测试）。

## 未完成 / 顺带发现 / 需要确认

- **需要确认**：活动默认封面仍是 313 自绘的 20 款几何矢量图，和真实主视觉放在一起显得像占位图。可考虑改用官方海报或在后台为活动上传封面；属素材决策，本轮未动。
- **需要确认**：栏目页头未设横幅时为纯海军蓝。后台「全站设置」可以为四个栏目上传横幅，上传后自动铺在页头。
- 详情页、账号与个人中心、错误页仍是旧版式（继承了新色板与圆角），按用户约定待本轮验收后再做。
- 更正：本轮开场我说首页战队区与「战队 2」是写死的假数据。查 311 设计后确认战队页按用户决定就是静态数据（`data/teams.ts`），不是缺陷。
- `README` 中「编译和检查先在测试机运行」的老说法与 AGENTS「可在本机直接运行」不一致，本轮按 AGENTS 本机运行，未改文档。

## 改动文件

- 设计与说明：`docs/design-next.md`、`docs/pitfalls.md`、`THIRD_PARTY_NOTICES.md`、`.gitignore`
- 样式：`web/packages/styles/input.css`、`web/styles.test.mjs`
- 外壳与主题：`web/apps/site/server.ts`、`web/apps/site/src/main.ts`、`web/apps/site/src/dropdowns.ts`；删除 `web/apps/site/src/components/ThemeMenu.vue`、`web/apps/site/src/theme.ts`
- 组件与页面：`web/apps/site/src/components/{SiteHeader,SiteFooter,MemberCard,MemberWideCard}.vue`、`web/apps/site/src/pages/{Home,Tournaments,News,Members,Teams}.vue`、`web/packages/ui/src/CPagehead.vue`、`web/packages/shared/src/pictures.ts`
- 素材：`web/apps/site/public/assets/ow/key-art/heroes-lineup-1280.webp`、`heroes-lineup-2400.webp`
- 测试与验收：`web/apps/site/browser-check.mjs`、`web/apps/site/src/{handle,shell,member-showcase,content,guards,ui}.test.ts`
- 轮次：`handoff/rounds/325-f-ow-stage-language/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-314.md`
