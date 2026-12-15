# 353 放宽文章阅读面板、消除首段顶部巨幅留白、实现置顶切换时斜线位置与颜色的零突变连续缓动

## 背景

用户预览 352 后给出截图与三点明确反馈：

1. **文章阅读框太窄**：「这里有问题，是不是太窄了，看着很难受」——346/347 将 `--measure` 限制在 `40rem`、`.c-reading > .c-article` 限制在 `45rem`（`720px`，扣除左右 `3.5rem × 2` 内边距后正文仅剩 `38rem = 608px`），带目录总宽也远小于全站统一容器 `--container-page: 74rem`（`1184px`），导致文章白卡两侧悬空过宽、与上方页头标题左边缘脱节。
2. **文字到白框顶边空白过大**：「而且为什么文字到这个框最上面空白这么大」——`.c-article` 自身有 `padding-top: 3rem`（`48px`），而 346 轮写的 `.ow-front .c-prose h2 { margin: var(--fs-48) 0 var(--fs-16); }` 优先级高于 `.c-prose > :first-child { margin-top: 0 }`，在首行标题上又叠加了 `48px` 外边距（合计 `96px` 空白）；独立说明页 `.c-sheet` 还叠加了 `.c-article .c-prose { margin-top: 3rem }`。
3. **置顶状态下跨页切换斜线先突变再改方向，且缺少颜色缓动**：「不同页面切换时，如果所在界面是置顶状态，我希望那个斜线是真正的缓动渐变过去（包括颜色），而不是突变后再改变方向。如果不是置顶的状态就按现在的方法处理」——
   - 各页面页头自然高度不同（如新闻页带分类栏约 `354px`，战队/活动/成员页约 `284px`，文章封面约 `388px`，成员主页约 `464px`），旧实现切换路由时页头高度在第 0 帧瞬时跳变约 `70px–180px`，导致斜线先上下瞬移再翻转角度；
   - 斜线下方幕布底色（如新闻浅钢灰 `#edf0f5` ↔ 战队深藏青 `#0d1322` ↔ 活动主推深蓝 `#151c2e`）以及斜线高光色在第 0 帧直接硬切，没有随斜线一起做颜色渐变；
   - 部分站内链接（文章卡片、面包屑、关于页标签、页脚链接）未走 SPA 路由，触发整页刷新快照。

## 本轮范围

**做什么**：

1. **重构文章与阅读面板版心及首元素间距**：
   - 带目录（`.c-reading--toc` 在 `≥1280px`）：整体对齐全站 `--container-page`（`74rem = 1184px`），左侧正文白卡拓宽至约 `55rem`（`880px`）+ `2rem` 间距 + `17rem`（`272px`）右侧目录，与上方页头版心左右齐平；白卡内部 `.c-prose` 及子块取消窄宽度锁死，自然铺满卡片内边距范围。
   - 无目录文章与说明页（`.c-reading:not(.c-reading--toc)`、`.c-sheet`）：白卡放宽至 `58rem`（`928px`），消除压抑感。
   - 收紧白卡顶部内边距（桌面 `2.25rem 2.75rem 2.75rem`、移动 `1.5rem 1.25rem 2rem`），并强制 `.ow-front .c-prose { margin-top: 0 }` 与 `.ow-front .c-prose > :first-child { margin-top: 0 }`（以及首元素嵌套首子节点零顶距），消除 `96px+` 顶部空洞。
