# 326 实现报告

## 结论

完成（本轮范围）。自查通过，未部署；正式站仍为 312-e19ec16。

## 逐条结果

1. **设计文档先行**：`docs/design-next.md` 第 9 节加 326 变更记录，文末新增「游戏名片、官方段位徽章与按钮精修（326）」7 条；实现中把栏目页头标题改为左对齐（配合右侧英雄图），已同步写进第 4 条。
2. **官方素材**（`web/apps/site/public/assets/ow/`）：
   - `ranks/`：段位徽章 9 档（青铜、白银、黄金、白金、翡翠、钻石、大师、宗师、英杰）与段数翼章 1–5，取自官网生涯页 `static.playoverwatch.com`，无损转 WebP（共 136 KB）。
   - `roles/`：坦克、输出、支援、开放 4 个位置图标，原样收录的官方 SVG，以 CSS 遮罩使用、随文字着色。
   - `banners/`：官网英雄页 10 张 2600 宽英雄横幅转 1200 宽 WebP（名片与成员主页底图），其中 4 张另转 2400 宽（栏目页头）；共 376 KB。
   - 删除 313 自绘的 20 张 `tactical/*.svg`；`THIRD_PARTY_NOTICES.md` 补来源、用途与移除说明。
3. **共享函数与组件**：`packages/shared/src/pictures.ts` 新增 `heroBanner`、`SECTION_BANNERS`、`rankEmblem`、`rankDivisionWing`，活动默认封面改为官方海报（与文章错开分配）；新增 `packages/ui/src/CRankEmblem.vue`（小号：徽章 + 段数；大号：徽章 + 段位名 + 官方段数翼章；前 500 为文字牌；过期降透明度并在提示里写明）；`CPagehead.vue` 栏目默认图改为官方英雄横幅。
4. **成员名片**：新增 `components/MemberNameCard.vue`，取代 `MemberCard.vue`、`MemberWideCard.vue`（已删除）。英雄横幅底图、白框方形头像、称号（第一个头衔/分组，多个时 `+N`）、昵称、位置图标 + 官方段位徽章 + 段数；主位置高亮、全能前置开放图标、没有段位的位置只显示图标。分组名片两列较高，全部成员三列紧凑，手机一列。位置筛选的图标也换成官方图标。
5. **成员主页页头**（`pages/MemberDetail.vue`）：生涯页式整幅舞台——同一张英雄横幅、白框大头像、分组与黄牌头衔、昵称、宣言；下方三栏位置段位（官方大徽章 + 段位名 + 段数翼章，主位置黄牌，未选位置变暗，未定级显示文字）与文章数；手机改为每个位置一行。游戏 ID 行的段位改为位置图标 + 官方徽章。删除不再使用的取色脚本 `card-tone.ts` 及其测试与 `c-tone-hue`/`c-stage--member` 等样式。
6. **美术图**：活动默认封面为官方海报；活动/新闻/战队/成员页头默认分别为猎空、雾子、莱因哈特、天使的官方横幅，标题与新闻分类左对齐，左侧与底部渐隐到海军蓝。
7. **按钮与控件**（`.ow-front`）：主/次/危险/文字按钮、图标按钮、分段筛选、分页、导航各自的悬停、按下、键盘焦点（浅色舞台红、深色区域白）、禁用状态；箭头悬停右移 3px（返回箭头左移）；表单 `aria-busy` 时提交按钮前出现转圈；导航悬停出现自中间展开的灰色短线；减少动态效果时箭头不动、转圈静止。
8. **战队与首页**：队员卡头像右下角、首页战队横牌头像右下角加官方位置徽标；队员卡下方的位置标签去掉重复图标。
9. **测试**：`member-showcase.test.ts`（名片、官方徽章、生涯页头；删除取色测试）、`ui.test.ts`（官方素材存在性、前 500/未定级、活动默认封面、页头夹具）、`styles.test.mjs`（新增「按钮箭头选择器与图标首笔一致」守护）。

## 验收输出

本机运行，Node v22.24.0，Go 1.26.12。

- `cd web && pnpm test`：退出码 0。站点 `Tests 198 passed (198)`（较 325 少 3 条取色测试）；`首页壳 gzip：HTML 2840 + CSS 23571 + JS 68334 = 94745 字节`；根 `Tests 20 passed (20)`；后台 `Tests 9 passed (9)`。
- `node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：退出码 0，`BROWSER-CHECK-OK`。
- 变异 1：把 `白金` 映射改到黄金徽章，`member-showcase.test.ts` 2 条变红（`Tests 2 failed | 5 passed`），已还原。
- 变异 2：把 `arrow-right` 首笔改成 `M3 12h16`，`styles.test.mjs` 新守护变红，已还原（`git diff --stat icons.ts` 为空）。
- Playwright 实测（本机 Chrome）：首屏主按钮静止 `rgb(162, 53, 47)` / 悬停 `rgb(181, 59, 52)` 加深投影 / 按下 `rgb(138, 43, 38)` 内阴影；次按钮静止白 / 悬停 `rgb(246, 248, 251)` / 按下 `rgb(233, 237, 244)`；悬停箭头 `matrix(1, 0, 0, 1, 3, 0)`，减少动态效果下为 `none`；首屏按钮键盘焦点描边 `rgb(255, 255, 255)`，顶栏「注册」焦点描边交大红；导航悬停短线 `scaleX(1)`。
- Go 段（服务端未改）：`gofmt -l .` 为空、`go vet ./...`、`staticcheck ./...` 通过，`go test ./...` 15 个包 ok；`govulncheck` 本轮未重跑（服务端无改动，CI 覆盖）。
- `impeccable detect --json --changed`：`[]`；`/`、`/tournaments/`、`/news/`、`/members/`、`/members/5/`、`/teams/` 在 1440×900 与 390×844 实时扫描均 `0 findings`。
- 截图目检：1440×900 成员页、成员主页、活动页、首页、战队页；390×844 成员页与成员主页（发现手机端段位四栏过空，改为每位置一行后复验）。

## 设计偏差

- 我在提问里写了「上传了背景就用自己的」，但成员没有自定义名片背景的字段，本轮按成员编号分配官方横幅；如需要自选背景，需后端加字段（未开 BE 条目，等用户决定）。
- 栏目页头标题由 325 的居中改为左对齐，已写入 design-next 326 第 4 条。

## 未完成 / 顺带发现 / 需要确认

- 本地演示库里我手写的段位用了 0 表示「没填」，系统把 0 当作青铜 5（这是对的，测试也这样要求）；已把演示数据改成空值，正式数据不受影响。
- 文章与活动详情页、账号与个人中心仍为旧版式（已继承按钮与控件状态）。

## 改动文件

- 设计与说明：`docs/design-next.md`、`THIRD_PARTY_NOTICES.md`
- 素材：新增 `web/apps/site/public/assets/ow/{ranks,roles,banners}/`；删除 `web/apps/site/public/assets/ow/tactical/`
- 共享与组件：`web/packages/shared/src/pictures.ts`、`web/packages/ui/src/{CPagehead,CRankEmblem}.vue`
- 页面与组件：`web/apps/site/src/components/MemberNameCard.vue`（新增）；删除 `components/MemberCard.vue`、`components/MemberWideCard.vue`、`card-tone.ts`；`pages/{Members,MemberDetail,Teams,Home}.vue`
- 样式：`web/packages/styles/input.css`
- 测试：`web/apps/site/src/{member-showcase,ui}.test.ts`、`web/styles.test.mjs`
- 轮次：`handoff/rounds/326-f-namecard-and-detail-craft/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-315.md`
