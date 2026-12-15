# 359 全站头像一致性、0.7s 自动保存反馈、报名门槛与段位公开规则、注册原位验证及 Cookie 确认栏

## 背景

用户登录新上线的 RackNerd 正式站实测后提出一揽子体验与业务改进要求，并授权全程自主决策、完成后直接发版部署：
1. **头像有问题**：登录后顶栏账号菜单始终只显示昵称首字（`AccountArea.vue` 未接入真实头像），个人中心页头、头像面板与我的报名页在默认头像集合为空时显示旧首字色块，与名片预览及成员墙使用的官方英雄头像不一致；`CAvatar` 在有图片时仍叠加 `c-hue-*` 背景影响透明图；上传/移除头像后客户端全局 `viewer.user` 未同步立即刷新。
2. **后台（个人中心与管理页）界面与自动保存优化**：无操作 `0.7s`（`700ms`）后自动保存并给出明确可见的保存提示反馈；优化个人中心卡片排版与头像上传交互。
3. **不要强制填联系方式 & 活动报名新门槛**：个人资料不再强制填写联系方式，不在个人中心常驻弹出缺失联系方式警告；活动报名调整为「至少绑定一个带 `#数字` 后缀的完整游戏 ID，或至少填写一种联系方式」。
4. **段位只要有填就公开（前提是玩家选了公开）**：玩家开启 `show_rank` 后，任何已填段位的位置（即使未勾选进常用位置）在成员名片、名片预览与成员主页生涯栏均公开点亮展示。
5. **去掉无用修改邮箱项**：按用户截图移除「我的报名与账号」页中的「邮箱 / 用于接收网站通知。 / 修改邮箱」卡片行。
6. **注册页点完注册不跳变 & 去掉「同意数据存在海外」**：彻底移除注册页右栏、第三方左栏及后端注册校验中专门的「同意将个人信息存储在境外服务器」复选框与提示；邮箱注册提交后保持双栏宽卡不变，在右栏原位切换为第 2 步「输入 6 位邮箱验证码」，消除整页塌缩跳变感，并美化独立 `/accounts/confirm-email/` 页。
7. **海外厂商风格 Cookie 确认栏与完善协议/隐私**：提供全站底部 Cookie 隐私偏好确认横幅（全部接受 / 仅必要 Cookie / 管理偏好，页脚可随时重开）；为 `bootstrap` 补齐完整的《关于我们》《用户协议》《隐私政策》默认正文（正式站同步发布完整协议隐私及两条暴雪最新《守望先锋》官方新闻，于下一发版轮次落地验收）。

## 本轮范围

### 做什么
- 更新 `docs/design-next.md` 记录 359 轮设计修订。
- **Go 后端（`server/`）**：
  - `accounts.go`：新增 `IsCompleteBattletag(tag string) bool`（合法且带 `#数字` 后缀）；调整 `IsProfileComplete(completeGames, contacts int) bool` 为 `completeGames >= 1 || contacts >= 1`，调整 `personalContext` 的 `ProfileGaps` 仅在既无完整游戏 ID 又无联系方式时返回单条活动报名提示；注册接口 `Register` 移除 `!in.AgreeCrossBorder` 报错校验（`AgreeCrossBorder` 改为可选兼容字段，落库时间沿用 `now`）；`uploadAvatar` 上传成功后预渲染 `fill-88x88`、`fill-176x176`、`fill-288x288` 三档缩略图。
  - `tournaments.go`：`individualProblems` 与 `SignUpIndividual` 改为校验「至少有一个带 `#数字` 后缀的完整游戏 ID，或至少有一种联系方式」；当用户未绑定游戏 ID 但已填联系方式时，允许 `game_account_id` 为空（`0`/`NULL`）完成个人报名。
  - `cmd/sjtuow/main.go`：`Bootstrap` 为空库首次初始化的 `about`、`terms`、`privacy` 写入结构完整的默认 Markdown 与渲染后正文（已有非空正文不覆盖）。
  - 执行 `sjtuow apigen` 同步生成物，更新并补充后端单测。
