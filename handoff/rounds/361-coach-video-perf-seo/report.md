# 361 战队教练组组别、官网视频与高清轮播扩充、游戏 ID 输入提示、多浏览器防卡顿优化及全站 SEO 增强报告

## 结论

完成，自查通过。六项体验、视觉、性能与 SEO 增强已在前后端全链路落地并通过 Go 整组、Web 整组、双向变异测试与双视口无头 Chrome E2E 实测，待紧接 362 轮发版部署至 RackNerd 正式站。

## 核心改动

1. **战队新增独立「教练组」组别（#0）**
   - 新增 SQLite 迁移 `server/db/migrations/00044_squad_kind.sql`，为 `squads` 增加 `kind TEXT NOT NULL DEFAULT 'team' CHECK (kind IN ('team', 'coach'))`。
   - `server/internal/accounts/teams.go` 在 `PublicSquad`、`AdminSquad`、`CreateSquadIn`、`SquadChanges` 兼容新增 `kind`（`kind="coach"` 编组新增成员未传 `role` 时自动默认 `role="coach"`，公开查询按代表战队在前、教练组在后稳定排序）；`server/internal/content/content.go` 首页 `stats.team_count` 仅统计 `kind != "coach"` 的代表战队；同步更新 `server/internal/mcp/mcp.go`、`skills/sjtu-ow-mcp/SKILL.md` 并执行 `sjtuow apigen`。
   - `web/apps/site/src/pages/Teams.vue` 与 `web/packages/styles/input.css`：页头新增 `全部 / 代表战队 / 教练组` 组别切换标签（支持 `?group=team|coach` SSR 直达与客户端零请求切换）；独立教练组以香槟铂金（`#e6c36a`）`COACHING STAFF / 教练组` 专区呈现，代表战队内含有的 `role="coach"` 成员亦自动分区至队内底部「教练组」子栏。
2. **大幅扩充官方 `2400w` 高清背景轮播图（#1）**
   - 从《守望先锋》官方网站英雄页采集并转码新增 **30 张 `2400×702` WebP 官方英雄横幅**（连同原有 4 张共 **34 张 `2400w` 高清横幅**，单张 `30–72 KiB`）。
   - `web/packages/shared/src/pictures.ts` 将 `news`、`tournaments`、`teams`、`members` 四大栏目页头轮播由每栏 5 张（多数仅 `1200w`）扩充为每栏 **10 张 `2400w` 高清不重样轮换**。
3. **首页首屏换为官网压缩视频自动轮换（#2）**
   - 从《守望先锋》官网首屏主视觉视频（`F2P_Trailer_bug.mp4`，纯三视角电影感镜头、零字幕水印）切分并经 `1280×720` H.264 `faststart` 去音轨静音压缩为 4 段独立视频章节（`public/assets/ow/videos/hero-01..04.mp4`，单段 `785 KiB–1.15 MiB`）及对应 `1600×900` 首帧 WebP 海报（`hero-01..04.webp`）。
   - 新增 `web/packages/ui/src/CHeroVideoCarousel.vue` 并接入 `CPagehead.vue`（撤下首页原静态 `heroes-lineup` 主视觉）：首屏秒出首帧海报，水合后双缓冲 `<video>` 按序预热并 `900ms` 纯 GPU `opacity` 交叉淡入轮换，支持 `IntersectionObserver` 滚离首屏即暂停、`visibilitychange` 切后台即暂停与 `prefers-reduced-motion` 静态降级；同步更新 `THIRD_PARTY_NOTICES.md`。
4. **游戏 ID 无需后缀提醒与非必填输入框框内提示（#3）**
   - `GameAccountFields.vue`：第一栏明确标示「游戏 ID（无需带 `#后缀`）」，框内 `placeholder` 提示 `例如 Genji（无需填 #后缀，后缀在下一栏填）`，且当用户误粘贴 `Genji#51234` 时自动将 `Genji` 与 `51234` 拆分填入两栏；第二栏「战网 `#` 后缀（非必填）」框内 `placeholder` 标明 `非必填 / 选填数字后缀（无需输入 #，如 51234）`。
   - `ProfileFields.vue` 与 `ContactFields.vue`：个人宣言、联系方式等非必填项均在标签与框内 `placeholder` 补齐「非必填 / 选填」明确指引。
