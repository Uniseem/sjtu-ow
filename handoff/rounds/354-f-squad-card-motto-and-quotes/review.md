# 354 复核结果

## 结论

自查通过（按 `handoff/README.md` 连续修复规范标「自查通过」，待后续独立复核）。

## 验证记录

1. **Go 整组检查与契约一致性**：本机跑通 `gofmt -l .`、`go vet ./...`、`staticcheck ./...`、`govulncheck ./...`（0 漏洞）、`go test ./...`（全包通过）与 `go run ./cmd/sjtuow apigen`，确认生成的 `web/packages/api/src/gen/index.ts` 与 `docs/api-reference.md` 完全一致、无手工改动。
2. **Web 整组检查与生产构建**：`cd web && pnpm test` 全绿退出 0（`vue-tsc --noEmit`、site 17 文件 / 206 测试 + client/SSR 构建、根 3 文件 / 13 测试、admin 3 文件 / 5 测试 + 构建）。
3. **前后端双端变异必红验证**：
   - Go 侧破坏 `users.motto` 继承后 `TestTeamsPublicAndAdminAPI` 立即失败（退出码 1）；
   - Web 侧破坏 `isRedundantSquadRoleName` 与 `resolveSquadDeclaration` 优先级后 `squad-card.test.ts` 4 项测试全部失败（退出码 1）；两处恢复后重跑全绿。
4. **实机截图目检与自查返修**：
   - 首轮截图目检抓到三处问题并当场修复：① 一言公益 API 原含 `c=a`（动画）分类时可能返回二次元搞笑台词，已收紧为 `c=d&c=i&c=k`（文学、诗词、哲学）；② 单行 ID（`Zen #3333`）与双行昵称+ID（`真实选手` + `RealTank#1234`）混排时中部宣言牌高度差约 `17px`，已为 `.c-tm-card__identity` 增加 `min-height: 2.375rem` 使整行宣言顶线严格齐平；③ 移动端 `390px` 双列卡片角标略压头像上缘，已缩小移动角标并增加头像上间距。
   - 复拍 `Zen#3333` 单卡特写、`/teams/` `1440px` 全排、首页战队区 `1440px` 5 列及 `/teams/` `390px` 双列截图，确认无「副奶/主奶」残留、版面均衡、零横向溢出、零控制台报错。

## 发现的问题

- 自查发现的一言分类筛选、同行宣言框水平对齐与移动端角标间距三处细节均已在本轮内修复并复验通过，无遗留阻塞问题。

## 判断里最没把握的

- 服务端采用一言公益接口（`https://v1.hitokoto.cn/?c=d&c=i&c=k&min_length=6&max_length=26`）异步温热池，既遵守了全站 `connect-src 'self'` CSP 又不增加访客首屏延迟；若未来希望纯游戏/电竞语录风格而非文学诗词哲学风格，也可将回退池或分类按需调整。
- `isRedundantSquadRoleName` 覆盖了常见守望先锋位置/副位置占位词（主坦/副坦/主奶/副奶/输出/支援/全能补位/教练等）；若某位真实玩家恰好取名为纯位置词（如昵称就叫「教练」）且填了 `game_id`，卡片会优先展示其 `game_id` 避免与右上角角标重复。

## 文档更新

- 更新 `docs/design-next.md`（第 9 节变更记录与 338 战队章节第 4 条）及 `sjtuow apigen` 生成的 `web/packages/api/src/gen/index.ts`。
- 更新 `handoff/STATUS.md`，并将超出 3 条上限的 351 轮摘要归档至 `handoff/archive/status-recent-351.md`。
