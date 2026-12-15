# 356 复核结果

## 结论

自查通过。

## 验证记录

1. **全站 `c-roleicon--open` 与「全能」调用点交叉排查**
   - 全局检索 `c-roleicon--open` 与 `is_flex`：
     - `MemberNameCard.vue` 已彻底移除前置 `c-roleicon--open`；
     - `ProfileFields.vue` 已同步移除勾选三位置时的「对外展示为『全能』」辅助文案；
     - `Teams.vue` 战队头部构成统计保留 `flex`（「全能」队员编制计数，右侧紧跟「全能」文字标签），符合战队独立角色模型；
     - `MemberDetail.vue` 生涯页头本来就是固定三位置（坦克／输出／支援）面板，无前置全能图标。
2. **变异测试（红→绿）**
   - 临时加回 `v-if="play.is_flex"` 的 `c-roleicon--open` 列表项，`vitest run src/member-showcase.test.ts` 立即以退出码 `1` 失败；还原后重新跑 `@sjtu-ow/site test` 全绿（208 passed）并重编 `dist/`。
3. **多宽度实机渲染几何与肉眼核验**
   - 在 `1440px`、`1120px`（三列最小卡宽 `336px = 21rem`）与 `390px` 移动端下用无头 Chrome 实测「千帆」名片：`openIcons === 0`，三位置 `roleTops` 完全一致（单行对齐，无折行），无横向滚动条、无控制台报错；人工目视核对了特写与整页截图。

## 发现的问题

- **自查中已一并解决**：仅删掉前置图标后，按原 `.c-namecard__roles` 的 `0.875rem` 间距与 `1.75rem` 段位徽章高度计算，三位置均带段位徽章总宽约 `238px`，在 `21rem`（`336px`，文字区可用宽 `208px`）窄三列卡片中仍会把第三个位置挤到第二行。已在列表态名片将横向间距与徽章高度微调至 `0.625rem` / `1.5rem`（管理组大卡维持原尺寸），实测 `336px` 卡宽下三位置稳居单行（`roleTops: [486, 486, 486]`）。

## 判断里最没把握的

无。用户诉求非常明确，截图与前后对比完全吻合。

## 文档更新

- 已更新 `docs/design-next.md`（第 9 节变更记录 + 311 轮常用位置条款 356 修订）。
- 已更新 `handoff/STATUS.md`，并将第 353 轮最近摘要归档至 `handoff/archive/status-recent-353.md`。
