# 312 重设计成员展示页与个人页页头并发布上线

## 背景

1. 用户检查 311 本地预览的 `/members/` 页面，排查出 5 项缺陷：列表卡 `compact` 只显示首位导致三位置多选与按位置筛选冲突、`memberPlay()` 段位选择在无 `main_role` 时漏选最高段位/未选首位时丢失段位、无分组或筛选态顶部「成员分组」锚点冗余/死链、`scroll-mt-6` 不足以避让 64px 吸顶顶栏且筛选项/卡片未走 `<SLink>`、`MemberDetail` 查询分组漏过滤空名称。
2. 用户进一步拍板重设展示风格：模仿 X/Twitter 文章卡片，使用「全幅背景图 + 边缘自动取色压深成深邃电影感高对比暗调 + 平滑渐变融合」，混合排版（成员分组采用竖向 4:5 海报卡、全部成员采用横向左文右图宽卡），并将 `/members/<id>/` 个人主页页头横幅纳入同套自动取色渐变体系。
3. 随后用户明确授权：`先 push 然后发版`（将 311 与 312 一并推送并发布至 BeroHost-DE 正式站）。

## 本轮范围

### 做什么
- 按设计变更先改文档原则更新 `docs/design-next.md` 与 `docs/design-details.md`（4.2、4.4、4.6、4.7 节）。
- 新建严格 CSP 安全的客户端图像边缘取色与同源 CSSOM 规则注入引擎 `web/apps/site/src/card-tone.ts`。
- 更新 `web/packages/styles/input.css`（新增 `.c-tone-hue-1..5`、`.c-mgrid`、`.c-mcard--poster` / `--wide` 与 `.c-stage--member`），不动既有 `.c-roster`、`.c-person` 与 `@theme` 调色板。
- 更新 `MemberCard.vue`、`Members.vue`、`MemberDetail.vue`、`team-domain.ts`，新增 `MemberWideCard.vue` 与 `member-showcase.test.ts`；在 `server/internal/accounts/accounts.go` 补齐 `g.name<>''` 条件（零净增 Go 行数）。
- 提交推送至 `origin/main` 与 `gitlab/main`，通过临时 CI 分支构建校验 Linux `amd64` 生产镜像，在 BeroHost-DE 备份后安全升级（含 `00038_show_contacts` 迁移与新 worker 接管），完成公网实测与私有机器管理仓库同步。

### 明确不做什么
- 不修改、不提交、不还原工作区中已存在的 `AGENTS.md` 本地改动。
- 不修改 `CPlay.vue` 的既有对外行为，不影响 `ui.test.ts` 旧模板对拍基线。
- 不使用真实用户账号代做第三方 OAuth 授权登录。

## 验收标准

1. Go 全套门禁（`gofmt`、`go vet ./...`、`staticcheck ./...`、`govulncheck ./...`、`go test ./...`、`sjtuow apigen` + `git diff --exit-code`）全绿，非测试 Go 代码行数 ≤ 17,644。
2. Web 全套检查（`vue-tsc --noEmit`、`@sjtu-ow/styles` 构建、`@sjtu-ow/site` 17 个单测文件含 `guards.test.ts`、SSR 构建、`budget.mjs`、`styles.test.mjs`、`@sjtu-ow/admin` 单测与构建）全绿。
3. 生产构建 `browser-check.mjs` 与 Chrome 截图实测（真实 Go 数据 + 含分组/彩色头像桩数据、1280px 浅深色与 375px 移动端）均零 CSP 违规、零内联 `style`、零控制台错误、零横向溢出。
4. `main` 双推及远端 CI 全绿，Linux `amd64` 镜像校验通过并完成 BeroHost-DE 备份升级、健康四项、schema 38、新 worker 接管及公网页面验收。
