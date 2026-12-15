# 355 近期状态归档

**355（2026-12-16，已随 358 部署）**：按用户反馈为战队选手卡新增三位置（坦克／输出／支援）段位栏与长宣言自动换行：已填段位展示位置图标与官方段位徽章，未填（或关闭公开段位）位置展示虚线描边的六角盾形 `?` 徽标；解除中部宣言行数裁切并补齐 `min-width: 0` 与 `overflow-wrap: anywhere` 支持超长中英文完整自动折行；后端新增 `00043_squad_member_ranks.sql` 迁移并在 `PublicSquadMember` 透传 `ranks`（真实用户按 `show_rank` 继承公开段位，支持条目覆盖与虚构队员填写）。Go 整组、`apigen`、Web 整组、双端变异验证与无头 Chrome 1440/390 截图通过，本地 `:8080` 与 `:3000` 已热重启。见 [355 报告](../rounds/355-f-squad-card-ranks-and-wrap/report.md)。
