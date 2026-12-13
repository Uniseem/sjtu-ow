# 314 实现报告

## 结论

完成（按 `impeccable` 双代理隔离去 AI 评审与 80 组实时 DOM 对比度/版式扫描结论，先行更新设计文档，全面清空前后台画蛇添足的解释性小字、重复计数、空闲自动保存常驻提示、评论框重复审校提示、伪荣誉/伪战术编号与抽屉眉标，统一全站「活动 / 新闻」术语并清除已退役战队/审核措辞，同时将 `web/` 实时 DOM 检测出的 53 处真实对比度/色彩调和/标题跳级/窄屏两端对齐问题全部清零；整组、前后台真浏览器、3 项变异与 9 视图 `STRICT_CSP=1` 截图审计全部通过，未部署正式站）。

## 逐条结果

1. **T1 设计文档先行更新**：
   - 更新 `docs/design-next.md` 第 7.11 条「界面删减」及第 9 节变更记录（补记 314 与 313 条目），明确删减固定导语、空闲自动保存常驻提示、评论框固定审校提示、重复人数与编号解释、重复占位符、抽屉眉标与静态校队占位胶囊/伪编号，同时保留安全/隐私/不可逆后果与非显而易见约束说明。
   - 更新 `docs/design-details.md` 第 4.2、4.4、4.6 节，补充超窄屏（`< 480px`）海报卡收起单行宣言防残句截断、成员页不重复堆叠总人数、个人主页联系方式行内紧邻排布与类型兜底及暖底横幅次级文字同色相调和规则。
2. **T2 前台多余小字清理、术语对齐与去 AI 精简**：
   - **首页（`Home.vue`）**：删除复述标题与顶栏的 `<p class="c-hero__lede">交大玩家自己的守望先锋社区……</p>`；移除静态写死的 `2 战队` 凑数指标项，并将 `.c-stats` 由失衡的 4 列网格（第 4 列留空）改为左对齐弹性横排。
   - **成员与个人主页（`Members.vue`、`MemberDetail.vue`）**：删除页头 `共 N 位成员` 与未筛选态 `N 位成员，按加入先后编号`（消除同屏三次重复 `186`）；个人主页删除横幅 `游戏 ID N 个`、无文章时隐藏 `0 篇` 并移除下方重复 `共 N 篇`，本人提示栏删除 `这是你的主页，别人看到的就是这样。` 与 `（只有你看得到这句提示）`（无缺项时不再渲染整行空面板背景）；联系方式由超宽左右分离 `c-facts` 改为紧凑行内 `.c-tag` + 号码并补齐 `qq/wechat/phone/other` 枚举名兜底。
   - **静态校队页（`Teams.vue`、`data/teams.ts`）**：移除虚构 `I-01`..`II-04` 战术编号角标，清空复述左栏简介的非荣誉占位胶囊（`honors: []`），移除非英雄标签 `多位置补位`，并在槽位名已含位置（如 `坦克位`、`输出位`）时隐藏重复位置徽章。
   - **活动、报名、新闻、文章、投稿与搜索（`Tournaments.vue`、`TournamentDetail.vue`、`TournamentSignup.vue`、`TournamentActions.vue`、`News.vue`、`ArticleDetail.vue`、`Submit.vue`、`CCommentComposer.vue`、`Search.vue`、`error-page.ts`）**：`报名中` 分组内去掉每卡重复的 `报名中` 状态并将 `仅限交大` 收归时间事实列表以保持同行卡片标题水平对齐；活动详情页将完整时间合并至顶部横幅并移除侧栏重复 `c-facts` 面板；报名页删除重复活动名链接与冗余引导句；新闻与搜索空状态去除重复副句；评论与回复框删除重复审校小字 `发出即显示；违规内容会被内容编辑隐藏。`；投稿页删除阻塞态导语；统一面包屑与 404 入口 `资讯 → 新闻`、`赛事 → 活动`；删除零引用的废弃组件 `EventSignupFields.vue`。
   - **个人中心、账号认证、信件与退订（`CAutosave.vue`、`Profile.vue`、`ContactEditor.vue`、`GameAccountEditor.vue`、`AvatarPanel.vue`、`ProfileFields.vue`、`Contacts.vue`、`ContactFields.vue`、`PersonalCalendar.vue`、`Security.vue`、`Unsubscribe.vue`、`AuthNewPasswords.vue`、各认证表单、`LettersConfirm.vue`、`LettersWaiting.vue`、`EmailSamples.vue`）**：空闲无改动时通过原生 `hidden` 属性收起自动保存状态条、不再常驻显示 `改了就自动保存`（零内联 `style`）；删除 `密码：登录时用的密码`、`退出登录：在这台设备上退出`、`现在的头像`、`密码已更新` 下方复述句及重复标签的 `placeholder`；将 4 条密码规则合并为单行摘要；替换裸 `---------` 选项；清理 `Security.vue`、`Unsubscribe.vue`、`PersonalCalendar.vue` 中已退役的 `新赛事 / 战队 / 审核结果 / 队名` 措辞。
   - 同步更新 `content.test.ts`、`ui.test.ts` 中针对上述已删冗余句的旧断言，并在 `member-showcase.test.ts` 新增成员页去重、联系方式类型兜底与静态校队去伪编号测试。
