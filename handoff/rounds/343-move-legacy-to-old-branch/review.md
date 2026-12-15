# 343 复核结果

## 结论

自查通过；未做独立复核（用户未要求，本轮为仓库结构调整）。

## 验证记录

1. `old` 分支建在 `5c255df` 并双推成功；`git ls-tree -r old` 确认旧站应用、模板、`manage.py`、`pyproject.toml` 完整，`old` 上无本轮改动。
2. `main` 删除 784 个文件、-99,094 行，修改 21 个文件；`cd web && pnpm test` 退出 0（`vue-tsc`、site 194、根 13、admin 5，三处构建成功）。
3. 删除后对 `server/`、`web/`、`e2e/`、`deploy/`、`scripts/`、`.github/` 检索已删旧站路径：无运行期依赖；`e2e/caddy/smoke.sh`、`scripts/remote-check.sh`、`deploy/cutover.sh` 三处接线已改，`bash -n` 通过。
4. 保留清单逐项核对：`static/img/`（`Dockerfile.web` 与 `docker-compose.new.yml` 拷贝、样式引用）、`deploy/rehearsal_input.py` 与 `test_rehearsal_input.py`（`rehearse.sh`、`cutover.sh` 调用）、`scripts/check.sh`、`scripts/remote-check.sh`、`.dockerignore` 均未删。

## 发现的问题

- **必须修**：无。
- **建议修**：无。

## 判断里最没把握的

- `deploy/cutover.sh` 现在在缺少旧站 Compose 时直接退出并提示从 `old` 取回；正式站回退要靠这条路径，取回步骤写在脚本注释里，但没有实际演练过。
- `static/img/` 整目录保留在 `main`，其中 `placeholders/`、`email/` 里有新栈未必再用到的图（只确认了样式引用的 `peaks.svg`、`hue-1..5.svg` 与 `Dockerfile.web` 的整目录拷贝）；没有做逐文件裁剪，避免误删。
- 旧站文档（operations、cutover、development 的旧站小节）只加了「对应 `old` 分支」的说明，没有逐句改写；读的人仍可能照着旧命令操作，需要靠开头的提示。
