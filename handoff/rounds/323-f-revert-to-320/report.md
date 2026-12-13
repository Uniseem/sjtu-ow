# 323-f-revert-to-320 · Report

## 概述

按用户「先 commit，然后回退两版」指令，在确认第 322 轮（`f69ad2c`）与第 321 轮（`4908ac1`）提交均完整保存在 Git 历史且不重写历史记录的前提下，将 `web/` 全量源码与 `docs/design-next.md` 有效设计基线精确回退两版至第 320 轮提交 `3ed5380`（Demo v2 全站统一视觉 + 首页首屏精确占满一屏 `100svh` 版本），重新构建生产包并热重启 `http://127.0.0.1:3000/` 本地预览。

## 具体变更

- `web/`：完整恢复至 `3ed5380`（`git diff 3ed5380 -- web/` 输出 `0` 字节）。
- `docs/design-next.md`：恢复至 `3ed5380` 基线并追加一行 321–322 历史留存与 323 回退说明。
- `handoff/`：保留 `321-f-ow-official-tactical-ui` 与 `322-f-de-ai-quieter-distill` 历史轮次目录不删改，新增本轮 `323-f-revert-to-320` 记录并更新 `handoff/STATUS.md`。

## 验收结果

- `git diff 3ed5380 -- web/`：`0` 字节（100% 与第 320 轮一致）。
- `cd web && pnpm test` 与 `site/browser-check.mjs`：通过（`BROWSER-CHECK-OK`）。
- 本地预览服务 `http://127.0.0.1:3000/` 已重启至回退后的第 320 轮构建产物。
