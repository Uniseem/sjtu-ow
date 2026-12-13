# 323-f-revert-to-320 · Review

## 自查清单

- [x] 321（`4908ac1`）与 322（`f69ad2c`）提交与轮次文档均完整保留在 Git 历史中，未做任何 `reset --hard` 或强制推送（遵守 `AGENTS.md`「历史轮次不重写，错处追加更正」）。
- [x] `git diff 3ed5380 -- web/` 为 `0` 字节，前端源码与第 320 轮（`3ed5380`）逐字节一致。
- [x] 重新执行 `pnpm test`、`browser-check.mjs` 并重启 `http://127.0.0.1:3000/` 实时预览；未触碰正式服 `BeroHost-DE`。

结论：自查通过，可提交并双端推送检查自动 CI。