5. **消除前端卡顿与跨浏览器（Chrome / Edge / Firefox / Safari）性能优化（#4）**
   - 彻底移除 `input.css` 中持续触发 CPU 主线程整页软件重绘（60–120Hz 栅格化多兆像素 SVG 底纹与渐变）的全部 `background-position` 无限动画（`c-light-ground-drift`、`c-dark-*-drift`、`c-seam-glint`、`c-arena-drift`），保留完整静态战术底纹与光效缓存。
   - 重写 `CStageCarousel.vue`：淘汰原 10 节点同时挂载与 `filter: blur(16px)` 逐帧高斯模糊重光栅化，改为 SSR 仅输出首张、客户端按需异步解码（`img.decode()`）预热下一张的双节点纯 GPU `opacity + scale3d` 切换，并在滚离视口或切后台时自动暂停定时器。
   - `App.vue`：将不支持 CSS `scroll()` 时间轴浏览器（如 Firefox / 旧版 Safari）的 `--head-scroll` 写入目标从根容器 `.c-route-stage` 收敛至当前粘性页头元素本身并做量化去重，消除滚动时的整树样式失效；补齐 `-webkit-backdrop-filter` 与非首屏图片 `decoding="async"`。
6. **全面搜索引擎与爬虫 SEO 增强（#5）**
   - `web/apps/site/src/meta.ts` 及各公开页（`Home.vue`、`Teams.vue`、`Members.vue`、`Tournaments.vue`）：补齐覆盖「上海交通大学守望先锋、上海交大守望先锋、交大守望先锋、SJTU-OW、SJTU Overwatch、上海交大守望先锋社团、交大OW、高校守望先锋」的标题、描述与 `<meta name="keywords">`，补全 `og:type`、`og:locale`、默认 `1200×630` 分享图、Twitter Card 及 Schema.org `Organization` + `WebSite` + `NewsArticle` + `BreadcrumbList` JSON-LD 结构化数据。
   - `server/internal/content/content.go` 与 `server/cmd/sjtuow/main.go`：`/sitemap.xml` 补全 `/`、`/news/`、`/tournaments/`、`/teams/`、`/members/` 核心栏目入口，`/robots.txt` 显式声明 `Allow: /`，`Bootstrap` 为空库补齐全面 SEO 默认 `site_description`。

## 验证结果

- **Go 整组**：`gofmt`、`go vet ./...`、`staticcheck ./...`、`govulncheck ./...`、`go test ./...`（17 包全绿）、`sjtuow apigen` 零漂移通过。
- **Web 整组**：`cd web && pnpm test`（`vue-tsc` + `site` 17 文件 214 用例 + `admin` 全绿 + SSR/CSR 生产构建）退出码 `0`。
- **双向变异验证（`ALL_361_MUTATIONS_VERIFIED`）**：
  - Go：将 `teams.go` 教练组新增成员默认 `role = "coach"` 变异为 `"flex"` → `go test ./internal/accounts` 变红（退出码 `1`），恢复后变绿（`0`）。
  - Web：将 `Teams.vue` `isCoachSquad` 变异为 `false` → `vitest run src/teams-events.test.ts` 变红（退出码 `1`），恢复后变绿（`0`）。
- **无头 Chrome `1440×900` 与 `390×844` 全链路实测（`ALL_361_E2E_CHECKS_PASSED`）**：首页视频自动播放与章节轮换、战队教练组双模式展示与 `?group=coach` 筛选、2400w 栏目轮播按需切换、个人中心游戏 ID 框内提示与 `Genji#51234` 粘贴自动拆分、全站 `document.getAnimations()` 零 `backgroundPosition`/`filter` 重绘动画、SEO JSON-LD 与 `sitemap.xml` 全部通过。
