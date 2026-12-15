# 355 战队选手卡补齐三位置段位栏、未填位置虚线问号徽标与长宣言自动换行

## 背景

用户预览 354 轮战队页后提出三点明确补充需求：

1. **展示选手已填段位**：「如果他们填了段位呢，也要有放段位的地方」——真实成员在个人中心填写了三位置（坦克／输出／支援）段位，虚构队员也可能需要由管理密钥补充段位，原先 `PublicSquadMember` 与 `SquadCard.vue` 均无段位展示区。
2. **未填位置用虚线段位标 + 问号**：「而且对于这里，如果有位置没填，那就用虚线搞个类似段位标的东西里面放个问号，就这样」——在三位置段位栏中，凡是未填写（或用户关闭公开展示）的位置，不应留白或写纯文字「未定级」，而是绘制与官方段位标同尺寸的**虚线勾勒六角盾形徽标，内部居中放置 `?`**。
3. **长宣言完整自动换行**：「然后那个宣言你要考虑到比较长的情况，要有自动换行」——354 轮 `.c-tm-card__motto` 使用了 `-webkit-line-clamp: 3; overflow: hidden`，当选手宣言较长（如 `note` 最多 160 字或含连续长英文串）时会被截断；应去掉行数裁切并补齐网格/弹性子项 `min-width: 0` 与 `overflow-wrap: anywhere; word-break: break-word; white-space: normal`，让长宣言完整自动折行并同排等高伸展。

## 本轮范围

**做什么**：

1. **设计草案先行**：更新 `docs/design-next.md` 第 9 节变更记录与 338 战队章节第 5 条。
2. **后端三位置段位迁移、继承与透传**：
   - 新增 `server/db/migrations/00043_squad_member_ranks.sql`：为 `squad_members` 增加可空列 `rank_tank`、`rank_damage`、`rank_support`（与 `game_accounts` 完全同口径的 `0..45` 段位分，由 `DecodeRank` 统一校验）。
   - 更新 `server/internal/accounts/teams.go`：`squadMemberRows` 读取 `COALESCE(u.show_rank, 0)` 及 `sm.rank_tank`/`rank_damage`/`rank_support`，结合已加载的 `LoadGameAccounts` 调用 `CalculatePublicRanks` 自动继承真实用户公开段位（严格遵守 `users.show_rank` 隐私开关），并允许条目级段位覆盖或为虚构队员直接配置三位置段位；`PublicSquadMember` 兼容新增 `ranks: PublicRanksResult`，管理端新增 `rank_tank`/`rank_damage`/`rank_support` 及 `clear_rank_*`。
   - 更新 `server/internal/mcp/mcp.go` 与 `skills/sjtu-ow-mcp/SKILL.md` 的战队队员参数说明，运行 `go run ./cmd/sjtuow apigen` 更新生成契约。
3. **前端 `SquadCard.vue` 段位栏、虚线问号段位标与长宣言自动换行**：
   - 在 `web/apps/site/src/squad-card.ts` 新增 `resolveSquadRankSlots` 纯函数，输出固定的 `tank` / `damage` / `support` 三格槽位状态（已填段位标签/过期状态 vs 未填虚线问号态）。
   - 在 `SquadCard.vue` 选手身份下方渲染三列段位栏 `.c-tm-card__ranks`：已填槽位显示位置图标 + `CRankEmblem` 官方段位徽章，未填槽位显示位置图标 + SVG 虚线六角盾形问号标（`.c-tm-rank__unknown`）。
   - 在 `web/packages/styles/input.css` 移除 `.c-tm-card__motto` 的 `-webkit-line-clamp` 与 `overflow: hidden`，为 `.c-tm-squad__roster > li`、`.c-home-squad__roster > li`、`.c-tm-card`、`.c-tm-card__motto-zone`、`.c-tm-card__motto` 补齐 `min-width: 0` 与 `white-space: normal; overflow-wrap: anywhere; word-break: break-word`。
   - 同步更新本地 `:8080` 预览桩（补充真实与虚构选手的全满/部分/全空段位组合及超长中英混排宣言样例），热重启 `:8080` 与 `:3000`。
4. **整组检查、双端变异验证与截图实测**：
   - 跑通 Go 整组与 Web 整组，对后端段位继承/隐私开关与前端虚线问号槽位逻辑分别做变异必红验证，并在无头 Chrome 1440 / 390 截取实机卡片核对三格段位栏、虚线 `?` 徽标与长宣言多行换行效果。

**明确不做什么**：

- 不新增外部依赖；不放宽 CSP；不部署正式站。

## 验收标准

- Go 整组、`apigen` 与 `cd web && pnpm test` 全绿，GitHub Actions CI（`go` + `web`）通过。
- 战队卡展示坦克／输出／支援三位置段位：已填位置呈现官方段位徽章，未填（或关闭公开段位）位置呈现虚线盾形 `?` 徽标；长宣言（含无空格长英文串）自动完整折行、不溢出、不截断。
