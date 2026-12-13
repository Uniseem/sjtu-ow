# 314 去 AI 评审落地与全站冗余小字清理

## 背景

第 313 轮完成全量官网英雄头像/海报/战术封面回退库与 `1:1` 方转长主色渐变卡片升级后，用户指示：

> 「用 skill 的去 ai 流程走一遍，然后按照给出的意见修改，重点清空画蛇添足的小字」

已按 `impeccable` 技能规范先行完成双代理严格隔离评审：
- **Assessment A（设计总监与全站小字审计）**：在不接触检测器输出的前提下审阅 313 实拍截图与前后台全部 `.vue` / `input.css` 源码，识别出残余解释性小字、重复计数、空闲自动保存常驻提示、首页 3/4 失衡指标栏与静态 `2 战队` 凑数 KPI、静态校队页伪荣誉胶囊与伪战术编号、成员主页联系方式 1100px 左右分离及类型标签缺省空白、375px 海报卡宣言残句截断、已退役战队/审核措辞残留及 `craft-floor` 禁用的抽屉眉标/圆角侧边竖条。
- **Assessment B（确定性检测器与 80 组实时浏览器 DOM 扫描）**：对源码树及 `NODE_ENV=production STRICT_CSP=1` 生产 SSR 渲染的 20 路由状态 × 2 视口（`1280x900` / `390x844`）× 亮暗双主题共 80 个实时 DOM 执行 `impeccable detect --cdp` 与 `impeccable measure align`，定位到 5 类 `web/` 真实质量缺陷（浅色顶栏搜索框占位符对比度 `3.4:1`、深色已赞按钮对比度 `3.0:1`、个人主页暖色采样横幅上的冷灰次级文字 `gray-on-color` 24 处、`/news/` `<h1>` 直跳 `<h3>` 缺 `<h2>`、移动端正文 `text-align: justify` 无连字符拉伸及置顶评论负外边距贴边仅剩 `4px`，外加卡片主位置胶囊 `4.3:1` 临界对比度）。

## 本轮范围

### 做什么

1. **先行更新设计文档**：更新 `docs/design-next.md`（第 7.11 条界面删减细则与第 9 节 314 变更记录）与 `docs/design-details.md`（4.2、4.4、4.6 细节规格）。
2. **重点清空画蛇添足的小字与退役/不一致文案（前台 + 后台）**：
   - **首页（`Home.vue`）**：删除复述标题与导航的 `<p class="c-hero__lede">`，移除静态写死的 `2 战队` 指标项并将 `.c-stats` 4 列网格改为自适应弹性横排消除右侧空列。
   - **成员与个人主页（`Members.vue`、`MemberDetail.vue`）**：删除页头 `共 N 位成员` 与未筛选态 `N 位成员，按加入先后编号`（消除同一屏三次重复总人数）；个人主页删除横幅 `游戏 ID N 个`、无文章时隐藏 `0 篇` 并删除下方重复 `共 N 篇`，本人提示栏删除 `这是你的主页，别人看到的就是这样。` 与 `（只有你看得到这句提示）`；联系方式由超宽左右分离 `c-facts` 改为紧凑行内标签 + 号码，并为 `type_label` 补齐枚举兜底。
   - **静态校队页（`Teams.vue`、`data/teams.ts`）**：删除虚构 `I-01`..`II-04` 编号角标、清空复述简介的伪荣誉胶囊（`honors: []`，无真实荣誉时不渲染胶囊条）、删除非英雄标签 `多位置补位` 并在槽位名已含位置时隐藏重复位置徽章。
   - **活动、报名、新闻、文章、投稿与搜索（`Tournaments.vue`、`TournamentDetail.vue`、`TournamentSignup.vue`、`TournamentActions.vue`、`News.vue`、`ArticleDetail.vue`、`Submit.vue`、`CCommentComposer.vue`、`Search.vue`）**：`报名中` 分组内不重复渲染每卡 `报名中` 状态；活动详情将完整时间收归页头横幅并移除侧栏重复事实面板；活动报名页删除与面包屑重复的活动名副标题及冗余引导句；新闻空状态与搜索空状态去除重复解释副句；评论输入框移除重复出现的 `发出即显示；违规内容会被内容编辑隐藏。`；投稿页删除导语小字；删除零引用的废弃组件 `EventSignupFields.vue`。
   - **个人中心、认证、信件、退订与后台（`Profile.vue`、`ContactEditor.vue`、`GameAccountEditor.vue`、`AvatarPanel.vue`、`ProfileFields.vue`、`Contacts.vue`、`ContactFields.vue`、`PersonalCalendar.vue`、`Security.vue`、`Unsubscribe.vue`、`AuthNewPasswords.vue`、各账号表单、`Letters*.vue`、`EmailSamples.vue`、`error-page.ts` 及 `web/apps/admin/src/` 对应编辑器与列表）**：空闲无改动时清空常驻 `改了就自动保存` 提示与新建赛事底部空操作条；删除「密码：登录时用的密码」「退出登录：在这台设备上退出」「现在的头像」等字典式复述与重复 `placeholder`；4 条冗长密码校验翻译合并为单行摘要；清除 `---------` 裸选项与后台泄露的 `（设计 3.7）` 内部章节号；统一全站 `活动` / `新闻` 术语并清理已退役的 `战队、审核结果` / `队名` / `清空战队简介` 残余措辞。
   - **保留必要安全、隐私与约束提示**：完整保留页脚非官方/版权声明、注册协议勾选、邮箱可见范围、待验证邮箱提示、专属日历令牌防外泄警告、备份保留期清理后果、注销不可恢复说明、报名资料前置条件、无脚本横幅与 `Shift+右键` 原生菜单提示。
