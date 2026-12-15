# 348 成员页改回带背景的横幅名片报告

## 结论

完成，自查通过，未部署。成员墙恢复成原来的英雄横幅名片（横条），`cd web && pnpm test` 退出 0。

## 改了什么

- `pages/Members.vue`：两块都用 `MemberNameCard`；管理组传 `size="group"` 和本人职务，全体成员传 `plain`（不显示身份牌）；页头标题改回「成员展示」。
- `components/MemberNameCard.vue`：新增 `plain` 属性——为真时不显示任何职务牌（原来没有职务时会退回显示分组名）。
- 删除 347 新增的 `MemberSimpleCard.vue`、`MemberOfficerCard.vue`，以及 `input.css` 里 `.c-wall` / `.c-member*` / `.c-officers` / `.c-officer*` 整段样式。
- `member-showcase.test.ts`：成员墙用例改回横幅名片的断言（`<ul class="c-namecards">`、`c-namecard--list`、横幅图、头像地址、位置图标与段位徽章），并加上「全体成员卡片不带身份牌」「管理组卡片带职务牌」「其他分组不成块」「没有筛选」四条。

## 验证

- `cd web && pnpm test` 退出 0：`vue-tsc --noEmit` 通过，site 15 文件 / 194 测试、根 1 文件 / 13 测试、admin 3 文件 / 5 测试，三处构建成功。
- 截图复核 1440 与 390：管理组两块横幅名片（带职务牌）、全体成员三列横幅名片（无身份牌），`scrollWidth === innerWidth`。
- 未跑 Go 段（本轮无 `server/` 改动）、未跑测试机整组、未部署。

## 残留

- 「管理组」仍靠分组名含「管理」判定（347 的做法）；线上分组名不同则不会出现这一块。
- 全体成员卡片不再显示任何职务；如果以后想在墙上显示职务，去掉 `plain` 即可。