3. **T3 后台多余小字清理、内部引用移除与导航样式去 AI**：
   - `SaveStatus.vue` 默认 `idleMessage` 置空，清理 `ArticleEditor.vue`、`PlainPageEditor.vue`、`HomePinsEditor.vue`、`NewsIntroEditor.vue`、`TypographyEditor.vue` 常驻草稿教学句及 `TournamentEditor.vue` 底部无按钮的 `填写后自动保存为草稿。` 空操作条。
   - 删除 `HomePinsEditor.vue`、`NewsIntroEditor.vue` 侧栏常驻名词解释，删除 `GroupNew.vue` 新建前空成员提示区块，精简 `MarkdownHelp.vue`、`Letters.vue`、`MailSamplesPage.vue`、`ImagesPage.vue`、`Users.vue`、`ImagePicker.vue`、`BackupForm.vue` 冗余说明（保留 `BackupForm.vue` 备份保留期清理后果等关键安全提示）。
   - 移除 `UserAccountState.vue` 泄露的内部规格章节号 `（设计 3.7）`，清理 `ModerationDetail.vue` 已退役的 `队名 / 清空战队简介` 文案，统一后台 `资讯栏目 → 新闻栏目`、`关联赛事 → 关联活动`。
   - 移除桌面端后台圆角侧栏 `.b-nav__link[aria-current="page"]::after` 左侧单边 3px 竖条及废弃 `.b-head__kicker` 规则，删除前台移动端抽屉 `更多` 与 `颜色模式` `c-eyebrow` 眉标。
4. **T4 样式对比度、色彩调和、标题层级与移动端版式修复（`input.css` + `News.vue`）**：
   - `.c-masthead__search input::placeholder` 显式设为 `var(--color-fg-3)`（浅色对比度由 `3.4:1` 升至 `5.27:1`，消除 19 处 `low-contrast`）。
   - `.c-act[aria-pressed="true"]` 改用语义前景令牌 `var(--color-primary-text)`（深色对比度由 `3.0:1` 升至 `~8.4:1`，消除 2 处 `low-contrast`）。
   - `.c-mcard .c-role--main` 与 `.c-mcard__tag` 改用压暗同色相实底混合 `color-mix(in oklab, var(--color-black) 24%..26%, var(--tone-bg))`（对比度由临界 `4.3:1` 提升至 `> 9:1`，消除 4 处 `low-contrast`）。
   - `.c-stage.c-stage--member` 将 `--color-fg-2` / `--color-fg-3` 由冷蓝灰改为 `var(--tone-mid)` 与白色同色相调和（对比度 `7.4:1..8.7:1`，消除全部 24 处 `gray-on-color`）。
   - `News.vue` 文章网格前补齐 `<h2 class="sr-only">文章列表</h2>`（消除 4 处 `skipped-heading`）。
   - `.c-article .c-prose` 仅在 `≥ 640px` 启用 `text-align: justify; hyphens: auto;`（消除移动端中英混排拉伸及 4 处 `justified-text`）；`.c-comment.is-pinned` 移动端负外边距由 `-0.75rem` 收至 `-0.5rem` 留足屏幕边距；`< 480px` 海报卡收起单行宣言并将昵称设为 `1rem`，彻底消除 `375px` 下 `MinhangWinston` 截断与 6 字残句。

