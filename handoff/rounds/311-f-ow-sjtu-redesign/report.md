# 311 实现报告

## 结果

1. **前后台功能减法与残余代码清零（基于 `310` 视觉体系）**：
   - 卸载第三方 `hallmark` 技能并严格保持 `310` 轮设计体系（无边框色调层级、双层旋转交大齿轮校徽、昼夜山脊天际线、明暗模式与严格 CSP）。
   - 前台一级导航收束为 `首页 / 活动 / 新闻 / 战队 / 成员`：`/teams/` 由前端静态结构化数据 `web/apps/site/src/data/teams.ts` 驱动展示交大校队一队与二队/青训队阵容、荣誉与选拔说明；个人资料与成员主页接入三位置多选（三项全选展示为「全能」）、可选 `#xxxx` 战网后缀的多游戏 ID（默认在成员主页公开展示）、可选段位（`show_rank`）与可选公开联系方式（`00038_show_contacts.sql` `show_contacts`）。
   - 彻底清理 `server/`、`web/apps/site`、`web/apps/admin` 与浏览器回归脚本中的已下线概念残余（整队报名 `ModeTeam`、自建战队 `internal/teams`、报名审核 `internal/registrations`、内战 `internal/scrims`、自动分队与队伍编排板），废弃前台与后台旧路径统一保留 301 / 路由重定向至新入口。

2. **架构复核与后端代码量压缩至 ≤ 1/3 基线**：
   - 在全部保留功能、接口路径、权限门禁与校验规则不变的前提下，将 `server/` 由 37+ 个零散包 / 160+ 个文件收敛为 **18 个高内聚单文件包**（每包仅 1 个非测试 `.go` 文件）：
     - 入口与公共上下文：`cmd/sjtuow`、`db`、`internal/app`
     - 平台层（9 包）：`internal/platform/{api,auth,clock,crypto,db,jobs,mail,markdown,media}`
     - 领域层（6 包）：`internal/{accounts,backoffice,content,fonts,notify,tournaments}`
   - 代码量对比（相对 `065907b` 基线）：
     - **非测试 Go 代码**：`52,934` 行 → **`17,642` 行**（**`33.33% ≤ 1/3` 目标上限 `17,644` 行**，缩减 `66.67%`）。
     - **含测试全部 Go 代码**：`80,131` 行 → **`20,946` 行**（**`26.14% ≤ 1/3` 目标上限 `26,710` 行**，缩减 `73.86%`）。
   - 接口注册表经 `sjtuow apigen` 单向生成 `web/packages/api/src/gen/*` 与 `docs/api-reference.md`（共 120 个注册接口）。

3. **全链路加载速度优化与 Go 1.26.12 标准库漏洞升级**：
   - **Go 后端**：SQLite 读池连接上限扩容并开启 `temp_store(MEMORY)`、`cache_size(-32000)`、`mmap_size(128MB)`（读池去除 `_txlock=immediate` 避免阻塞只读快照事务）；新增随 `WriteTx` 提交代数即时清零的 2s TTL 热点读缓存 `db.Cached` 与并发读执行器 `db.Parallel`，加速 `/api/session`、`/api/page/home`、`/api/page/news`、`/api/page/news/{slug}`、`/api/tournaments`、`/api/members`、`/api/members/{id}`、媒体池递归 CTE 与排版 CSS 指针查询。
   - **Node SSR（`web/apps/site/server.ts`，269 ≤ 300 行）**：缓存 `staticImgRoot()` 目录探测，静态资源增加有界内存缓冲（≤ 128 文件 / 单文件 ≤ 2MB）与 `ETag` / `If-None-Match` `304 Not Modified` 快速响应。
   - **前台与后台 SPA**：`routes.ts` 全量 `dynamicPage` 开启 `earlyLoad: true`（受 `authBlocked` 保护），消除组件 chunk 下载与接口请求的串行瀑布；`entry-client.ts` 增加写操作前后即时清空的 8s 客户端 GET 缓存（`structuredClone` 隔离，评论列表与后台预览除外）及并发请求去重、空闲态主导航 chunk 预热、`pointerover`/`focusin`/`touchstart` 路由 chunk 预加载与 `pointerdown` 数据预取；后台 `createAdminSession` 并行等待会话与导航消除侧栏二次渲染闪烁，`installAdminLinks` 扩展至预热全部站内 `/admin/` 链接。
   - **安全升级**：`govulncheck` 检出 Go `1.26.11` 标准库新公告（`GO-2026-7037/7039/7049/7051/7052`），同步将 `server/go.mod` 与 `deploy/Dockerfile.server` 升至 `1.26.12`，漏洞归零。

