# 386 复核结果

## 结论

**自查通过**（仅自查，不是独立复核）。本轮只改文档，不改可执行代码。

## 验证记录

- 换角度重查：对 5.3/5.17 的每个数字重新跑了一遍独立计数，发现初稿两处错误并已在提交前改正：
  1. 初稿把 `platform/media/media.go` 的 7 条注册路由漏在「6 个文件」清单外，导致各文件数相加与总数 129 不符；已改为 7 个文件并补齐。
  2. 初稿写「`api.Feature` 0 条路由使用」，实际 `tournaments/tournaments.go:351` 用变量 `reg := api.Feature(...)` 挂在 1 条报名路由上；已改为 Feature 1、Verified 0，并修正能力门小计。
- 逐条核对 12 号文档新增段落中的路径/符号是否存在：
  - `server/internal/platform/{api,auth,clock,crypto,db,jobs,mail,markdown,media}` 均由 `ls` 确认；
  - `server/internal/{accounts,apikeys,app,backoffice,content,mcp,platform,tournaments}` 均由 `ls` 确认；
  - `server/internal/platform/crypto/testdata/djsign_golden.json` 存在；
  - `server/db/migrations` 共 45 个文件，末尾 00040–00045 名称与 5.17 表一致；
  - `deploy/rehearse.sh:55`、`cmd/sjtuow/main.go:886`、`server.ts:243`、`docker-compose.new.yml:77` 行号由 grep 确认。
- 核验「未改代码/生成物」：`git status --short` 只有 `docs/`、`handoff/STATUS.md`、`handoff/archive/status-recent-382-to-379.md`、`handoff/rounds/386-architecture-doc-sync/`；`web/packages/api/src/gen/` 与 `docs/api-reference.md` 不在变更列表。
- 核验 STATUS 最近轮次数量：386、385/384、383 三条，382–379 原文完整保留在归档文件中（逐段对照原 STATUS 文本，链接前缀改为 `../rounds/`）。

## 发现的问题

- 必须修：无（初稿两处计数错误已在提交前修正）。
- 建议修（留待后续，非本轮范围）：
  - `apigen` 生成文案与 `docs/api-reference.md` 的查询预算声明与现状不符；
  - `deploy/rehearse.sh:55` 调用不存在的 `rulecheck` 子命令；
  - `API_INTERNAL_URL` 读而未用。

## 判断里最没把握的

- 状态里的「34 种信」未逐一清点，在 5.11 已明确写「是否恰为 34 种本轮未逐一清点」。
- `sjtuow import` 在 15 节历史记录里出现过而当前子命令表没有，未追查历史移除经过，只按当前代码记录，已在 5.1/5.17 标注。
- 本机无 Go 工具链，未实跑 `go test` 与 CI；本轮为纯文档变更，但推送后仍以 GitHub Actions 结果为准。
- 5.17 各领域包的文件组成来自逐文件阅读与目录列表，不保证把每个业务规则都复述到；文档中已声明核对范围限于结构/选型/注册表/数据库/测试入口/部署命名。

## 文档更新

- `docs/rewrite-research/12-architecture.md`：4 节选型表更正；5.1/5.2/5.3/5.6/5.8/5.9/5.11/5.13/5.16/9 节追加「386 实现核对」；新增 5.17；15 节补 2026-12-17（386）一行。
- `docs/README.md`：新栈实现导航与代码地图指向 5.17。
- `docs/development.md`：Go 最低版本改为 1.26.12。
- `handoff/STATUS.md`：新增 386 摘要，归档 382–379；`round`、`updated` 更新。
- `handoff/archive/status-recent-382-to-379.md`：新增归档（原文保留）。
