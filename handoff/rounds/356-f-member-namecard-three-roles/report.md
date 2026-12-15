# 356 实现报告

## 结论

完成。按用户截图反馈移除了成员名片（`MemberNameCard.vue`）在三位置全选时前置的自由职责／全能图标（`c-roleicon--open`），仅保留正常的坦克、输出、支援三位置图标与段位徽章；同步移除个人资料编辑页（`ProfileFields.vue`）过时的「对外展示为『全能』」辅助提示，并微调列表名片 `.c-namecard__roles` 间距与段位标高度，使三位置全选且均带段位徽章时在常规三列桌面卡（`21rem` 起）与移动端均单行整齐排布。

## 逐条结果

1. **设计文档修订（`docs/design-next.md`）**
   - 在第 9 节变更记录顶部新增 `2026-12-16（356）` 条目，并在 311 轮「常用位置」条款补充 356 修订说明。
2. **移除成员名片前置全能图标与个人资料过时提示，优化三位置单行排版**
   - `web/apps/site/src/components/MemberNameCard.vue`：删除 `<li v-if="play.is_flex" class="c-namecard__role" title="全能"><span class="c-roleicon c-roleicon--open" ...>`，名片统一按序渲染成员所选／已定级的正常三位置（`tank` / `damage` / `support`）图标与 `CRankEmblem`。
   - `web/apps/site/src/components/ProfileFields.vue`：删除 `isAllRoles` 及 `<template v-if="isAllRoles" #help>对外展示为「全能」。</template>`，避免后台编辑提示与前台名片实际展示相悖。
   - `web/packages/styles/input.css`：将列表态 `.c-namecard` 的 `.c-namecard__roles` 横向间距收敛为 `0.625rem`、`.c-namecard__role` 内部间距 `0.25rem`、位置图标 `1rem`、段位标 `.c-emblem__tier` 高度 `1.5rem`（管理组大名片 `.c-namecard--group` 保持原有的 `1.125rem` 图标与 `2rem` 段位标），消除三位置带段位时在 `336px–357px` 三列卡片中被挤到第二行的问题。
3. **补充 SSR 单测与变异验证（`web/apps/site/src/member-showcase.test.ts`）**
   - 新增三位置全选（`main_role: "flex"`, `roles: ["tank", "damage", "support"]`，三位置均有段位）成员在管理组名片与全体成员名片下的 SSR 渲染测试，断言不输出 `c-roleicon--open` 与 `title="全能"`，且按 `tank -> damage -> support` 顺序输出三枚位置图标与段位徽章。

## 验收输出

1. **Web 整组类型检查、单测与生产构建（`task-1023`）**
   - 命令：`cd web && pnpm test`
   - 结果：退出码 `0`（`vue-tsc --noEmit` 通过；`@sjtu-ow/site` 17 文件 / 208 用例全绿 + 客户端与 SSR 生产构建成功；根包 1 文件 / 13 用例全绿；`@sjtu-ow/admin` 3 文件 / 5 用例全绿 + 生产构建成功）。
2. **变异测试与还原构建**
   - 临时恢复 `MemberNameCard.vue` 的 `v-if="play.is_flex"` 前置 `c-roleicon--open` 节点，运行 `pnpm exec vitest run src/member-showcase.test.ts`：退出码 `1`，`three-role (flex) member card shows only the normal three positions without a leading open-queue icon (356)` 准确报 `AssertionError: expected ... not to contain 'c-roleicon--open'`。
   - 还原后执行 `cd web && pnpm --filter @sjtu-ow/site test`：退出码 `0`（17 文件 / 208 用例全绿，重新产出干净 `dist/`）。
3. **无头 Chrome 多视口实测与截图**
   - 命令：`node .../scratch/verify-356.mjs`（退出码 `0`）：
     - `[MEMBERS_1440]`：`{"found":true,"openIcons":0,"cardWidth":357,"roleTitles":["坦克","输出","支援"],"roleTops":[486,486,486],"uniqueRows":1,"innerWidth":1440,"scrollWidth":1440}`
     - `[MEMBERS_1120-narrow-3col]`：`{"found":true,"openIcons":0,"cardWidth":336,"roleTitles":["坦克","输出","支援"],"roleTops":[486,486,486],"uniqueRows":1,"innerWidth":1120,"scrollWidth":1120}`
     - `[MEMBERS_390-mobile]`：`{"found":true,"openIcons":0,"cardWidth":358,"roleTitles":["坦克","输出","支援"],"roleTops":[436,436,436],"uniqueRows":1,"innerWidth":390,"scrollWidth":390}`
   - 本地 `:3000` SSR 预览服务已热重启（`task-1040`）。
4. **Go 后端检查**
   - 未改动 Go 代码、迁移或接口契约，未重复跑 Go 整组（记「未验证」）。

## 设计偏差

无。已先将用户拍板写入 `docs/design-next.md` 再更新实现。

## 未完成 / 顺带发现 / 需要确认

- 本轮及 342–355 轮改动均未部署正式站（遵循 AGENTS 约束，部署需用户另行授权）。

## 改动文件

- `docs/design-next.md`
- `web/apps/site/src/components/MemberNameCard.vue`
- `web/apps/site/src/components/ProfileFields.vue`
- `web/packages/styles/input.css`
- `web/apps/site/src/member-showcase.test.ts`
- `handoff/rounds/356-f-member-namecard-three-roles/request.md`
- `handoff/rounds/356-f-member-namecard-three-roles/report.md`
- `handoff/rounds/356-f-member-namecard-three-roles/review.md`
- `handoff/archive/status-recent-353.md`
- `handoff/STATUS.md`
