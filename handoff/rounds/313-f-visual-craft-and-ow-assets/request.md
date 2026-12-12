# 313 前台视觉工艺升级、全量官网英雄素材库与方转长主色渐变卡片

## 背景

在完成 `311` 功能收敛与 `312` 成员展示初版上线后，用户通过交互原型（Demo v1 → Demo v2）评审确认了新一版前台视觉与默认素材方案：
1. **保持站点现有业务功能不变**（不新增试训申请等业务入口），完整支持亮色与暗色双模式；
2. **首页保留原站大尺寸半透明双层旋转交大校徽与昼夜动态天际线背景**，各二级栏目页头同样保持昼夜动态场景底图，辅以守望先锋战术斜切标题标识与细节质感打磨；
3. **下载全量《守望先锋》国服官网英雄方形头像与多张官方无字海报/英雄原画，并生成更丰富的战术矢量活动默认封面库**：
   - 活动未手动上传封面时，从多套守望先锋战术矢量封面库中按 ID 确定性分配；
   - 新闻未手动设置封面时，从预下载的官网高清无字英雄原画/动画海报库中按 ID 确定性分配；
   - 成员未上传头像时，从预下载的全部 55 位官网 `1:1` 方形英雄头像中按用户 ID 确定性分配；
4. **重构成员与战队卡片为「1:1 方形头像不裁脸 + 主色提取渐变蒙版延展长方形」构图**：将 `1:1` 方形头像固定于卡片一端（横向宽卡靠右、分组竖向海报卡靠顶、个人主页横幅靠右），通过离屏 Canvas 实时采样头像高饱和主色（`--tone-bg` / `--tone-mid`）并经同源 CSSOM 注入，配合 CSS `mask-image` 让方形头像边缘向实色区平滑消融为零接缝长方形，文字与标签均置于深色不透明区。

同时，用户确认工作区现有的 `AGENTS.md` 单行改动（允许本机直接运行编译与测试）随本轮一并提交并双推 `origin` 与 `gitlab`，本轮暂不部署生产服务器。

## 本轮范围

### 做什么
1. **先行更新设计文档与第三方素材声明**：更新 `docs/design-next.md`、`docs/design-details.md` 与 `THIRD_PARTY_NOTICES.md`，记录全量官网英雄头像/海报本地静态回退机制、战术矢量活动封面库，以及 `1:1` 方形头像经主色渐变蒙版延展为长方形卡片的视觉规格。
2. **构建本地同源静态素材库（满足 `img-src 'self'` 严格 CSP 与零跨域 Canvas 取色）**：
   - 从 `https://ow.blizzard.cn/heroes/` 抓取并压缩全部 **55 位官方英雄 `1:1` 方形头像**至 `web/apps/site/public/assets/ow/avatars/<slug>.webp`；
   - 从 `https://ow.blizzard.cn/media/` 与英雄详情原画抓取并压缩 **24 张官方 16:9 无字海报与英雄原画**至 `web/apps/site/public/assets/ow/posters/poster-01.webp` … `poster-24.webp`；
   - 生成 **20 款不同主题的守望先锋 × 交大战术矢量活动封面**至 `web/apps/site/public/assets/ow/tactical/event-01.svg` … `event-20.svg`，并保留可复现的资源同步/生成脚本。
3. **升级前台组件、样式与主色提取算法**：
   - `web/apps/site/server.ts` 补齐 `.webp` / `.jpg` / `.jpeg` 静态响应 MIME，确保 `X-Content-Type-Options: nosniff` 与 `STRICT_CSP=1` 下静态 WebP 正常解码取色；
   - `web/packages/shared/src/pictures.ts` 接入 55 位英雄头像、24 张官网海报与 16 款战术活动封面的确定性回退函数；
   - `PostCard.vue`、`ArticleDetail.vue`、`CTournamentCard.vue`、`Tournaments.vue`、`TournamentDetail.vue`、`Home.vue`、`CAvatar.vue` 接入新默认封面/英雄头像回退（停用账号 `is_active === false` 仍严格保持无图首字回退）；
   - `web/apps/site/src/card-tone.ts` 升级为色环向量主色采样 + 浅肤色降权 + 宝石暗调钳制（相对亮度 `0.048..0.095`，白字对比度 `≥ 7.2:1`），同时输出 `--tone-bg` 与 `--tone-mid`（透明底英雄立绘背光），保持零内联 `style` 属性；
   - `web/packages/styles/input.css`、`MemberCard.vue`、`MemberWideCard.vue`、`MemberDetail.vue`、`Teams.vue` 升级为 `1:1` 不裁切方形头像端置 + `mask-image` 零接缝主色渐变长方形卡片，并升级顶栏 `BrandMark.vue` 齿轮裂环标志、栏目斜切战术标识与亮暗双模式细节。
4. **测试修正与全量验收**：更新受默认占位路径与主色亮度上限变更影响的单测并补充新规则变异验证，运行 Go 整组、Web 整组（含 `guards.test.ts` 与 `budget.mjs`）、`browser-check.mjs` 及亮暗双模式 + 移动端无头 Chrome 视觉截图核验。

### 明确不做什么
- 不新增任何站点业务功能或试训申请入口，不改动后端 API 契约或数据库 schema；
- 不修改冻结的旧站 Django 目录（`static/img/` 原有占位图保留不动，新栈资源全部置于 `web/apps/site/public/assets/ow/`）；
- 不新增任何 npm 或 Go 第三方依赖；
- 不登录或部署正式站（`BeroHost-DE`）。

## 任务

1. **文档与版权声明更新**：更新 `docs/design-next.md`、`docs/design-details.md`、`THIRD_PARTY_NOTICES.md`。期望：权威文档先于代码反映设计决定与暴雪美术素材版权归属。
2. **全量官网素材抓取压缩与 20 款战术活动封面生成**：生成 `web/apps/site/public/assets/ow/{avatars,posters,tactical}/` 全部文件。期望：55 张 `256×256` 透明通道 WebP 头像、24 张 `960×540` 16:9 WebP 海报、20 张 `16:9` 战术 SVG 封面全部存在且体积紧凑，不计入首屏 JS/CSS gzip 预算。
3. **默认封面/英雄头像接入与主色渐变方转长卡片实现**：完成 `shared`、`ui`、`styles`、`site` 代码升级。期望：亮暗双模式、桌面与 375px/390px 移动端渲染无接缝、无裁脸、零内联 `style`、零 CSP 报错。
4. **整组检查、浏览器回归与提交双推**：运行 `scripts/check.sh`、`browser-check.mjs` 及无头 Chrome 多页面亮暗截图检查，编写 `report.md`、`review.md` 与 `STATUS.md`，连同 `AGENTS.md` 提交并双推 `origin` 与 `gitlab`，核验对应 SHA 的 GitHub Actions CI 全绿。

## 验收标准

- `sh scripts/check.sh`（Go 整组 + `apigen` 零差异 + Web `typecheck` / `site test` / `budget.mjs` / 根 `vitest` / `admin test`）退出码 `0`；
- `cd web/apps/site && node browser-check.mjs "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` 退出码 `0`（`STRICT_CSP=1` 零 CSP 违规、水合零替换、评论 23/23 通过）；
- 无头 Chrome 桌面 `1280px` 与手机 `375px` 亮/暗模式下实测 `/`、`/tournaments/`、`/news/`、`/teams/`、`/members/`、`/members/<id>/`：零运行时错误、零横向溢出、零内联 `style` 属性，大尺寸旋转校徽与昼夜天际线背景、战术活动封面、官网新闻海报、55 英雄头像及方转长主色渐变卡片视觉表现与 Demo v2 一致。
