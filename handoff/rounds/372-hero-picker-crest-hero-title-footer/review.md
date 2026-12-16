# 372 自查记录（review）

## 范围与不变量核查
- [x] **常用英雄可选（0–3 位）与游戏内界面**：`00045_user_heroes.sql` 默认 `'[]'` 零破坏迁移，前后端严格允许 `0–3` 位（非必填），全量 55 位本地英雄肖像按坦克 15 / 输出 25 / 支援 15 三栏战术舞台分区，接入 `0.7s` 自动保存，个人主页与关联战队卡片同步展示/继承。
- [x] **矢量图标还原度与全站覆盖**：基于真实交大篆书/英文/40 齿齿轮贝塞尔轮廓与精确几何计算的《守望先锋》橙金上弧 + 炭灰裂环双锋闭合路径重绘矢量 SVG，经侧向对比确认与参考图一致，已同步 `favicon.svg`、`favicon.ico`、`apple-touch-icon.png`、`icon-192.png`、`icon-512.png`、前后台顶栏/页脚及独立错误页/维护页。
- [x] **首页标题与页脚清理**：首页双行标题采用 `background-clip: text` 冰银 + 暖阳熔金双色金属渐变配后置 `filter: drop-shadow`（跨 Chrome / Edge / Firefox / Safari 无 `text-shadow` 遮挡透明字缺陷）；页脚与错误页底部非官方/暴雪版权小字全部移除，HarmonyOS Sans 说明已迁入 `/about/`（保留原版 7 字重 TTF 不子集化）。
- [x] **严格 CSP 与生成文件约束**：前台零内联 `style`，`STRICT_CSP=1` 实测零违规；`web/packages/api/src/gen/*` 与 `docs/api-reference.md` 均由 `sjtuow apigen` 生成。

## 结论
自查通过，提交双推并检验 CI 后，立即按第 373 轮构建生产镜像滚动升级至 Syntrofic RackNerd 正式站（含同步更新线上 `/about/` 正文与维护页）。
