# 311 基于 310 界面的功能收束、残余代码清理、后端 1/3 架构重构与全链路加载提速

## 背景与用户要求

1. **视觉与前台减法基线**：卸载第三方 `hallmark` 技能，严格回到 `310` 轮既有设计语言（无边框色调层级、双层旋转交大齿轮校徽、昼夜山脊天际线与明暗模式），在此基础上按新定位收束为 5 个一级板块（`首页`、`活动`、`新闻`、`战队` 静态校队配置、`成员`）与个人资料新规则（3 位置多选全选为「全能」、多游戏 ID + 可选 `#xxxx` 后缀默认公开、段位可选 + `show_rank`、联系方式可选 + `show_contacts`）。
2. **后台减法与全仓残余代码清理**：同步精简管理后台（`apps/admin`），并按用户追问彻底清除 `server/` 与 `web/` 中所有已取消概念（`整队报名`、`自建战队`、`内战`、`分队`、`队伍编排`、`报名审核` 等）的残留常量、包、接口与前端组件。
3. **架构复核与后端代码量压缩至 1/3 以内**：在不改变任何保留功能、接口契约、权限门禁与校验语义的前提下，重构 `server/` 包结构使其层次清晰高内聚，并将后端 Go 代码量从 `065907b` 基线（非测试 `52,934` 行，含测试总计 `80,131` 行）缩减至 1/3 以内（非测试 `≤ 17,644` 行，总计 `≤ 26,710` 行）。
4. **全链路加载速度优化**：优化后端热点读查询、Node SSR 静态分发与前后台 SPA 路由模块及数据预取，使页面首屏与客户端换页无比迅速。
5. **流程例外与关联阻塞修复记录（按 `AGENTS.md` 记入本文件与 `STATUS.md`）**：
   - 用户明确指示「后续及时 commit，这样就算出错也方便回滚」，因此本轮在主分支采用里程碑式分步本地提交（`311(1)`..`311(4)`），属于当轮用户授权例外，不改变仓库长期单轮单提交规则。
   - `sh scripts/check.sh` 中 `govulncheck` 检出 Go `1.26.11` 标准库 `net/http` 与 `mime/multipart` 新公告（`GO-2026-7037`、`GO-2026-7039`、`GO-2026-7049`、`GO-2026-7051`、`GO-2026-7052`），按常驻约束一并将 `server/go.mod` 与 `deploy/Dockerfile.server` 升级至 `1.26.12`。

## 本轮范围

### 做什么
1. **前后台功能减法与残余代码清零**：
   - 前台收束为 `首页 / 活动 / 新闻 / 战队 / 成员`，`web/apps/site/src/data/teams.ts` 驱动静态交大校队一队与青训队展示，废弃路径（`/teams/new/`、`/teams/:id/*`、`/me/teams/`、`/scrims/*`、`/me/scrims/`、`/tournaments/:id/register/`、`/registrations/:id/`）保留 301 跳转。
   - 后台移除战队管理、报名审核、内战管理、队伍编排板与自动分队页面及对应 Go 模块（`internal/teams`、`internal/registrations`、`internal/scrims`），赛事统一为「活动」（仅个人报名名单、签到导出、通知与状态管理）。
   - 个人资料支持三位置多选（三项全选展示「全能」）、可选 `#xxxx` 战网后缀的多游戏 ID（成员主页默认公开）、可选段位与 `show_contacts` 公开联系方式（`00038_show_contacts.sql`）。
2. **后端架构重构与 ≤ 1/3 代码量收敛**：
   - 将 `server/` 收敛为 **18 个高内聚单文件包**：`cmd/sjtuow`、`db`、`internal/app`、平台层 9 包（`api`、`auth`、`clock`、`crypto`、`db`、`jobs`、`mail`、`markdown`、`media`）与领域层 6 包（`accounts`、`backoffice`、`content`、`fonts`、`notify`、`tournaments`）。
   - 通过 `sjtuow apigen` 重新生成 `web/packages/api/src/gen/*` 与 `docs/api-reference.md`。
3. **加载速度优化**：
   - Go 后端：SQLite 读池连接上限提升并开启 `temp_store(MEMORY)`、`cache_size(-32000)`、`mmap_size(128MB)`；实现随 `WriteTx` 提交代数即时失效的进程内读缓存 `db.Cached` 与并发读执行器 `db.Parallel`，覆盖 `/api/session`、`/api/page/home`、`/api/page/news`、`/api/page/news/{slug}`、`/api/tournaments`、`/api/members`、`/api/members/{id}`、媒体池与排版 CSS 指针。
   - Node SSR（`web/apps/site/server.ts`，保持 `≤ 300` 行）：缓存 `staticImgRoot` 解析结果，静态资源增加有界内存缓冲与 `ETag` / `If-None-Match` `304` 响应。
   - 前台与后台 SPA：`dynamicPage` 全量开启 `earlyLoad` 并行拉取模块与数据；前台客户端增加写操作即时清空的短 TTL GET 响应缓存与并发请求去重、空闲态一级导航模块预热、链接悬停/聚焦/触控模块预加载与按下瞬间数据预取；后台 `createAdminSession` 并行就绪会话与导航消除侧栏二次布局闪烁，并将站内路由预热扩展至全部后台链接。
4. **整组检查、真实浏览器回归与基准实测**：
   - 跑通 `sh scripts/check.sh`、`browser-check.mjs`（含 `comments-browser-check.mjs` 23/23）及真实种子库端到端延迟测试与截图核验。

### 明确不做什么
- 不修改冻结旧站 Django 代码。
- 不手改 `web/packages/api/src/gen/` 或 `docs/api-reference.md`。
- 不新增任何外部 Go / npm 依赖，不放宽严格 CSP。
- 未经用户授权不执行任何服务器部署。

## 验收标准

- `find server -name '*.go' ! -name '*_test.go' | xargs wc -l` `≤ 17,644` 行（基线 `52,934` 的 1/3），总 `.go` 行数 `≤ 26,710` 行（基线 `80,131` 的 1/3）。
- `sh scripts/check.sh` 退出码 `0`（`gofmt`、`go vet`、`staticcheck`、`govulncheck`、`go test ./...`、`sjtuow apigen` 无 diff、`pnpm install --frozen-lockfile`、`pnpm test` 全绿）。
- `node browser-check.mjs` 输出 `COMMENTS-BROWSER-CHECK 23/23` 与 `BROWSER-CHECK-OK`。
- 真实 Go + 生产构建 SSR 实测延迟与前后台截图核验无异常。
