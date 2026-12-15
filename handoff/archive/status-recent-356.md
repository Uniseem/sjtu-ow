# 356 近期状态归档

**356（2026-12-16，已随 358 部署）**：按用户截图反馈移除成员名片（`MemberNameCard.vue`）在三位置全选时最前面的自由职责／全能图标（`c-roleicon--open`），仅保留正常的坦克、输出、支援三位置图标与官方段位徽章；同步移除个人资料页（`ProfileFields.vue`）「对外展示为『全能』」过时提示，并微调列表名片 `.c-namecard__roles` 间距与徽章高度使三位置带段位在 `21rem` 窄三列桌面卡及 `390px` 移动端均舒适单行排布。`cd web && pnpm test`、变异测试与无头 Chrome 多视口实测通过，本地 `:3000` 已热重启。见 [356 报告](../rounds/356-f-member-namecard-three-roles/report.md)。
