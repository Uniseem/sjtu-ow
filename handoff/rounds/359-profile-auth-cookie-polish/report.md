# 359 实现报告

## 结论

完成。已修复全站顶栏与个人中心头像不一致缺陷，统一自动保存无操作防抖为 `0.7s`（`700ms`）并增加状态胶囊与保存吐司提示，取消强制填写联系方式并将活动报名门槛调整为「至少一个含 `#数字` 后缀的完整游戏 ID 或至少一种联系方式」，实现开启公开段位后「有填即公开展示」，移除「我的报名与账号」页无用的「修改邮箱」行，移除注册与第三方登录的「同意数据存储在境外服务器」勾选并将邮箱注册改为双栏右栏原位切换第 2 步验证码确认，新增海外厂商风格底部 Cookie 隐私偏好确认栏，并为 `sjtuow bootstrap` 补齐《关于我们》《用户协议》《隐私政策》默认正文。

## 逐条结果

1. **全站头像一致性、透明底图修复与缩略图预热**
   - `web/apps/site/src/components/AccountArea.vue`：将顶栏账号菜单由仅显示昵称首字改为渲染 `CAvatar`（接入 `avatar_image_id`、`default_avatar_image_id` 与 `heroAvatarPlaceholder`），使上传头像或默认英雄头像在全站每一页顶栏实时展示。
   - `web/apps/site/src/personal.ts`、`PersonalSessionLayout.vue`、`ArticleDetail.vue`：统一传入 `default_avatar_url: heroAvatarPlaceholder(...)`，消除默认头像集合为空时个人中心显示旧首字底图而名片与成员墙显示英雄头像的割裂。
   - `web/packages/ui/src/CAvatar.vue`：在存在有效头像图片时不叠加 `c-hue-*` 背景底图（避免透明 PNG/WebP 头像透出旧风景底色），并增加 `@error` 加载失败回退首字保护。
   - `web/apps/site/src/pages/Profile.vue` & `AvatarPanel.vue`：上传或恢复默认头像后同步即时更新 `viewer.user.avatar_image_id`（昵称与交大身份保存后同步更新 `viewer.user`），并将头像面板升级为带边框预览与按钮触发的卡片交互；后端 `server/internal/accounts/accounts.go` 在 `uploadAvatar` 成功后预渲染 `fill-88x88`、`fill-176x176`、`fill-288x288` 三档 WebP 缩略图。
2. **无操作 0.7s 自动保存反馈与个人中心界面优化**
   - `web/packages/shared/src/autosave.ts` & `use-autosave.ts`：默认防抖延迟统一调整为 `700ms`（`0.7s`），并在请求成功收敛至 `saved` 时回调 `onSaved`。
   - `web/packages/ui/src/CAutosave.vue`、`web/apps/site/src/toasts.ts`、`Profile.vue`、`GameAccountEditor.vue`、`ContactEditor.vue`：移除 `Profile.vue` 中破坏 `[hidden]` 显隐的 `class="contents"`，在分区标题右侧展示带脉冲圆点／绿色勾选图标的状态胶囊（`待保存（停顿 0.7 秒自动保存）` → `正在自动保存…` → `已自动保存`），并在自动保存完成时弹出同标签去重的 `修改已自动保存` 吐司提示。
3. **取消强制填联系方式与活动报名二选一门槛**
   - `server/internal/accounts/accounts.go`：新增 `IsCompleteBattletag`（校验包含 `#` 与 `1..8` 位数字后缀），将 `IsProfileComplete(completeGames, contacts)` 更新为 `completeGames >= 1 || contacts >= 1`；`PersonalLayout.vue` 与 `PersonalSessionLayout.vue` 不再在个人中心顶部常驻弹出催填联系方式警告条。
   - `server/internal/tournaments/tournaments.go` & `TournamentSignup.vue`：报名校验改为至少拥有一个含 `#数字` 后缀的完整游戏 ID 或至少填写一种联系方式；对未绑游戏 ID 但已填联系方式的成员，允许 `game_account_id` 留空直接选位置提交报名。
4. **段位有填即公开（开启公开段位时）**
   - `MemberNameCard.vue`、`MemberDetail.vue`、`NamecardPicker.vue`、`Profile.vue`：当玩家开启 `show_rank`（新注册与 OIDC 首次登录均默认开启，可随时关闭）时，凡已填写段位的位置无论是否选入「常用位置」，均在成员墙名片、个人中心名片实时预览及成员主页生涯栏点亮展示。
5. **移除无用修改邮箱行**
   - `MyRegistrations.vue`：按用户截图删除「邮箱 / 用于接收网站通知。 / 修改邮箱」卡片行。
6. **注册页原位两步验证与移除「同意数据存在海外」**
   - `SocialAuthColumn.vue`、`Signup.vue`、`accounts.go`：彻底移除「同意将个人信息存储在境外服务器」复选框、文案与后端必填校验（`apigen` 已同步）。
   - `Signup.vue` & `ConfirmEmail.vue`：邮箱注册点击提交后保持双栏 `.c-auth--split` 容器宽度零跳变（实测前后宽度差 `0px`），在右栏原位平滑切换为「第 2 步 / 共 2 步 · 验证注册邮箱」（含大号等宽 6 位验证码输入、重发倒计时与返回修改邮箱），并同步升级独立邮箱验证页版式。
