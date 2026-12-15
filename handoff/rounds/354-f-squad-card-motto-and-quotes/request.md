# 354 战队选手卡去除冗余位置称呼、中部展示选手宣言并接入公益一言随机名言池

## 背景

用户查看战队页选手卡（如 `Zen#3333`）后给出截图与四点明确要求：

1. **去掉「副奶」等冗余位置说法**：「为什么还会有什么副奶的说法呢，右上角不是已经打标签了吗，这个副奶的东西就不要了」——右上角已有位置色角标（`支援`/`坦克`/`输出`/`全能`/`教练`），预览桩及历史录入中将 `name` 填成「副奶／主奶／第二输出／全能补位」或与战网 ID 前缀同名时，在战网 ID 上方重复渲染一行既冗余又破坏游戏名片感。
2. **卡片中部展示选手宣言**：原卡片头像偏上、姓名与英雄挤在底部，中间留出大片空洞；用户明确指示「中间放选手的宣言」。站内真实用户在个人中心填写了 `users.motto`（「个人宣言」），虚构队员也可在队员条目 `note` 填写宣言，此前 `GET /api/teams` 未把 `users.motto` 透传到公开选手对象。
3. **未填宣言时用公益随机名言 API 库兜底**：「如果宣言选手没填，就用随机的名言 api 库，这个库用公益的就行，自己去找」——选用国内长期稳定运营的公益开放项目 **一言（Hitokoto，`https://v1.hitokoto.cn/`）**。同时必须兼顾全站 `Content-Security-Policy` 的 `connect-src 'self'` 强安全约束、SSR 单接口预算（`/teams/` 只请求 `/api/session` + `/api/teams`）以及公益接口防刷限流保护。
4. **重新调整选手卡片视觉与版式**：「然后这个卡片你调整一下吧」——重排为「顶部头像 + 选手 ID → 中部战术引言框宣言 → 底部常用英雄徽章」三段式均衡布局。

## 本轮范围

**做什么**：

1. **设计文档先行**：在 `docs/design-next.md` 变更记录与「战队数据化与管理密钥维护」章节登记 354 轮用户拍板规则。
2. **后端透传真实选手宣言 + 服务端公益一言（Hitokoto）非阻塞名言池**：
   - 在 `server/internal/accounts/teams.go` 的 `squadMemberRows` 关联查询 `COALESCE(u.motto, '')`；`PublicSquadMember` 兼容新增 `motto`（真实有效用户优先取 `u.motto`，为空再取条目 `note`；虚构队员取 `note`）与 `quote`（仅当 `motto` 为空时填充随机名言）。保留原有 `note` 字段不变。
   - 在 `teams.go` 内置线程安全的公益一言（`https://v1.hitokoto.cn/?c=a&c=c&c=d&c=i&c=k&min_length=6&max_length=28`）异步温热环形池（带节流、2.5s 超时与精选短句冷启动/离线兜底，绝不阻塞页面请求，也不在 `go test` 中发起外网请求；通过 `httptest.NewServer` 专项验证接口解析与去重抽样）。
   - 在 `PublicTeams` 与 `content.go` 首页 `HomePage` 返回前调用无共享切片改写的 `FillEmptySquadQuotes`，保证首页缓存并发安全且同页多位未填宣言选手分到互不重复的随机短句。
   - 运行 `go run ./cmd/sjtuow apigen` 更新 `web/packages/api/src/gen/index.ts` 与 `docs/api-reference.md`。
3. **前端 `SquadCard.vue` 与样式重构**：
   - 实现并导出纯函数 `resolveSquadIdentity` 与 `resolveSquadDeclaration`：当 `name` 为位置/副位置占位词（如 `主奶`/`副奶`/`主坦`/`副坦`/`第二输出`/`全能补位`/`教练` 等）或与 `game_id` 战网前缀一致时自动去重，直接以战网名 + 弱化 `#编号` 作为唯一主身份标识（关联真实用户照常可点进 `/members/<user_id>/`）；若有独立真实昵称则主显昵称、次显紧凑战网 ID。
   - 重构 `.c-tm-card` 为「顶部头像+选手名 → 中部垂直居中战术玻璃宣言牌 → 底部常用英雄」三段式排版，加强底图暗角渐变以保证宣言可读对比度。
   - 同步更新本地 `:8080` 预览桩数据（去除「副奶/主奶」假名并接入真实 `v1.hitokoto.cn` 公益随机名言池），热重启预览服务。
4. **整组检查、变异验证与截图实测**：
   - 跑通 Go 整组（`gofmt`、`go vet`、`staticcheck`、`govulncheck`、`go test ./...`、`apigen` diff）与 Web 整组（`cd web && pnpm test`），对新增的后端宣言/名言逻辑与前端身份去重/宣言回退逻辑分别执行变异必红验证，并在无头 Chrome 截取 `/teams/` 与 `/` 的桌面/移动实机卡片核验。

**明确不做什么**：

- 不新增第三方 npm 或 Go 依赖；不放宽 `Content-Security-Policy`（保持 `connect-src 'self'`）；不改数据库表结构（维持 schema 42）；不部署正式站。

## 验收标准

- Go 整组与 `cd web && pnpm test` 全部退出 0，`apigen` 生成物无未提交差异，GitHub Actions CI（`go` + `web`）全绿。
- 战队卡不再出现「副奶／主奶／第二输出」等冗余称呼；已填宣言选手展示本人宣言，未填宣言选手在卡片中部展示来自一言公益 API 池的互异随机短句，卡片三段比例均衡饱满。
