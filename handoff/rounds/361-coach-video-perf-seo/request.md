# 361 战队教练组组别、官网视频与高清轮播扩充、游戏 ID 输入提示、多浏览器防卡顿优化及全站 SEO 增强

## 背景

用户连续提出六项优化要求并授权自主决策、完成后直接发版部署至正式站：
> 「之后就是：0. 战队那里，单独多一个教练组的组别。1. 背景轮播图，多搞点官方好看的做自动轮换，现在的图太少了。2. 首页背景不要用这张图，去看看官方网站有没有什么视频什么的，搞下来稍微压缩一下然后拿去轮换。3. 注意一下，就是 ID 那边要提醒下无需后缀，因为后缀是在下一栏填的，以及非必填的，框里要有提示。 4. 优化前端，适配 edge、chrome、火狐等各种主流浏览器，防止卡顿，现在我感觉有点卡。5. 什么给爬虫，seo 看的站点描述啊，就是交大，上海交大，守望先锋什么的也要做一下，尽量全面，让站点容易被搜到。最后就是，仍然是所有东西自己决策，搞好了就发版部署，我睡觉去了，别来烦我。」

## 本轮范围

### 做什么
1. **战队新增独立「教练组」组别（#0）**：
   - 新增迁移 `server/db/migrations/00044_squad_kind.sql`，为 `squads` 增加 `kind TEXT NOT NULL DEFAULT 'team' CHECK (kind IN ('team', 'coach'))`。
   - `server/internal/accounts/teams.go` 在 `PublicSquad`、`AdminSquad`、`CreateSquadIn`、`SquadChanges` 兼容支持 `kind`（`coach` 编组添加成员未传 `role` 时默认 `coach`），首页 `stats.team_count` 仅统计 `kind = 'team'` 代表战队；同步更新 `skills/sjtu-ow-mcp/SKILL.md` 并执行 `sjtuow apigen`。
   - 前台 `/teams/`（`Teams.vue`）新增 `全部 / 代表战队 / 教练组` 组别切换标签，代表战队与独立教练组分块展示；同时在单支代表战队内部将参赛选手与 `role === 'coach'` 教练拆分为「队员阵容」与「教练组」两个子区，并为教练组配备专属战术徽标与铂金香槟配色。
2. **扩充栏目背景轮播图库（#1）**：
   - 从《守望先锋》官方网站（`overwatch.blizzard.com` / `ow.blizzard.cn`）采集并转码 28+ 张 `2400w` 高清英雄与主视觉横幅（覆盖哈德逊、朱诺、弗蕾娅、骇灾、D.Va、源氏、艾什、索杰恩、黑百合、安娜、拉玛刹、西格玛、法老之鹰、卡西迪、卢西奥、黑影、回声、查莉娅、半藏、布丽吉塔、毛加、伊拉锐、雾子、天使、莱因哈特、猎空等）。
   - 将新闻、活动、战队、成员四大栏目页头自动轮播由每栏 5 张（且多数仅 1200w）扩充至每栏 **10 张 `2400w` 高清官方横幅**。
3. **首页背景换为官网压缩视频自动轮换（#2）**：
   - 撤下首页首屏原静态 `heroes-lineup` 背景图，从《守望先锋》官网主视觉（`overwatch.blizzard.com` Masthead、`ow.blizzard.cn` 第六赛季主视觉及官方高人气动画短片《星光闪耀》《双龙》）精选 4 段高燃无界面纯画面片段，经 `1280×720` H.264 `faststart` 静音压缩与首帧高清 WebP 海报提取后放入 `public/assets/ow/videos/`，在首页首屏自动平滑交叉淡入轮换；同步更新 `THIRD_PARTY_NOTICES.md`。
4. **游戏 ID 无需后缀提醒与非必填框内提示（#3）**：
   - `GameAccountFields.vue`：游戏 ID 栏标题与说明明确提醒「无需带 `#后缀`，后缀在下一栏填写」，框内 `placeholder` 写明 `例如 Genji（无需填 #后缀，后缀填下一栏）`；粘贴含 `#` 的完整战网 ID 时自动把 `#数字` 拆分填入下一栏而非拼接；战网后缀栏与个人宣言等非必填输入框在 `placeholder` 内均醒目标注「选填 / 非必填」。
5. **消除前端卡顿与跨浏览器（Edge / Chrome / Firefox / Safari）深度适配（#4）**：
   - 移除 `input.css` 中持续触发主线程整页软件重绘（CPU 60–120Hz 栅格化）的全部 `background-position` 无限动画，以及 `CStageCarousel` 中逐帧重算大尺寸高斯卷积的 `filter: blur(16px)` 与全节点常驻 `will-change: filter`。
   - 重写 `CStageCarousel.vue` 为「仅渲染当前帧 + 预加载下一帧」的双节点 GPU `opacity + scale3d` 合成动画，并接入 `IntersectionObserver` + `visibilitychange` 离屏/切后台自动暂停。
   - 收敛 `App.vue` 滚动视差回退变量 `--head-scroll` 至页头元素本身并限制在 `scrollY <= 640` 区间量化更新，彻底消除 Firefox / Safari 滚动时的整树样式重算；补齐 `-webkit-backdrop-filter` 与非首屏图片 `decoding="async"`。
6. **全面搜索引擎与爬虫 SEO 增强（#5）**：
   - 升级 `meta.ts` 与各公开页标题、描述、`keywords`（全面覆盖上海交通大学、上海交大、交大、守望先锋、Overwatch、SJTU-OW、交大守望先锋社团/校队/社区等检索词）、Open Graph（`og:type`、`og:locale`、默认分享图回退）、Twitter Card 与 Schema.org JSON-LD（`WebSite`、`Organization`、`NewsArticle`、`BreadcrumbList`）。
   - 升级后端 `GenerateSitemap`（补全 `/`、`/news/`、`/tournaments/`、`/teams/`、`/members/` 核心入口页）与 `GenerateRobots`，并为 `Bootstrap` 补齐全面 SEO 默认站点简介。

### 明确不做什么
- 不新增前端或后端第三方代码依赖（保持零新增 npm / Go 模块）。
- 不取消成员个人详情页（`/members/<id>/`）既有的 `noindex` 隐私保护策略。

## 验收标准

- Go 整组检查、`sjtuow apigen`、Web 整组单测、前后端变异测试全部绿灯。
- 无头浏览器双视口实测：首页 4 段官网压缩视频自动播放与平滑轮换、四大栏目 10 图高清轮播零 `filter: blur` 零重绘动画、战队页独立「教练组」组别切换与展示、个人中心游戏 ID 框内提示与粘贴自动拆分、全站 `<title>` / `meta` / JSON-LD / `sitemap.xml` 完整输出全部通过。
