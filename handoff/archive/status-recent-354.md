# 354 近期状态归档

**354（2026-12-16，已完成未部署）**：按用户截图与反馈重排战队选手卡：剔除与右上角位置标签重复的「副奶／主奶／第二输出」等位置称呼及战网前缀重复名；改为「顶部头像与选手 ID → 中部选手宣言 → 底部常用英雄」三段均衡布局；Go 后端 `PublicSquadMember` 兼容新增 `motto`（继承真实用户 `users.motto` 或条目 `note`）与 `quote`（未填宣言时由服务端经公益一言 API `v1.hitokoto.cn` 文学/诗词/哲学异步温热池随机分配互异短句，保持 `connect-src 'self'` CSP 与单接口 SSR）。Go 整组、`apigen`、Web 整组、双端变异测试与无头 Chrome 1440/390 截图通过，本地 `:8080` 与 `:3000` 已热重启。见 [354 报告](../rounds/354-f-squad-card-motto-and-quotes/report.md)。