- **Web 前端（`web/`）**：
  - 头像修复：`AccountArea.vue` 改用 `CAvatar`；`personal.ts`、`PersonalSessionLayout.vue`、`ArticleDetail.vue` 补齐 `default_avatar_url: heroAvatarPlaceholder(...)`；`CAvatar.vue` 有图片时不叠加 `c-hue-*` 并增加加载失败兜底；`Profile.vue` 上传/移除头像及自动保存昵称后同步更新 `viewer.user`；美化 `AvatarPanel.vue` 卡片与上传按钮。
  - 0.7s 自动保存与反馈：`web/packages/shared/src/autosave.ts` 默认 `textDelay` 与 `choiceDelay` 统一为 `700`（`0.7s`）；`CAutosave.vue` 增加保存中脉冲指示与已保存勾选图标样式；修复 `Profile.vue` 中 `<CAutosave class="contents">` 覆盖 `hidden` 问题，并在个人中心各分区自动保存完成时弹出清晰吐司提示（`修改已自动保存`）与状态胶囊；个人中心不在页顶常驻渲染催填联系方式黄条。
  - 段位公开与名片预览：`MemberNameCard.vue` 合并「常用位置 ∪ 已填公开段位位置」按坦克/输出/支援顺序展示；`MemberDetail.vue` 对已填段位位置同样点亮标题；`NamecardPicker.vue` 实时预览当前昵称、头像、常用位置与已公开段位。
  - 活动报名页：`TournamentSignup.vue` 支持无游戏 ID 但已填联系方式的成员直接选位置提交报名。
  - 移除修改邮箱卡片：`MyRegistrations.vue` 移除「邮箱 / 修改邮箱」行。
  - 注册页原位两步验证与移除境外存储勾选：`SocialAuthColumn.vue` 与 `Signup.vue` 移除境外存储字样与复选框；`Signup.vue` 提交注册后在右栏原位平滑进入第 2 步验证码确认（含 60s 重发与返回修改邮箱），同步优化 `ConfirmEmail.vue` 排版。
  - Cookie 确认栏：新增 `CookieConsent.vue` 挂载于 `App.vue`，在 `SiteFooter.vue` 增加「Cookie 设置」触发按钮，全程零内联样式符合 CSP。

### 明确不做什么
- 不删改现有 SQLite 历史表列（保留 `users.agreed_cross_border_at` 列以兼容旧迁移，后端自动填入同意协议时间）。
- 不新增第三方 npm 或 Go 依赖。

## 任务

1. 修改后端 `accounts.go`、`tournaments.go`、`cmd/sjtuow/main.go` 及单测，运行 `sjtuow apigen`。
2. 修改前端头像体系、0.7s 自动保存反馈、个人中心卡片化排版、段位公开展示、活动报名表单、移除修改邮箱行、注册页原位验证与 Cookie 确认栏，补充更新 Vitest 用例。
3. 执行 Go 整组、Web 整组、前后端变异测试与无头 Chrome 多视口实测截图，提交并双推 `origin` 与 `gitlab` 核验 CI。

## 验收标准

- `cd server && test -z "$(gofmt -l .)" && go vet ./... && staticcheck ./... && govulncheck ./... && go test ./... && go run ./cmd/sjtuow apigen` 退出码 `0`，生成物无差异。
- `cd web && pnpm test` 退出码 `0`（类型检查、单测、客户端与 SSR 构建、管理端测试与构建全绿）。
- 无头 Chrome 1440px / 390px 实测：顶栏与个人中心头像一致、无操作 0.7s 自动保存弹出提示、注册页提交后原位切换验证码不跳变、无境外存储勾选、无修改邮箱行、Cookie 确认栏可交互持久化且零横向溢出与零内联样式。