## 验收输出

1. **首次整组运行记录（如实分列，不合称一次全绿）**：
   - 初次执行 `sh scripts/check.sh`（日志 `task-732`）：Go 段、`apigen`、`vue-tsc --noEmit` 及 `239/240` 条前台单测通过，`ui.test.ts` 中 `CCommentReply` 旧样张仍断言已删的 `<span>发出即显示；违规内容会被内容编辑隐藏。</span>` 致退出码 `1`。将该组件补入 `ui.test.ts` 314 轮删减白名单后重跑全绿。
   - 初次看图走查 `prod-member-detail-dark.png` 发现 `.c-row--plain` 网格首列 `1fr` 将 `<span class="c-tag">QQ</span>` 拉宽，已包入 `.c-row__main.flex.items-center.gap-3` 并重跑整组与截图确认紧邻排布。
2. **最终全栈整组检查 `sh scripts/check.sh`**（日志 `task-793`，退出码 `0`）：
   - Go 段（`gofmt`、`go vet`、`staticcheck`、`govulncheck` 0 影响项、`go test ./...` 全部包 `ok`）与 `sjtuow apigen` 生成物校验通过。
   - Web 段：`vue-tsc --noEmit` 通过；`@sjtu-ow/site` `17` 个测试文件 `240/240` 通过；Vite 客户端与 SSR 生产构建通过；首页壳体积预算 `HTML 3408 + CSS 22437 + JS 72697 = 98542 字节（脚本上限 122880，合计上限 307200） BUDGET-OK`（较 313 轮 `98,586` 字节继续缩减）；根级 Vitest `2` 文件 `20/20` 通过；`@sjtu-ow/admin` `6` 文件 `26/26` 及生产构建通过，`== 全部通过 (08:46:26)`。
3. **前后台真浏览器回归**（日志 `task-748`，退出码 `0`）：
   - `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：`COMMENTS-BROWSER-CHECK 23/23`、`BROWSER-CHECK-OK`（水合激活、严格 CSP 零违规、SPA 换页、主题切换、右键菜单、无脚本横幅、404 独立错误页全部通过）。
   - `cd web/apps/admin && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"`：`{"mode":"STUB-API","passed":33,"failures":[],"requestCount":42}`、`ADMIN-BROWSER-CHECK-OK STUB-API`。
4. **3 项变异红灯验证**（`scratch/mutate-314.mjs`，日志 `task-782`，退出码 `0`）：
   - `M1-member-contact-label-fallback`、`M2-static-teams-fake-code-guard`、`M3-comment-composer-superfluous-caption-guard` 逐一改坏均触发 `vitest` 红灯（`exit=1`），还原后全绿。
5. **80 组实时 DOM `impeccable detect --cdp` 复验与 9 视图 `STRICT_CSP=1` 截图审计**（日志 `task-755`、`task-793`，退出码 `0`）：
   - 20 路由状态 × `1280x900`/`390x844` × 亮暗双主题共 80 次实时 DOM 扫描：修复前 `105` 处命中（其中 `web/` 真实缺陷 `53` 处），修复后 **`web/` 全部 53 处真实缺陷（顶栏搜索占位符低对比 19、个人横幅冷灰压暖底 24、新闻标题跳级 4、移动端两端对齐 4、卡片主位置临界对比 4、深色已赞低对比 2）降至 `0`**；剩余 `38` 处仅为已核实的检测器误报（未合成 `::after` 遮罩的浅色首屏背景图采样 16、单选框 `4px` 圆点渐变误判 `radial-halo` 2、单张紫色英雄卡误判 `ai-color-palette` 4、卡片动态中文标题换行建议 12）及冻结旧站 `static/css/error.css` 的 4 处。
   - 9 视图亮暗及 `375px` 生产模式 `STRICT_CSP=1` 无头 Chrome 截图人工逐张核验通过（`broken: []`、`inlineStyles: 0`、`overflow: false`、`Exceptions: 0`、`ConsoleErrors: 0`）。
   - 正式站部署与公网核验：**未验证**（按规范未获明确部署指令前不操作正式站）。

