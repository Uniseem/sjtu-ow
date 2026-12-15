# 359 复核结果

## 结论

自查通过。

## 验证记录

1. **逐条对照用户十项要求与 `docs/design-next.md`**：
   - 头像问题：核实顶栏 `AccountArea.vue`、个人中心页头 `MeLayout.vue`、头像区 `AvatarPanel.vue`、名片预览 `NamecardPicker.vue`、我的报名页 `PersonalSessionLayout.vue` 与文章详情页作者头像全部对齐，上传头像后无需整页刷新即可在顶栏实时同步，透明底图无旧 SVG 杂色透出。
   - 后台与自动保存反馈：核实 `Autosave` 无操作 `0.7s`（`700ms`）触发请求，分区标题状态胶囊与右上吐司双重反馈清晰。
   - 不强制填联系方式 & 活动报名门槛：核实个人中心无催填联系方式警告条，活动报名覆盖「有完整 `#数字` ID 无联系方式」「无游戏 ID 有联系方式」「仅有无后缀 ID 无联系方式（拦截）」三类边界。
   - 段位有填即公开：核实开启 `show_rank` 时未勾选入常用位置的已填段位在成员名片、个人中心预览和成员主页生涯栏均公开点亮。
   - 移除截图中的修改邮箱项：核实 `/me/registrations/` 已移除「邮箱 / 用于接收网站通知。 / 修改邮箱」行。
   - 注册页无巨变与移除境外存储勾选：核实双栏左栏与右栏均无「境外服务器」勾选或文案，点击注册后双栏卡片宽度保持不变（`896px -> 896px`），右栏原位进入第 2 步验证码确认。
   - 海外厂商风格 Cookie 确认栏与协议隐私正文：核实首次访问弹出、390px 零横向溢出、支持分级偏好与页脚重开，且全程无内联样式遵守 `Caddyfile.new` CSP；`Bootstrap` 已为新库写入完整三页默认正文。
2. **整组与变异测试**：
   - Go 整组（`gofmt`、`go vet`、`staticcheck`、`govulncheck`、`go test ./...`、`apigen`）退出码 `0`。
   - Web 整组（`cd web && pnpm test`）退出码 `0`。
   - Go 与 Web 双向变异测试均在篡改实现时红灯（退出码 `1`）、恢复后绿灯（退出码 `0`）。
   - 无头 Chrome 1440×900 / 390×844 E2E 实测与 11 张截图目视复核通过。

## 发现的问题

- 自查期间发现 `CookieConsent.vue` 在 `<script setup>` 内导出常量触发 `@vue/compiler-sfc` 报错，已拆分为顶层 `<script lang="ts">` 导出并通过全部构建与单测；无遗留必须修问题。

## 判断里最没把握的

- 正式站已有真实数据库此前在 358 轮已跑过旧版空正文 `bootstrap`，`ON CONFLICT DO NOTHING` 不会自动改写既有库中三页空正文，因此必须在紧接的第 360 轮发版后通过管理密钥显式更新并发布正式站的《关于我们》《用户协议》《隐私政策》及两条暴雪最新官方新闻，并在公网实测核验。

## 文档更新

- 已更新 `docs/design-next.md`、`web/packages/api/src/gen/index.ts`（由 `apigen` 生成）、`handoff/STATUS.md` 与 `handoff/archive/status-recent-356.md`。