3. **修复 `craft-floor` 结构违规与 `impeccable detect --cdp` / `measure align` 检出项**：
   - 删除移动端抽屉 `更多` 与 `颜色模式` `c-eyebrow` 眉标及废弃 `.b-head__kicker` 样式；移除桌面端后台圆角导航项左侧单边 3px 竖条。
   - 修复 `< 480px` 窄屏成员海报卡单行宣言截断残句与字号拥挤。
   - 修复浅色模式顶栏搜索框 `::placeholder` 对比度（提升至 `5.27:1`）、深色模式已赞按钮 `.c-act[aria-pressed="true"]` 对比度（改用 `--color-primary-text`，`~8.4:1`）、卡片主位置胶囊 `.c-mcard .c-role--main` 对比度（`> 5.5:1`）、个人主页横幅 `.c-stage--member` 次级文字随 `--tone-bg` 调和染色（消除 24 处 `gray-on-color`）、`/news/` 补齐读屏 `<h2>` 消除标题跳级、文章正文仅桌面端启用连字符两端对齐并收紧移动端置顶评论负外边距。

### 明确不做什么

- 不增删站点业务功能、不改后端 Go 接口或数据库 schema、不新增任何第三方依赖。
- 不改动第 313 轮用户已明确认可的视觉特征（首页大尺寸双层旋转交大校徽、昼夜动态天际线背景、55 英雄头像 / 24 官方海报 / 20 战术活动封面回退库、`1:1` 方形头像端置 + `mask-image` 方转长主色渐变卡片）。
- 不修改冻结旧站文件（如 `static/css/error.css`、`templates/`），旧站资源顺带检出项记入 `report.md`。
- 未获用户明确部署指令前，不操作正式站 `BeroHost-DE`。

## 任务

1. **T1 设计文档先行更新**：更新 `docs/design-next.md` 与 `docs/design-details.md`，验证与代码落地逐条一致。
2. **T2 前台多余小字清理、术语对齐与去 AI 精简**：完成 `web/apps/site/`、`web/packages/ui/`、`web/packages/shared/` 上述模板与文案清理，同步更新刻意删减文案涉及的单元测试断言。
3. **T3 后台多余小字清理、内部引用移除与导航样式去 AI**：完成 `web/apps/admin/` 上述文案精简与桌面侧栏选中态统一。
4. **T4 样式对比度、色彩调和、标题层级与移动端版式修复**：在 `web/packages/styles/input.css` 与 `News.vue` 修复 `impeccable detect --cdp` 与 `measure align` 检出的全部 `web/` 真实缺陷，保持零内联样式与严格 CSP。

## 验收标准

1. `sh scripts/check.sh`（Go 全套门禁 + `sjtuow apigen` 一致性 + Web `typecheck` / `vitest` / 生产构建 / 首页壳体积预算 `budget.mjs` / `admin` 测试）退出码 `0`。
2. 前台真浏览器回归 `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` 与后台真浏览器回归 `cd web/apps/admin && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` 均退出码 `0`。
3. 复跑 `impeccable detect --cdp` 实时渲染 DOM 扫描，验证本轮修复的 `web/` 53 处真实质量告警（搜索框占位符低对比、深色已赞低对比、卡片主位置临界对比、个人横幅 `gray-on-color`、新闻页 `skipped-heading`、移动端 `justified-text`）全部归零，并在 `STRICT_CSP=1` 无头 Chrome 下采集亮/暗及 `375px` 截图人工核验版式、零坏图、零内联样式与零水平溢出。
4. 完整归档 `report.md`、`review.md` 与 `handoff/STATUS.md`（`311` 移入 `handoff/archive/status-recent-311.md`），单次中文提交并双远端推送 `origin` + `gitlab`，核验对应提交 SHA 的 GitHub Actions CI 全绿。