## 设计偏差

无。所有界面删减与样式微调均已先行写入 `docs/design-next.md` 与 `docs/design-details.md`，第 313 轮用户拍板的视觉特征与业务功能完整保留。

## 未完成 / 顺带发现 / 需要确认

- **顺带发现（冻结旧站文件未改）**：`impeccable detect --cdp` 在深色系统偏好下检出独立错误页引用的冻结旧站样式 `static/css/error.css:139-140` 中 `.actions a` 使用 `color: var(--color-surface)`（深色下为深蓝灰 `#1a2130` 叠在暗红按钮 `#a8463d` 上，对比度 `2.8:1`）且 `.code` 使用 `var(--color-primary)`（`2.99:1`）。因 `static/` 属 `OWNERSHIP.md` 冻结旧站范围，本轮按纪律未触碰，待割接清理冻结限制或用户指定时将 `.actions a` 改为 `#ffffff`。
- **待用户决定**：`313` 与 `314` 两轮前端视觉与去 AI 精简均已在本地完成全套验收并推送远端，正式站 `BeroHost-DE` 当前仍运行 `312-e19ec16`，待用户指示何时构建镜像部署上线。

## 改动文件

- 设计与交接文档：`docs/design-next.md`、`docs/design-details.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-311.md`、`handoff/rounds/314-f-de-ai-and-copy-distill/{request.md,report.md,review.md}`
- 公共样式与组件包：`web/packages/styles/input.css`、`web/packages/ui/src/{AuthNewPasswords.vue,CAutosave.vue,CCommentComposer.vue}`、`web/packages/shared/src/error-page.ts`
- 前台应用（`web/apps/site/`）：`src/data/teams.ts`、`src/components/{AvatarPanel.vue,ContactEditor.vue,ContactFields.vue,GameAccountEditor.vue,PersonalCalendar.vue,ProfileFields.vue,SiteHeader.vue,ThemeMenu.vue,TournamentActions.vue}`、删除废弃 `src/components/EventSignupFields.vue`、`src/pages/{AccountResult.vue,ArticleDetail.vue,ConfirmEmail.vue,Contacts.vue,EmailChange.vue,EmailSamples.vue,Home.vue,LettersConfirm.vue,LettersWaiting.vue,Login.vue,MemberDetail.vue,Members.vue,News.vue,PasswordChange.vue,PasswordReset.vue,PasswordResetCode.vue,Profile.vue,Reauthenticate.vue,Search.vue,Security.vue,Signup.vue,Submit.vue,Teams.vue,TournamentDetail.vue,TournamentSignup.vue,Tournaments.vue,Unsubscribe.vue}`、`src/{content.test.ts,member-showcase.test.ts,ui.test.ts}`
- 后台应用（`web/apps/admin/`）：`src/components/SaveStatus.vue`、`src/components/activities/TournamentEditor.vue`、`src/components/content/{ArticleEditor.vue,HomePinsEditor.vue,ImagePicker.vue,MarkdownHelp.vue,NewsIntroEditor.vue,PlainPageEditor.vue}`、`src/components/management/{BackupForm.vue,TypographyEditor.vue,UserAccountState.vue}`、`src/pages/content/{ImagesPage.vue,NewsIntroPage.vue,PagesPage.vue,routes.ts}`、`src/pages/letters/Letters.vue`、`src/pages/mailpreview/MailSamplesPage.vue`、`src/pages/management/{GroupNew.vue,ModerationDetail.vue,Users.vue}`
