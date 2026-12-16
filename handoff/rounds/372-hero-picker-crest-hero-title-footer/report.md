# 372 报告：常用英雄游戏内选择器、交大守望融合矢量徽标、首页标题配色与页脚精简

## 做了什么

1. **个人设置可选常用英雄（`0–3` 位）与《守望先锋》游戏内英雄选择界面**：
   - **数据库与后端接口**：新增迁移 `server/db/migrations/00045_user_heroes.sql`（`users.heroes_json TEXT NOT NULL DEFAULT '[]'`，schema 升至 `45`）；在 `server/internal/accounts/accounts.go` 新增覆盖全量 55 位《守望先锋》官方英雄的 `UserHeroCatalog` 与 `ValidateUserHeroes`（兼容英雄英文代号、规范中文名与常见别名，自动去重并校验上限 `0–3` 位），接入 `GET/PATCH /api/me/profile`（乐观锁 `base_version` 与字段级错误回执）、`GET /api/members`、`GET /api/members/{id}`、个人数据导出及账号注销清零；在 `server/internal/accounts/teams.go`（`squadMemberRows` / `PublicTeams`）实现当关联真实用户的战队条目未单独设置 `heroes` 时自动继承其个人常用英雄；更新 `/api/mcp` 工具描述并通过 `sjtuow apigen` 重新生成 `web/packages/api/src/gen/*` 与 `docs/api-reference.md`。
   - **游戏内风格英雄选择器与前台展示**：在 `web/packages/shared/src/pictures.ts` 整理全量 55 位英雄职责名录（坦克 15／输出 25／支援 15），新建 `web/apps/site/src/components/HeroPicker.vue` 并嵌入 `/me/`（`Profile.vue`），采用深色战术竞技台布局——顶部 3 个斜切出战槽位（支持点击卸下与一键清空，完全非必填）与职责筛选标签，下方按「坦克 | 输出 | 支援」三栏职责陈列斜切英雄肖像磁贴、橙金高亮选中框与槽位角标，完整接入 `0.7s` 无操作自动保存与状态胶囊/吐司；成员详情页（`/members/<id>/`）同步新增常用英雄战术铭牌条。
2. **「交通大学 × 守望先锋」融合圆形校徽高精度矢量重绘与全站替换**：
   - 采样参考样图几何参数并提取交大校徽外圈双同心圆环、上方传统篆书「學 大 通 交」、下方 `SHANGHAI JIAO TONG UNIVERSITY` 与 40 齿机械齿轮精确贝塞尔矢量轮廓，配白色圆盘底衬、交大钴蓝 `#1F4E9E` 与中央零接缝闭合的《守望先锋》橙金 `#F99E1A` 上弧及深炭灰 `#41454B` 裂环双锋矢量路径，重绘出纯矢量 `static/img/favicon.svg` 与 `web/packages/ui/src/brand-crest.svg`。
   - 由 `1024×1024` 矢量超采样生成 `static/img/favicon.ico`（16/32/48 多尺寸）、`static/img/apple-touch-icon.png`（180×180 白底衬防 iOS 黑角）、`static/img/icon-192.png` 与 `static/img/icon-512.png`，并同步更新前台 `BrandMark.vue`、后台 `AdminTop.vue`、`web/apps/admin/index.html` 及独立错误页/维护页顶部标志。
3. **首页主标题「上海交通大学 / 守望先锋社区」双层金属质感配色重设**：
   - 在 `web/packages/styles/input.css` 将 `.c-hero__title` 由纯白平涂升级为双层电竞金属渐变：首行「上海交通大学」采用冰银钢蓝金属高光渐变（`#FFFFFF → #EFF5FF → #BCD4F8`），次行「守望先锋社区」采用 `900` 字重的暖阳金至熔金橙金属渐变（`#FFF6D2 → #FFC752 → #F99E1A → #E95D12`），配合后置 `filter: drop-shadow` 暗场立体投影与底部斜切双色辉光横条，在四段视频明暗背景帧上均层次分明。
4. **移除页脚底部免责与版权声明小字，将 HarmonyOS Sans 字体说明迁入「关于我们」**：
   - 移除 `SiteFooter.vue` 底部整栏 `.c-footer__legal` 小字及 `error-page.ts`、`api.go`、`deploy/error_pages_new/maintenance.html` 底部 `<footer>` 声明；在 `server/cmd/sjtuow/main.go` 的 `bootstrapSitePageBodies["about"]` 中加入「字体与排版说明」章节（注明使用 HarmonyOS Sans 字体），保留简洁结构供用户后续扩写关于页内容。

## 验证结果

1. **Go 全量测试与客户端代码生成**：
   - `cd server && go run ./cmd/sjtuow apigen && go test ./...`：17 个测试包全部通过（含新增 `TestUserHeroesSelectionValidationAndSquadInheritance` 覆盖 `0–3` 位英雄归一化、去重、`>3` 与非法英雄拒绝、`MemberDetail` / `ShowcaseMembers` 投影及 `PublicTeams` 自动继承）。
2. **前端类型检查、单测与生产构建**：
   - `cd web && pnpm test`：`vue-tsc --noEmit`、`@sjtu-ow/site`（含新增 55 英雄选择器与成员详情常用英雄 SSR 单测、页脚与错误页无免责声明断言）、根工作区单测及 `@sjtu-ow/admin` 生产构建全部通过；`web/apps/site/server.ts` 保持 `276` 行（`<= 300` 行上限），前台模板零内联 `style` 属性。
3. **三条双向变异测试（`mutate-372.mjs`）**：
   - `M1-backend-max-3-heroes`（放宽后端 `> 3` 上限）→ 红灯击杀，还原后绿灯；
   - `M2-footer-legal-strip-removed`（回插页脚 `.c-footer__legal` 声明）→ 红灯击杀，还原后绿灯；
   - `M3-heropicker-slot-binding`（断开 `HeroPicker` 选中映射）→ 红灯击杀，还原后绿灯（`ALL_3_BIDIRECTIONAL_MUTATIONS_KILLED_AND_RESTORED`）。
4. **本地 Go + Node SSR（`STRICT_CSP=1`）+ 无头 Chrome 全链路实测与视觉核验（`verify-372.mjs`）**：
   - 全新库迁移至 schema `45` 并 `bootstrap` 后，实测首页交大守望融合徽标与双层金属渐变标题、无底部小字的精简页脚、`/about/` 鸿蒙字体说明、五项静态图标 `200`、`/me/` 游戏内英雄选择器点选「源氏／安娜／温斯顿」+ 第 4 位上限提示 + `0.7s` 自动保存落库、`/members/1/` 常用英雄展示与 `/teams/` 校队卡片自动继承全部通过，全程零 CSP 违规与零控制台异常（`ALL_LOCAL_372_E2E_CHECKS_PASSED`）。
