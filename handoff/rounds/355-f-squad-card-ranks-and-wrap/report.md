# 355 实现报告

## 结论

完成，自查通过，未部署。已按用户反馈为战队选手卡补齐三位置（坦克／输出／支援）段位栏：已填段位展示位置图标与官方段位徽章（`CRankEmblem`），未填（或关闭公开展示）位置展示位置图标与虚线勾勒的六角盾形问号徽标（`?`）；同时解除中部选手宣言的行数截断限制，补齐网格与弹性子项 `min-width: 0` 及中英文/无空格长串完整自动折行，确保长宣言完整展示且同排卡片等高对齐。Go 整组、`apigen`、Web 整组、双端变异验证与无头 Chrome 1440/390 截图及 130 字无空格长串折行压测全部通过，本地 `:8080` 与 `:3000` 预览已热重启生效。

## 逐条结果

1. **设计草案更新（`docs/design-next.md`）**：
   - 先行在 `docs/design-next.md` 第 9 节变更记录与 338 战队章节第 5 条落笔三位置段位栏、未填虚线问号标、长宣言自动折行及 `00043` 迁移规则。

2. **数据库迁移与后端三位置段位继承/覆盖（`server/` + `apigen`）**：
   - 新增 `server/db/migrations/00043_squad_member_ranks.sql`：在 `squad_members` 增加可空列 `rank_tank`、`rank_damage`、`rank_support`（`0..45` 约束，与 `game_accounts` 同口径）。
   - 更新 `server/internal/accounts/teams.go`：
     - `squadMemberRows` 读取 `COALESCE(u.show_rank, 0)` 与 `sm.rank_tank`/`rank_damage`/`rank_support`；
     - 关联真实有效用户时，利用已批量读取的 `LoadGameAccounts` 调用 `CalculatePublicRanks(gas[*m.UserID], m.userShowRank, now)` 自动继承三位置最高公开段位（当用户关闭 `show_rank` 时保持「未定级」不泄露隐私）；
     - 若管理接口/MCP 在队员条目上显式指定了 `rank_tank`/`rank_damage`/`rank_support`（或为不关联用户的虚构队员填写段位），经 `DecodeRank` 校验合法后覆盖对应槽位；支持 `clear_rank_tank`/`clear_rank_damage`/`clear_rank_support` 清空单位置段位。
     - `PublicSquadMember` 兼容新增 `ranks: PublicRanksResult`；同步更新 `server/internal/mcp/mcp.go`、`skills/sjtu-ow-mcp/SKILL.md`，并运行 `go run ./cmd/sjtuow apigen` 生成 `web/packages/api/src/gen/index.ts` 与 `docs/api-reference.md`。

3. **前端三位置段位栏、虚线问号徽标与长宣言自动换行（`web/`）**：
   - 在 `web/apps/site/src/squad-card.ts` 新增 `resolveSquadRankSlots`：固定按 `tank`（坦克）、`damage`（输出）、`support`（支援）顺序生成三格状态，区分已填段位（含过期态 `stale`）与未填段位（空或 `"未定级"`）。
   - 在 `web/apps/site/src/components/SquadCard.vue` 选手身份下方新增三列均分段位条 `.c-tm-card__ranks`：
     - 已填位置：彩色位置图标 + `CRankEmblem` 官方段位徽章与小段数字（或「前 500」铭牌）；
     - 未填位置：半透明位置图标 + SVG 虚线描边（`stroke-dasharray="2.7 2.1"`）六角盾形框，内部居中绘制 `?`（`.c-tm-rank__unknown`）。
   - 在 `web/packages/styles/input.css` 去除 `.c-tm-card__motto` 的 `-webkit-line-clamp: 3` 与 `overflow: hidden`，为 `.c-tm-squad__roster > li`、`.c-home-squad__roster > li`、`.c-tm-card`、`.c-tm-card__motto-zone`、`.c-tm-card__motto` 全链路补齐 `min-width: 0` 与 `white-space: normal; overflow-wrap: anywhere; word-break: break-word`，使长宣言（含无空格长英文串）完整自动折行并自然撑高同排卡片。
   - 更新本地 `:8080` 预览桩数据（覆盖单位置已填、三位置全填、三位置全空虚线 `?` 以及多行长宣言样例）并热重启 `:8080` 与 `:3000`。

## 验收输出

### 1. Go 整组检查与 `apigen`（退出码 0）

```text
$ cd server && test -z "$(gofmt -l .)" && go vet ./... && staticcheck ./... && govulncheck ./... && go test ./... && go run ./cmd/sjtuow apigen
No vulnerabilities found. Your code is affected by 0 vulnerabilities.
ok  github.com/Uniseem/sjtu-ow/server/cmd/sjtuow             0.718s
ok  github.com/Uniseem/sjtu-ow/server/internal/accounts      2.285s
ok  github.com/Uniseem/sjtu-ow/server/internal/apikeys       1.112s
ok  github.com/Uniseem/sjtu-ow/server/internal/backoffice    2.839s
ok  github.com/Uniseem/sjtu-ow/server/internal/content       1.484s
ok  github.com/Uniseem/sjtu-ow/server/internal/mcp           1.789s
ok  github.com/Uniseem/sjtu-ow/server/internal/platform/db   9.759s
ok  github.com/Uniseem/sjtu-ow/server/internal/tournaments   4.620s
（其余平台包全部 ok）
API 客户端代码与参考手册生成完成：docs/api-reference.md
Exit code: 0
```