2. **置顶状态（`scrollY ≤ 8px`）零突变斜线位置 + 角度 + 颜色同步缓动**：
   - 新增 `@property` 注册 `--curtain-offset`（`<length>`）、`--seam-color`（`<color>`）、`--seam-glint-color`（`<color>`）、`--curtain-top-bg`（`<color>`）。
   - 为各栏目赋予专属斜线高光主色与流光色（活动琥珀金、新闻冰钴蓝、战队竞技橙、成员交大绯红、文章珊瑚红、成员主页青碧等），并由 `--curtain-top-bg` 统一驱动斜线紧邻下方的幕布底色（浅钢灰 `#edf0f5` / 战队深蓝黑 `#0d1322` / 活动主推深藏青 `#151c2e`）。
   - 在 `entry-client.ts` 将站内同源普通 `<a href>` 点击统一接入 Vue Router SPA 导航（保持 `leave.ts` 捕获阶段未保存拦截、外部链接、下载、同页 `#hash` 锚点及 `/api`、`/admin`、`/accounts/logout` 原行为不变）。
   - 在 `App.vue` 监听新页面组件 `@vue:mounted`（浏览器首帧绘制前）：
     - **若切换前处于置顶状态（`window.scrollY ≤ 8`）**且前后页均含 `.c-curtain`：实测前后页头自然高度差 $\Delta = H_{\text{old}} - H_{\text{new}}$，通过 `--curtain-offset: Δ -> 0px`（配合页头 `max(0px, var(--curtain-offset))` 底补白与幕布 `min(0px, var(--curtain-offset))` 顶偏移，满足恒等式 $\max(0,\delta)+\min(0,\delta)=\delta$）锁定第 0 帧斜线左右端点视口纵坐标 $(Y_L, Y_R)$ 与旧页 **0px 误差**，同时将 `--seam-l`、`--seam-r`、`--seam-color`、`--seam-glint-color`、`--curtain-top-bg` 从旧页实时计算值沿同一非线性曲线平滑渐变至新页目标值。
     - **若切换前非置顶状态（`window.scrollY > 8`）**：保持现有滚回顶部并按常规斜线状态过渡的处理方式不变。
3. **测试与浏览器逐帧实测**：
   - 更新/新增单元测试与变异验证；在无头 Chrome 中截取改后文章页/关于页核对版心与顶部间距，并在置顶态与非置顶态下逐帧采样切换前、切换后第 1 帧（`t≈25ms`）、中点（`t≈320ms`）与终态的斜线端点视口 `Y` 坐标及计算颜色 RGB 值，确认置顶态 0 突变连续渐变、非置顶态保持原逻辑。

**明确不做什么**：

- 不改后端 Go 代码、接口与数据库；不新增依赖。
- 不动首页 329 轮翼形边；不动后台 SPA；不部署服务器。

## 任务

1. 修改 `web/packages/styles/input.css`：放宽 `.c-reading` / `.c-reading--toc` / `.c-article` / `.c-sheet` 版心宽度，清除 `.c-prose` 额外顶距与首标题 `48px` 顶外边距；新增 `--curtain-offset`、`--seam-color`、`--seam-glint-color`、`--curtain-top-bg` 的 `@property` 定义、各路由配色与置顶补偿规则。
2. 修改 `web/apps/site/src/seams.ts`、`web/apps/site/src/entry-client.ts`、`web/apps/site/src/App.vue`、`web/apps/site/src/pages/Tournaments.vue`：补齐路由斜线色板元数据、站内 `<a>` SPA 导航衔接，以及 `App.vue` 区分置顶（`scrollY ≤ 8`）与非置顶（`scrollY > 8`）的精确坐标+颜色连续缓动协调器。
3. 补充 `web/apps/site/src/seams.test.ts` 测试与变异验证，运行 `cd web && pnpm test`、无头 Chrome 截图与逐帧坐标/颜色核验，热重启本地 `:3000` 预览。

## 验收标准

- `cd web && pnpm test` 退出 0，GitHub Actions CI（`go` + `web`）全绿。
- 文章页白卡与目录整体对齐 `74rem` 容器，文字距白卡顶边留白恢复均衡（约 `36px`，消除原 `96px` 大白边），1440 / 768 / 390 无横向溢出。
- 浏览器实测：
  - **置顶态切换**（如 `新闻 -> 战队`、`战队 -> 活动`、`活动 -> 成员`、`新闻 -> 文章详情`）：切换瞬间第 1 帧斜线左右端点视口 `Y` 坐标与旧页差值 `< 3px`（消除原 `70px+` 瞬移），中点帧斜线端点 `Y`、斜线颜色 RGB、幕布顶层背景色 RGB 均处于连续插值中间态；
  - **非置顶态切换**（如 `scrollY = 400` 时点击导航）：正常滚回顶部并按常规方式切换，不附加 `--curtain-offset` 位移补偿。
