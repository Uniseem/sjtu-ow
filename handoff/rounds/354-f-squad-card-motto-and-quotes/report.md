# 354 实现报告

## 结论

完成，自查通过，未部署。已按用户截图与指示全面调整战队选手卡：彻底剔除与右上角位置角标重复的「副奶／主奶／第二输出」等位置称谓及与战网 ID 前缀重复的双重名字；将选手卡重排为「顶部头像 + 选手 ID → 中部选手宣言 → 底部常用英雄」三段均衡版面；后端透传真实用户的个人宣言（`users.motto`）与条目宣言（`note`），未填宣言时由服务端经公益项目 **一言（Hitokoto，`https://v1.hitokoto.cn/`，限定文学/诗词/哲学分类）** 异步温热池随机分配互不重复的短句（保持严格 `connect-src 'self'` CSP 与单接口 SSR）。Go 整组、Web 整组、前后端双端变异验证及无头 Chrome 截图实测全部通过，本地 `:8080` 与 `:3000` 预览已热重启生效。

## 逐条结果

1. **设计文档更新（`docs/design-next.md`）**：
   - 先行在 `docs/design-next.md` 第 9 节变更记录及「战队数据化与管理密钥维护」第 4 条落笔 354 轮卡片身份去重、中部宣言展示与公益一言随机名言兜底规则。

2. **后端选手宣言透传与公益一言（Hitokoto）非阻塞随机名言池**：
   - 在 `server/internal/accounts/teams.go` 的 `squadMemberRows` 关联读取 `COALESCE(u.motto, '')`；公开结构 `PublicSquadMember` 兼容新增 `motto` 与 `quote`（保留原 `note` 不变）：
     - 关联真实有效用户时，`motto` 优先取其个人中心填写的个人宣言 `users.motto`，为空再取队员条目 `note`；虚构队员取 `note`。
     - 当 `motto` 非空时 `quote` 为空串；当 `motto` 为空时，由 `FillEmptySquadQuotes` 从一言公益名言池随机无放回抽取互异短句填入 `quote`。
   - 选用公益开放项目 **一言（Hitokoto）** 接口 `https://v1.hitokoto.cn/?c=d&c=i&c=k&min_length=6&max_length=26`（限定 `d` 文学、`i` 诗词、`k` 哲学三类，避免动漫恶搞台词混入高校校队展示页）：
     - 采用带 `sync.Mutex` 的 64 条环形池：内置 18 条精选经典励志/文学短句冷启动与离线兜底，`sjtuow serve` 生产环境通过 `accounts.EnableLiveQuoteRefresh(!cfg.TestEnvironment)` 开启后台异步温热（`2.5s` 超时、`8 KiB` 响应体上限、请求节流，绝不阻塞 `GET /api/teams` 或 `GET /api/page/home`，单测环境零外网请求）。
     - `server/internal/content/content.go` 首页 `HomePage` 在返回前对缓存切片做浅拷贝后调用 `accounts.FillEmptySquadQuotes(pub.Teams)`，既不破坏 `homeCache` 并发安全，又让首页每次请求也能为未填宣言选手分配随机短句。
   - 运行 `go run ./cmd/sjtuow apigen` 自动同步 `web/packages/api/src/gen/index.ts` 与 `docs/api-reference.md`。

3. **前端 `SquadCard.vue` 身份去重与三段式卡片视觉重构**：
   - 新增 `web/apps/site/src/squad-card.ts`（`isRedundantSquadRoleName`、`splitBattleTag`、`resolveSquadIdentity`、`resolveSquadDeclaration`）：
     - 当 `name` 为位置/副位置占位词（如 `副奶`、`主奶`、`主坦`、`副坦`、`第二输出`、`全能补位`、`青训支援`、`教练` 等）或与 `game_id` 战网前缀一致（如 `Zen` 与 `Zen#3333`）时自动去重，直接将战网主名作为粗体主标识、`#3333` 作为弱化等宽后缀同行展示（关联真实用户照常经 `.c-stretch` 链接至 `/members/<user_id>/`）；
     - 若选手既有独立真实昵称又有不同战网 ID（如 `星澜` + `Mercy#2222`），则主显昵称、次显弱化等宽战网 ID。
   - 重构 `SquadCard.vue` 与 `web/packages/styles/input.css` 中的 `.c-tm-card`：
     - **顶部**：切角位置色头像框 + 右上位置牌/左上队长牌 + 紧随头像下方的固定高度身份区（`min-height: 2.375rem`，确保单行与双行选手名在同一排卡片中水平对齐）；
     - **中部**：`flex: 1` 垂直居中的半透明深色战术宣言牌（`.c-tm-card__motto`），顶边带 `24px × 2px` 位置色居中高光刻度，展示选手本人宣言或公益一言短句；
     - **底部**：常用英雄徽章沉底对齐；移动端 `≤520px` 双列紧凑缩小角标并下移头像 `0.625rem`，消除窄屏角标压头像边角问题。
   - 同步升级本地 `:8080` 预览桩（去除「副奶/主奶」等假名字，接入真实 `v1.hitokoto.cn` `c=d&c=i&c=k` 名言池）并热重启 `:8080` 与 `:3000`。

## 验收输出

### 1. Go 整组检查与 `apigen`（`task-708`，退出码 0）

