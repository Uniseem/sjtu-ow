# 363 成员详情游戏 ID 复制按钮与文章页下滑回到顶部按钮

## 背景

用户截图指出成员主页（`/members/<id>/`）游戏 ID 卡片（如 `星河#56731`）右侧缺少复制按钮，并同时提出：「以及这里右边放一个复制按钮。还有就是文章页往下滑一段距离后要加一个回到顶部的按钮」（延续此前「所有东西自己决策，搞好了就发版部署」授权）。

## 本轮范围

### 做什么

1. **成员详情页游戏 ID 与公开联系方式右侧一键复制**：
   - 抽取跨浏览器剪贴板写入工具 `web/apps/site/src/clipboard.ts`（优先 `navigator.clipboard.writeText`，回退隐藏只读 `textarea` + `document.execCommand("copy")`，适配 Chrome / Edge / Firefox / Safari 及本地非 HTTPS 预览）。
   - 在 `web/apps/site/src/pages/MemberDetail.vue` 的「游戏 ID」行（与段位徽章并排居右）及同页「联系方式」行最右侧放置一键复制按钮（`复制` → `已复制` 对勾图标态 + 全局吐司反馈）。
   - 修复 `.c-row:hover .c-row__title` 在无 `.c-stretch` 链接的纯展示行上误变红的样式细节，让纯文本保持沉稳色、右侧复制按钮承担明确交互引导。
2. **文章阅读页下滑浮现「回到顶部」悬浮按钮**：
   - 在 `@sjtu-ow/ui` 图标表新增 `arrow-up` 矢量图标。
   - 新增 `web/apps/site/src/components/BackToTop.vue` 并在 `ArticleDetail.vue`（新闻/战报/攻略/暴雪官方文章详情及后台文章预览）与 `StandardPage.vue`（关于我们/用户协议/隐私政策等长文页）接入。
   - 采用 `{ passive: true }` + `requestAnimationFrame` 节流监听滚动，仅当跨越 `scrollY > 360` 布尔边界时才翻转状态（滚动中零冗余响应式触发）；使用纯 GPU `opacity + translate3d` 显隐过渡，点击平滑滚回顶部（`prefers-reduced-motion: reduce` 下瞬时回顶），并通过纯 CSS `:has([data-cookie-banner])` 在底部 Cookie 偏好栏展开时自动上移避让。
3. **测试与验收**：
   - 新增 `MemberDetail` 复制按钮与 `BackToTop` 回到顶部交互单测，完成 Web 整组测试、构建、双向变异验证（`1 -> 0`）与无头 Chrome `1440×900` / `390×844` E2E 截图验收。
   - 紧接第 364 轮构建镜像并平滑部署至 RackNerd 正式站。

### 明确不做什么

- 不引入任何第三方 npm 或 Go 依赖，不破坏严格 CSP（零内联 `style` 属性）。
- 不改动数据库或后端 API 契约。
