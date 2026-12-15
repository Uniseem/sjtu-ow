# 343 把旧站代码移到 `old` 分支报告

## 结论

完成，自查通过，未部署。`old` 分支已在 `5c255df` 建好并双推 GitHub + GitLab，完整保留旧站代码；`main` 已移除旧站代码，只保留新栈与文档，`cd web && pnpm test` 退出 0。

## `old` 分支

- 从 `main` 的 `5c255df`（342）建 `old`，已推 `origin` 与 `gitlab`（`* [new branch] old -> old`）。
- `git ls-tree -r old -- accounts core templates manage.py pyproject.toml` 为 361 个文件，旧站完整；`old` 的 HEAD 就是 `5c255df`，本轮没有在 `old` 上做任何改动。

## `main` 删除的内容（784 个文件，-99,094 行）

| 类别 | 路径 |
|---|---|
| Django 应用 | `core`(186)、`content`(65)、`backoffice`(65)、`tournaments`(64)、`accounts`(54)、`teams`(42)、`scrims`(42)、`moderation`(34)、`comments`(21)、`members`(20)、`search`(8)、`integrations`(7) |
| 资源与配置 | `templates/`(119)、`static/js` `static/css` `static/vendor` `static/manifest.webmanifest`(23)、`sjtu_ow/`(8)、`locale/`(4)、`assets/`(1)、`data/`(1) |
| 根目录工具链 | `manage.py`、`conftest.py`、`Dockerfile`、`pyproject.toml`、`uv.lock`、`.python-version`、`.pre-commit-config.yaml`、`.env.example` |
| 旧站脚本 | `scripts/journey.py`、`scripts/screens.py`、`scripts/pytest-shards.sh` |
| `deploy/` 旧站文件 | `Caddyfile`、`docker-compose.yml`、`error_pages/`、`crontab.example`、`at-shanghai.sh`、`entrypoint-web.sh`、`entrypoint-worker.sh`、`fetch_tailwind_cli.py`、`healthcheck.py` |

## `main` 保留的内容

- `static/img/`（61 个文件）：新栈仍在用——`deploy/Dockerfile.web` 拷贝它，`web/packages/styles/input.css` 引用 `/static/img/placeholders/*.svg`、`hue-N.svg`，`deploy/docker-compose.new.yml` 拷进 assets 卷。
- `deploy/` 新栈文件：`Caddyfile.new`、`docker-compose.new.yml`、`Dockerfile.server`、`Dockerfile.web`、`cutover.sh`、`rehearse.sh`、`restore.sh`、`upgrade.sh`、`rehearsal_input.py`、`test_rehearsal_input.py`（割接演练与 `cutover.sh` 都要用）、`error_pages_new/`。
- `scripts/check.sh`、`scripts/remote-check.sh`、`.dockerignore`（新栈镜像仍以仓库根为构建上下文）、`.gitignore`。

## 修掉的接线

- `e2e/caddy/smoke.sh`：`cp "$ROOT/static/css/error.css"` 改为 `cp "$ROOT/web/packages/styles/error.css"`（旧站那份已不在 `main`）。
- `scripts/remote-check.sh`：`uv sync --frozen --quiet` 改为 `if [ -f pyproject.toml ]; then … fi`；用法注释里的 `uv run python …mutate.py` 换成 `bash e2e/caddy/smoke.sh`。三个 shell 脚本 `bash -n` 通过。
- `deploy/cutover.sh`：旧站 Compose 改为 `OLD_COMPOSE` 可覆盖，缺失时退出 66 并提示 `git show old:deploy/docker-compose.yml` 取回。
- 注释里指向旧站路径的说明（`input.css`、`error-page.ts`、`Dockerfile.web`、`error_pages_new/maintenance.html`、`handle.test.ts`）改为注明在 `old` 分支。

## 文档

- `AGENTS.md`：旧站约束改为「自 343 起只在 `old` 分支，只读」；不提交清单去掉 `data/` 与 `static/css/app.css`。
- `README.md`、`docs/README.md`、`handoff/OWNERSHIP.md`：代码地图与归属表标注旧站在 `old` 分支、`static/img/` 留在 `main`；OWNERSHIP 去掉 `.env.example`。
- `docs/legacy-guide.md`、`docs/design.md`、`docs/admin.md`、`docs/admin-inventory.md`、`docs/operations.md`、`docs/cutover.md`、`docs/pitfalls.md`、`docs/development.md`：开头或小节加「对应代码在 `old` 分支」说明；`development.md` 的整组入口与旧站小节同步标注。
- `THIRD_PARTY_NOTICES.md`：删掉只属于旧站的表格行（`static/vendor/*`）与 Alpine.js、htmx、EasyMDE、CodeMirror 5、marked、Marked、Markdown、codemirror-spell-checker 小节和 `uv` 依赖说明；保留 SortableJS、Django 常见密码表（新栈内嵌）、HarmonyOS Sans、校徽与暴雪素材声明、290 后台交互依赖，并加一句指向 `old` 分支的同名文件。

## 验证

- `cd web && pnpm test` 退出 0：`vue-tsc --noEmit` 通过，site 15 文件 / 194 测试、根 1 文件 / 13 测试、admin 3 文件 / 5 测试，三处构建成功（本机 Node v22.24.0、pnpm 11.20.0）。
- 删除后全仓检索（`server/`、`web/`、`e2e/`、`deploy/`、`scripts/`、`.github/`）：对已删旧站路径的引用只剩注释性说明与已标注 `old` 分支的文档段落，无运行期依赖。
- `bash -n` 通过：`scripts/remote-check.sh`、`deploy/cutover.sh`、`e2e/caddy/smoke.sh`。
- 未跑 Go 段（本轮无 `server/` 改动）、未跑测试机整组、未部署、未访问服务器。

## 残留与例外

- `docs/operations.md`、`docs/cutover.md`、`docs/development.md` 的旧站小节仍写旧站命令（Compose、`manage.py`、cron 模板等），已在开头或小节标题注明对应 `old` 分支；没有逐句改写历史运维记录。
- `handoff/rounds/`、`handoff/archive/` 作为历史保留，仍会提到旧站路径。
- `.gitignore` 里旧站条目（`data/*.sqlite3`、`/media/`、`static/css/app.css`）留着，不影响新栈。
- `deploy/cutover.sh` 现在需要先从 `old` 取回旧站 Compose 才能重跑割接或回退；正式站回退路径本身没变。

## 未验证

- 测试机整组（`scripts/remote-check.sh`）未跑；GitHub Actions CI 结果见推送后记录。
- `old` 分支上的旧站 pytest 未跑（本轮未改 `old`）。