```text
$ cd server && test -z "$(gofmt -l .)" && go vet ./... && staticcheck ./... && govulncheck ./... && go test ./... && go run ./cmd/sjtuow apigen
No vulnerabilities found. Your code is affected by 0 vulnerabilities.
ok  github.com/Uniseem/sjtu-ow/server/cmd/sjtuow             0.727s
ok  github.com/Uniseem/sjtu-ow/server/internal/accounts      2.736s
ok  github.com/Uniseem/sjtu-ow/server/internal/apikeys       1.080s
ok  github.com/Uniseem/sjtu-ow/server/internal/backoffice    2.473s
ok  github.com/Uniseem/sjtu-ow/server/internal/content       2.154s
ok  github.com/Uniseem/sjtu-ow/server/internal/mcp           2.879s
ok  github.com/Uniseem/sjtu-ow/server/internal/tournaments   3.200s
（其余平台包全部 ok）
API 客户端代码与参考手册生成完成：docs/api-reference.md
Exit code: 0
```

### 2. Web 类型检查、单测与生产构建（`task-709`，退出码 0）

```text
$ cd web && pnpm test
$ vue-tsc --noEmit
$ tailwindcss -i ./input.css -o ./dist/site.css --minify (Done in 93ms)
site vitest: Test Files 17 passed (17), Tests 206 passed (206)
site client build: ✓ built in 1.07s
site ssr build: ✓ built in 1.31s
root vitest: Test Files 3 passed (3), Tests 13 passed (13)
admin vitest: Test Files 3 passed (3), Tests 5 passed (5)
admin build: ✓ built in 1.67s
Exit code: 0
```

### 3. 前后端双端变异必红验证

- **Go 变异**：人为去掉 `teams.go` 中 `m.UserActive && m.userMotto != ""` 的个人宣言继承，运行 `go test ./internal/accounts` 立即失败（`TestTeamsPublicAndAdminAPI: real user hydration mismatch: Motto: Quote:...`，退出码 1）；恢复后全绿。
- **Web 变异**：人为令 `squad-card.ts` 中 `isRedundantSquadRoleName` 恒返 `false` 并跳过 `motto` 优先级，运行 `pnpm vitest run src/squad-card.test.ts` 4 条断言全部红灯失败（含 SSR `expected ... not to contain '副奶'`，退出码 1）；恢复后全绿。

### 4. 无头 Chrome 1440 / 390 截图与一言接口实测（退出码 0）

```text
[TEAMS_1440] {"innerWidth":1440,"scrollWidth":1440,"cardCount":14,"hasFuNai":false,"items":[
  {"role":"坦克","name":"真实选手","subId":"RealTank#1234","motto":"主坦位，欢迎来切磋。","isQuote":false,"height":304},
  {"role":"输出","name":"GuestDPS#7777","subId":"","motto":"知不足而奋进，望远山而前行。","isQuote":true,"height":304},
  {"role":"输出","name":"凌霄","subId":"Widow#0001","motto":"心有猛虎，细嗅蔷薇。","isQuote":true,"height":304},
  {"role":"支援","name":"星澜","subId":"Mercy#2222","motto":"奶位，熬夜选手。","isQuote":false,"height":304},
  {"role":"支援","name":"Zen#3333","subId":"","motto":"行百里者半九十。","isQuote":true,"height":304},
  {"role":"全能","name":"千帆","subId":"Flex#4444","motto":"缺什么我打什么。","isQuote":false,"height":304},
  {"role":"坦克","name":"远山","subId":"AcadTank#1111","motto":"平生不会相思，才会相思，便害相思。","isQuote":true,"height":304},
  {"role":"输出","name":"AcadDPS#2222","motto":"身不得，男儿列，心却比，男儿烈。","isQuote":true,"height":304},
  ...
]}
[TEAMS_390] {"innerWidth":390,"scrollWidth":390}
ALL_ROUND_354_VERIFICATIONS_PASSED
```

### 5. 未跑项

- 远程编译机 `remote-check.sh`：未验证（已在本机跑通完整 Go + Web 整组，推送后核验 GitHub Actions CI）。
- 正式站部署：未执行（未经用户部署授权）。

## 设计偏差

无。

## 未完成 / 顺带发现 / 需要确认

- **自查截图顺带发现并已修正**：首轮接入 `v1.hitokoto.cn` 时包含了 `c=a`（动画）与 `c=c`（游戏）分类，实拍首页截图抓到一条轻小说搞笑台词（`男人变态有什么错！`），不适合高校战队公开页面；已当场将一言分类收紧为 `c=d&c=i&c=k`（文学、诗词、哲学），同时优化了单双行选手名的同行宣言框对齐与 `390px` 移动端角标间距，复拍四张截图确认得体端正。

## 改动文件

- `docs/design-next.md`
- `server/cmd/sjtuow/main.go`
- `server/internal/accounts/teams.go`
- `server/internal/accounts/teams_test.go`
- `server/internal/content/content.go`
- `web/packages/api/src/gen/index.ts`（`sjtuow apigen` 生成）
- `web/apps/site/src/squad-card.ts`（新增）
- `web/apps/site/src/squad-card.test.ts`（新增）
- `web/apps/site/src/components/SquadCard.vue`
- `web/packages/styles/input.css`
- `handoff/STATUS.md`
- `handoff/archive/status-recent-351.md`（归档超出 3 条上限的 351 轮摘要）
- `handoff/rounds/354-f-squad-card-motto-and-quotes/`（`request.md`、`report.md`、`review.md`）
