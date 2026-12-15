# 361 独立复核记录

## 复核结论

通过（`PASS`）。

## 核对清单

1. **契约兼容与迁移安全**：`00044_squad_kind.sql` 使用带默认值 `'team'` 的 `ADD COLUMN`，兼容线上既有表结构并附完整 `Down` 回退；`PublicSquad` / `AdminSquad` 的 `kind` 字段经 `sjtuow apigen` 自动生成客户端与 API 手册，无手改生成文件。
2. **第三方依赖与安全策略（CSP）**：零新增 npm / Go 依赖；全站 `Content-Security-Policy` 保持严格同源（`default-src 'self'`，无 `unsafe-inline`），新增视频与轮播组件零内联 `style` 属性；`/members/<id>/` 保持 `noindex` 成员隐私边界且未进入 `sitemap.xml`。
3. **性能根因消除核验**：无头 Chrome `document.getAnimations()` 实测确认全站 `backgroundPosition` 与 `filter` 动画数为 `0`；页头轮播 DOM `<img>` 节点数收敛至 `<= 2`，首页视频仅单轨激活并在离屏/后台自动暂停。
4. **测试与变异覆盖**：Go 17 包、Web 214 单测、前后端双向变异（`1 -> 0`）与 `1440×900` / `390×844` E2E 截图全部核验通过。
