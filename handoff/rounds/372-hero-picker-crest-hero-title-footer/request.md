# 372：常用英雄游戏内选择器、交大守望融合矢量徽标、首页标题配色与页脚精简

## 用户需求与授权

用户附上两张参考图片（交大 × 守望先锋融合圆形校徽样图、页脚底部声明小字截图），明确提出四项改动（并延续此前「全程自主决策、完成后直接发版部署正式站」的明确授权）：

1. **个人设置新增常用英雄选择（最多 3 个，非必填，模仿游戏内界面）**：
   - 在个人资料页（`/me/`）增加常用英雄选择，每位用户可自由选 `0–3` 位英雄（非必填，支持随时取消或清空），接入既有 `0.7s` 无操作自动保存与状态回执。
   - 选择界面模仿《守望先锋》游戏内英雄选择台（顶部 3 个斜切出战英雄槽位 + 下方按「坦克 / 输出 / 支援」三大职责分区陈列全部 55 位本地官方英雄斜切肖像磁贴）。
   - 成员详情页（`/members/<id>/`）展示成员已选常用英雄；当真实用户关联进战队（`/teams/`）且战队条目未单独覆盖 `heroes` 时，自动继承其个人常用英雄。
2. **网站图标按参考样图 SVG 矢量重绘**：
   - 识别用户提供的交大 × 守望先锋融合圆形徽标（白色圆盘底衬、交大钴蓝双同心圆环、上方传统篆书「學 大 通 交」、下方 `SHANGHAI JIAO TONG UNIVERSITY`、40 齿机械齿轮内环，齿轮中央嵌《守望先锋》橙金上弧与深炭灰裂环双锋标志），以纯矢量路径重绘为高清 SVG。
   - 替换全站图标：`static/img/favicon.svg`、`favicon.ico`（16/32/48 超采样）、`apple-touch-icon.png`（180×180）、`icon-192.png`、`icon-512.png`、前台顶栏与页脚 `BrandMark`、后台 `AdminTop` 与 `admin/index.html`、以及错误页与维护页品牌标识。
3. **重设网站首页「上海交通大学 / 守望先锋社区」主标题色彩设计**：
   - 改变此前纯白文字缺乏层次的问题，设计高辨识度双层电竞金属质感配色与立体暗场边缘衬托，确保在首页四段视频背景明暗帧切换时均清晰醒目。
4. **去除底部免责与版权小字，将 HarmonyOS Sans 说明移入「关于我们」**：
   - 移除 `SiteFooter.vue` 底部整栏 `.c-footer__legal` 小字（`© 2026 SJTU-OW / 学生社团自办网站 / 不是上海交通大学官方网站 / 与游戏开发商、运营商无关 / 游戏图片版权归暴雪娱乐所有 / 字体使用 HarmonyOS Sans`）以及错误页/维护页底部的 `<footer>` 小字。
   - 将 HarmonyOS Sans 字体使用说明移入 `/about/`（「关于我们」默认骨架正文与正式站线上页面，保留便于用户后续继续改写关于页内容的结构）。

## 实施范围

- 规格与轮次文档：`docs/design-next.md`、`handoff/rounds/372-hero-picker-crest-hero-title-footer/*`、`handoff/STATUS.md`、`handoff/archive/status-recent-369.md`。
- 后端与代码生成：
  - `server/db/migrations/00045_user_heroes.sql`
  - `server/internal/accounts/accounts.go`、`server/internal/accounts/teams.go`、`server/internal/accounts/profile_test.go`、`server/internal/accounts/teams_test.go`
  - `server/internal/mcp/mcp.go`、`server/internal/platform/api/api.go`、`server/cmd/sjtuow/main.go`
  - `sjtuow apigen` 生成 `web/packages/api/src/gen/*` 与 `docs/api-reference.md`
- 图标与前端：
  - `static/img/favicon.svg`、`static/img/favicon.ico`、`static/img/apple-touch-icon.png`、`static/img/icon-192.png`、`static/img/icon-512.png`、`web/packages/ui/src/brand-crest.svg`
  - `web/packages/ui/src/BrandMark.vue`、`web/apps/admin/src/components/AdminTop.vue`、`web/apps/admin/index.html`
  - `web/packages/shared/src/pictures.ts`、`web/packages/shared/src/error-page.ts`、`deploy/error_pages_new/maintenance.html`
  - `web/apps/site/src/components/HeroPicker.vue`、`web/apps/site/src/pages/Profile.vue`、`web/apps/site/src/pages/MemberDetail.vue`、`web/apps/site/src/components/SiteFooter.vue`
  - `web/apps/site/src/pending-api.ts`、`web/apps/site/src/personal.ts`、`web/apps/site/src/personal-schema.ts`、`web/packages/styles/input.css` 及对应单测。