### 2. Web 类型检查、单测与生产构建（`task-893`，退出码 0）

```text
$ cd web && pnpm test
$ vue-tsc --noEmit
$ tailwindcss -i ./input.css -o ./dist/site.css --minify (Done in 90ms)
site vitest: Test Files 17 passed (17), Tests 207 passed (207)
site client build: ✓ built in 1.12s
site ssr build: ✓ built in 1.40s
root vitest: Test Files 3 passed (3), Tests 13 passed (13)
admin vitest: Test Files 3 passed (3), Tests 5 passed (5)
admin build: ✓ built in 3.65s
Exit code: 0
```

### 3. 前后端双端变异必红验证

- **Go 变异**：人为破坏 `teams.go` 的条目级段位覆盖与 `show_rank` 门控，运行 `go test ./internal/accounts` 立即失败（`TestTeamsPublicAndAdminAPI: fictional member projection mismatch: Ranks:{... Damage:{Label:未定级}}`，退出码 1）；恢复后全绿。
- **Web 变异**：人为将 `squad-card.ts` 中 `Boolean(label && label !== "未定级")` 改为 `Boolean(label)`（把「未定级」当成已填），运行 `pnpm vitest run src/squad-card.test.ts` 立即触发 2 条测试失败（含 SSR `c-tm-rank__unknown` 数量断言红灯，退出码 1）；恢复后全绿。

### 4. 无头 Chrome 1440 / 390 截图与超长宣言折行压测（退出码 0）

```text
[TEAMS_1440_RANKS_AND_WRAP] {
  "innerWidth": 1440, "scrollWidth": 1440,
  "items": [
    {"name":"真实选手", "rankSlots":[{"title":"坦克：钻石 3","hasEmblem":true,"hasUnknown":false},{"title":"输出：未填段位","hasEmblem":false,"hasUnknown":true},{"title":"支援：未填段位","hasEmblem":false,"hasUnknown":true}], "mottoLinesApprox":4, "mottoScrollH":78, "mottoClientH":78, "mottoFitsWidth":true, "cardHeight":335},
    {"name":"Zen#3333", "rankSlots":[{"title":"坦克：未填段位","hasEmblem":false,"hasUnknown":true},{"title":"输出：未填段位","hasEmblem":false,"hasUnknown":true},{"title":"支援：未填段位","hasEmblem":false,"hasUnknown":true}], "mottoLinesApprox":2, "mottoScrollH":37, "mottoClientH":37, "mottoFitsWidth":true, "cardHeight":332},
    {"name":"千帆", "rankSlots":[{"title":"坦克：黄金 2","hasEmblem":true,"hasUnknown":false},{"title":"输出：白金 5","hasEmblem":true,"hasUnknown":false},{"title":"支援：黄金 4","hasEmblem":true,"hasUnknown":false}], "mottoLinesApprox":3, "mottoScrollH":58, "mottoClientH":58, "mottoFitsWidth":true, "cardHeight":332}
  ]
}
[STRESS_LONG_WRAP] {"innerWidth":1440,"scrollWidth":1440,"mottoHeight":141,"scrollH":139,"clientH":139,"fitsCard":true}
[TEAMS_390_RANKS] {"innerWidth":390,"scrollWidth":390,"rankFits":true}
ALL_ROUND_355_VERIFICATIONS_PASSED
```

### 5. 未跑项

- 远程编译机 `remote-check.sh`：未验证（本机已跑通完整 Go + Web 整组，推送后核验 GitHub Actions CI）。
- 正式站部署：未执行（未经用户部署授权；后续授权部署时将自动执行 `00043` 迁移）。

## 设计偏差

无。

## 未完成 / 顺带发现 / 需要确认

- **自查截图顺带发现并已优化**：首轮 `390px` 移动端双列截图目检时发现大师/宗师等带宽翼展的段位标在 `49px` 窄槽内与右侧分隔线间距偏紧（约 `1px`）；已微调 `≤520px` 下段位标高度至 `1.0625rem` 并收紧卡片左右内边距至 `0.375rem`，复拍确认移动端双列三格段位栏左右留白充裕清晰。

## 改动文件

- `docs/design-next.md`
- `server/db/migrations/00043_squad_member_ranks.sql`（新增）
- `server/internal/accounts/teams.go`
- `server/internal/accounts/teams_test.go`
- `server/internal/mcp/mcp.go`
- `skills/sjtu-ow-mcp/SKILL.md`
- `web/packages/api/src/gen/index.ts`（`sjtuow apigen` 生成）
- `web/apps/site/src/squad-card.ts`
- `web/apps/site/src/squad-card.test.ts`
- `web/apps/site/src/components/SquadCard.vue`
- `web/packages/styles/input.css`
- `handoff/STATUS.md`
- `handoff/archive/status-recent-352.md`（归档超出 3 条上限的 352 轮摘要）
- `handoff/rounds/355-f-squad-card-ranks-and-wrap/`（`request.md`、`report.md`、`review.md`）