7. **海外厂商风格 Cookie 确认栏与默认协议／隐私正文**
   - 新增 `CookieConsent.vue` 挂载于 `App.vue`，并在 `SiteFooter.vue` 增加「Cookie 设置」重开入口，支持「全部接受」「仅必要 Cookie」与展开「管理偏好」分级开关，持久化至 `localStorage` 与同源 Cookie，全程零内联样式严格符合 CSP。
   - `server/cmd/sjtuow/main.go`：`Bootstrap` 为全新数据库的 `about`、`terms`、`privacy` 写入完整的《关于我们》《用户协议》《隐私政策》（含 Cookie 与自主隐私开关说明）默认 Markdown 与 HTML 正文。

## 验收输出

1. **Go 整组检查与 `apigen`**
   - 命令：`cd server && test -z "$(gofmt -l .)" && go vet ./... && staticcheck ./... && govulncheck ./... && go test ./... && go run ./cmd/sjtuow apigen`
   - 结果：退出码 `0`（`0` 漏洞，全量 Go 包单测通过，`web/packages/api/src/gen/index.ts` 与 `docs/api-reference.md` 生成一致）。
2. **Web 整组检查与构建（`task-1688`）**
   - 命令：`cd web && pnpm test`
   - 结果：退出码 `0`（`vue-tsc --noEmit` 零错误，`@sjtu-ow/site` 17 文件全绿 + 客户端与 SSR 生产构建成功，根包与 `@sjtu-ow/admin` 单测及生产构建全绿）。
3. **前后端变异测试（`task-1746`）**
   - Go：将 `IsProfileComplete` 临时改回 `g >= 1 && c >= 1`，`go test ./internal/accounts/... -run TestProfileGameAccountsContactsAndVersionedPatches` 退出码 `1` 失败；还原后退出码 `0` 通过。
   - Web：将 `MemberNameCard.vue` 临时改回仅在未选常用位置时展示有段位位置，`vitest run src/member-showcase.test.ts` 退出码 `1` 失败；还原后退出码 `0` 通过。
4. **无头 Chrome 1440px / 390px 全链路实测与截图（`verify-359.mjs`）**
   - 覆盖首页 Cookie 横幅展开/390px 无溢出/页脚重开、`bootstrap` 协议与隐私页渲染、双栏注册第 1 步 → 第 2 步原位切换（卡片宽度保持不变、无境外存储勾选）、登录后四处头像完全一致、宣言输入停顿 `0.7s` 后状态胶囊变绿并弹出自动保存吐司、自定义头像上传后顶栏即时同步、仅选单位置但填满三位置段位在成员墙完整展示三枚段位徽章、我的报名页无修改邮箱行且全页零违规内联样式。

## 设计偏差

无。

## 未完成 / 顺带发现 / 需要确认

- 紧接进入第 360 轮：在 GitHub Actions 远端构建 `linux/amd64` 镜像、平滑升级 RackNerd 正式站（保全既有真实用户与媒体卷），并通过管理密钥在正式站发布完整的《用户协议》《隐私政策》《关于我们》及两条暴雪最新《守望先锋》官方新闻（第六赛季「逐影追踪」新英雄哈德逊 & 2026「雪国仙境」庆典）。

## 改动文件

- `docs/design-next.md`
- `server/cmd/sjtuow/main.go`
- `server/cmd/sjtuow/main_test.go`
- `server/internal/accounts/accounts.go`
- `server/internal/accounts/auth_test.go`
- `server/internal/accounts/profile_test.go`
- `server/internal/tournaments/tournaments.go`
- `server/internal/tournaments/tournaments_test.go`
- `web/packages/api/src/gen/index.ts`
- `web/packages/shared/src/autosave.ts`
- `web/packages/shared/src/use-autosave.ts`
- `web/packages/styles/input.css`
- `web/packages/ui/src/CAvatar.vue`
- `web/packages/ui/src/CAutosave.vue`
- `web/packages/ui/src/icons.ts`
- `web/apps/site/src/App.vue`
- `web/apps/site/src/accounts.test.ts`
- `web/apps/site/src/autosave.test.ts`
- `web/apps/site/src/components/AccountArea.vue`
- `web/apps/site/src/components/AvatarPanel.vue`
- `web/apps/site/src/components/ContactEditor.vue`
- `web/apps/site/src/components/CookieConsent.vue`
- `web/apps/site/src/components/GameAccountEditor.vue`
- `web/apps/site/src/components/MemberNameCard.vue`
- `web/apps/site/src/components/NamecardPicker.vue`
- `web/apps/site/src/components/PersonalLayout.vue`
- `web/apps/site/src/components/PersonalSessionLayout.vue`
- `web/apps/site/src/components/SiteFooter.vue`
- `web/apps/site/src/components/SocialAuthColumn.vue`
- `web/apps/site/src/member-showcase.test.ts`
- `web/apps/site/src/pages/ArticleDetail.vue`
- `web/apps/site/src/pages/ConfirmEmail.vue`
- `web/apps/site/src/pages/MemberDetail.vue`
- `web/apps/site/src/pages/MyRegistrations.vue`
- `web/apps/site/src/pages/Profile.vue`
- `web/apps/site/src/pages/Signup.vue`
- `web/apps/site/src/pages/TournamentSignup.vue`
- `web/apps/site/src/personal.test.ts`
- `web/apps/site/src/personal.ts`
- `web/apps/site/src/registration-display.ts`
- `web/apps/site/src/toasts.ts`
- `handoff/archive/status-recent-356.md`
- `handoff/STATUS.md`
- `handoff/rounds/359-profile-auth-cookie-polish/request.md`
- `handoff/rounds/359-profile-auth-cookie-polish/report.md`
- `handoff/rounds/359-profile-auth-cookie-polish/review.md`