## 验收与实测数据

- **整组 CI 检查**：仓库根目录执行 `sh scripts/check.sh` 退出码 `0`：
  - Go 段：`gofmt`、`go vet ./...`、`staticcheck ./...`、`govulncheck ./...`（0 漏洞）、18 包 `go test ./...`（另有 `-race` 并发专项覆盖 `db`/`content`/`accounts`/`tournaments`）、`sjtuow apigen` + `git diff --exit-code` 全部通过。
  - Web 段：`pnpm install --frozen-lockfile`、`vue-tsc --noEmit`、`@sjtu-ow/site` 单测 + SSR 构建 + `budget.mjs`、根级样式守卫单测、`@sjtu-ow/admin` 单测 + Vite 构建全部通过。
- **真实无头 Chrome 浏览器回归**：
  - 前台：`cd web/apps/site && node browser-check.mjs` 通过（首屏 SSR 水合零 `#main` 替换、严格 CSP 正负向探针、客户端换页与后退、深浅色菜单、右键菜单、无脚本 8s 横幅、404 独立错误页、登录/注册/验证码/活动个人报名全链路，以及 `COMMENTS-BROWSER-CHECK 23/23`、输出 `BROWSER-CHECK-OK`）。
  - 后台：`cd web/apps/admin && node browser-check.mjs` 通过（CodeMirror ShadowRoot + CSP、自动保存、图片上传选用、深浅色与站内 SPA 换页、旧链接跳转只读活动报名名单与 375px 视口、投稿者/无权限/访客门禁、401 保留草稿与 CSP 负向探针，输出 `ADMIN-BROWSER-CHECK-OK STUB-API`）。
- **本地真实种子库 + 生产构建 SSR 端到端延迟实测（10 次预热 + 100 次请求）**：
  - Go JSON API：`GET /api/members` p50 `0.296ms`（p95 `0.637ms`）、`GET /api/tournaments` p50 `0.404ms`（p95 `1.007ms`）、`GET /api/page/home` p50 `0.491ms`（p95 `1.021ms`）、`GET /api/members/1` p50 `0.528ms`（p95 `1.107ms`）、`GET /api/session`（访客）p50 `0.551ms`（p95 `1.154ms`）、`GET /api/session`（登录成员）p50 `0.848ms`（p95 `1.625ms`）、`GET /api/page/news/welcome` p50 `1.063ms`（p95 `1.600ms`）。
  - 生产构建 Node SSR 完整页面渲染：`GET /teams/` p50 `1.968ms`（p95 `3.179ms`）、`GET /members/` p50 `2.031ms`（p95 `4.096ms`）、`GET /tournaments/` p50 `2.786ms`（p95 `6.767ms`）、`GET /`（访客）p50 `3.063ms`（p95 `5.159ms`）、`GET /`（登录成员）p50 `3.186ms`（p95 `4.247ms`）、`GET /news/welcome/` p50 `3.256ms`（p95 `4.516ms`）。
  - 静态资源内存分发（`server.ts`）：183KB 入口 JS `200` 响应 p50 `0.369ms`（p95 `1.119ms`），`If-None-Match` `304` 响应 p50 `0.152ms`（p95 `0.297ms`）。
  - 真实 Chrome 客户端 SPA 换页耗时（`$router.push`）：首次换页 `2.0ms–17.0ms`，缓存命中换页 **`1.3ms–3.4ms`**。
- **未执行项**：未经用户授权，未访问或部署任何远程测试机与正式站服务器。
