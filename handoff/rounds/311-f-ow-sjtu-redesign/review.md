# 311 自查

- **设计语言与残余清理核查**：确认第三方 `hallmark` 技能已彻底移除，`packages/styles`、`packages/ui`、`apps/site` 与 `apps/admin` 严格遵循 `310` 设计体系，源码守卫测试（零原始 Tailwind 色板类、零内联 `style`/`:style`、零未定义 `c-*`/`l-*`/`b-*` 类、`server.ts` 269 ≤ 300 行）通过；前后台及两套 `browser-check.mjs` 中已退役的整队报名、自建战队、内战、分队与编排板残余均已清除，旧地址保留 301/重定向兼容。
- **架构边界与代码量核查**：`server/` 收敛为 18 个职责单一的单文件包（平台层 9 包不反向依赖领域层 6 包），非测试 Go 代码 `17,642` 行（`≤ 17,644`，基线 `52,934` 的 `33.33%`），总 Go 代码 `20,946` 行（`≤ 26,710`，基线 `80,131` 的 `26.14%`）。`apigen` 产物无手工修改、无 git diff。
- **缓存一致性与并发安全核查**：
  - Go `db.Cached` 绑定在每个 `*db.DB` 实例内部，避免并行测试跨库污染；`WriteTx` 提交与 `Migrate` 后同步递增代数并清空缓存（进程内写后读 0ms 失效，跨进程 worker 写入最长 2s TTL 过期），时间敏感列表按 2 秒时间桶编号，兼容假时钟测试推进；`go test -race` 覆盖并发查询无数据竞争。
  - SQLite 读池移除 `_txlock=immediate`，修复 `notify.PreviewNotice` 在只读连接上开启快照事务时的锁冲突。
  - 浏览器端 `entry-client.ts` GET 缓存仅运行于客户端（SSR 每次请求独立 `createClient`，绝不跨用户共享），命中返回 `structuredClone` 深拷贝防原地修改污染，且任意非 GET 写操作在请求前后均立即清空缓存；评论分页与后台预览绕过缓存保持实时。
- **流程记录**：按用户当轮明确指示采用里程碑分步提交以便回滚，已记入 [request.md](request.md) 与 `handoff/STATUS.md`；未触碰已有未暂存的 `AGENTS.md`，未执行任何服务器部署。
