# 356 成员名片移除前置全能图标，仅保留正常三位置展示

## 背景

用户在本地预览查看成员名片（如三位置全选成员「千帆」）时附截图指出：
1. 「这个，最前面那个图标是干嘛的，去掉，不需要」
2. 「只需要正常的三位置的就行」

当前 `MemberNameCard.vue` 在 `play.is_flex`（坦克、输出、支援三项全选）为真时，会在三位置列表最前面额外插入一枚三圆环自由职责／全能图标（`<span class="c-roleicon c-roleicon--open">`，`title="全能"`），后面又接着渲染坦克、输出、支援三个正常位置与段位徽章，既含义重复费解，又挤占横向空间导致第三个位置（支援 + 段位）在常规三列卡片宽度下折到第二行。同时个人资料表单 `ProfileFields.vue` 在勾选全部三位置时仍提示「对外展示为『全能』」，与前台实际展示不一致。

## 本轮范围

### 做什么
1. **更新设计文档**：在 `docs/design-next.md` 记录第 356 轮修订（成员名片去掉前置全能图标，只保留正常三位置展示，个人资料页同步移除过时提示）。
2. **移除成员名片前置全能图标并优化三位置单行排版**：
   - 修改 `web/apps/site/src/components/MemberNameCard.vue`，删除 `v-if="play.is_flex"` 的前置 `c-roleicon--open` 列表项，仅渲染成员所选／有段位的正常三位置（`tank` / `damage` / `support`）图标与 `CRankEmblem`。
   - 修改 `web/apps/site/src/components/ProfileFields.vue`，移除三位置全选时的过时辅助文案 `对外展示为「全能」。`。
   - 微调 `web/packages/styles/input.css` 中列表态 `.c-namecard` 的 `.c-namecard__roles` 间距与段位徽章尺寸，使三位置全选且均带段位徽章时在常规三列桌面卡（`21rem` 起）与移动端（`390px`）均能舒适单行排布（仍保留 `flex-wrap: wrap` 防止极端窄屏溢出）。
3. **补齐单测／SSR 断言**：在 `web/apps/site/src/member-showcase.test.ts` 新增三位置全选成员的 SSR 名片断言，验证只输出 `c-roleicon--tank`、`c-roleicon--damage`、`c-roleicon--support` 与对应段位徽章，绝不输出 `c-roleicon--open` 或 `title="全能"`。
4. **整组检查、变异验证与预览热更新**：运行 `cd web && pnpm test`，执行变异测试验证测试有效性，重启本地 `:3000` SSR 预览并用无头 Chrome 实测桌面与移动端成员名片截图。

### 明确不做什么
- 不改动战队页（`/teams/`）阵容构成统计中的「全能」队员角色计数（战队编制本身支持 `flex` 角色并带有明确「全能」文字标签）。
- 不改动 Go 后端接口或数据库结构，不引入任何新依赖，不部署服务器。

## 任务

1. **设计更新（`docs/design-next.md`）**
   - 验证方式：审阅变更记录与 311 常用位置修订说明。
   - 期望结果：准确反映 356 轮用户拍板。
2. **移除 `MemberNameCard.vue` 前置全能图标与 `ProfileFields.vue` 过时提示，并优化 `.c-namecard__roles` 排版**
   - 验证方式：`member-showcase.test.ts` SSR 断言 + 无头 Chrome 在 `1440px`、`1150px`（窄三列视口）与 `390px` 下检查「千帆」名片 DOM 与几何行高。
   - 期望结果：名片不再出现 `c-roleicon--open`，三位置图标及段位徽章清晰单行对齐、不挤占折行。
3. **Web 整组与变异验收**
   - 验证方式：执行 `cd web && pnpm test`；临时恢复 `c-roleicon--open` 观察 `member-showcase.test.ts` 失败后再还原。
   - 期望结果：变异时单测标红失败，还原后整组退出码 `0`。

## 验收标准

- `cd web && pnpm test` 全绿（退出码 `0`）。
- 本地预览 `http://127.0.0.1:3000/members/` 刷新生效，「千帆」等三位置成员名片最前面不再出现三圆环图标，仅展示坦克、输出、支援三位置与段位。
- 提交并双推 `origin` 与 `gitlab`，GitHub Actions CI 对应提交通过。
