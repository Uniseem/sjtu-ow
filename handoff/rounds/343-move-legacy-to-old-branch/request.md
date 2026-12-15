# 343 把旧站（Django）代码移到 `old` 分支

## 背景

用户 2026-12-16 问「旧站的代码还在 main 分支吗」，确认仍在后指示：「那就改，移到 old 分支去」。旧站自 301 割接起已不是生产代码，AGENTS 一直把它标为冻结只读；本轮按用户授权把它从 `main` 移出，完整保留在 `old` 分支。

## 本轮范围

**做什么**：

1. 从当前 `main`（`5c255df`）建 `old` 分支并双推 GitHub + GitLab，完整保留旧站代码与全部历史。
2. 在 `main` 删除旧站代码与只属于旧站的配置/脚本：
   - Django 应用：`accounts`、`content`、`core`、`members`、`teams`、`moderation`、`scrims`、`comments`、`search`、`backoffice`、`tournaments`、`integrations`
   - 旧站资源与配置：`templates/`、`assets/`、`locale/`、`sjtu_ow/`、`static/js`、`static/css`、`static/vendor`、`static/manifest.webmanifest`、`data/`
   - 根目录旧站工具链：`manage.py`、`conftest.py`、`Dockerfile`、`pyproject.toml`、`uv.lock`、`.python-version`、`.pre-commit-config.yaml`、`.env.example`
   - 旧站脚本：`scripts/journey.py`、`scripts/screens.py`、`scripts/pytest-shards.sh`
   - `deploy/` 里旧站的文件：`Caddyfile`、`docker-compose.yml`、`error_pages/`、`crontab.example`、`at-shanghai.sh`、`entrypoint-web.sh`、`entrypoint-worker.sh`、`fetch_tailwind_cli.py`、`healthcheck.py`
3. 修掉因此失效的接线：`e2e/caddy/smoke.sh` 改用新栈的 `web/packages/styles/error.css`；`scripts/remote-check.sh` 的 `uv sync` 改为有 `pyproject.toml` 才执行；`deploy/cutover.sh` 的旧站 Compose 改为可覆盖路径并在缺失时提示从 `old` 取回。
4. 更新保留在 `main` 的文档：AGENTS、README、docs/README、OWNERSHIP 加「旧站在 `old` 分支」；legacy-guide、design、admin、admin-inventory、operations、cutover、pitfalls、development 加对应说明；`THIRD_PARTY_NOTICES.md` 删除只属于旧站的声明（Alpine.js、htmx、EasyMDE 及其打包的 CodeMirror 5 / marked / codemirror-spell-checker、Typo.js、Markdown/Marked 许可文本、`uv` 依赖说明）。
5. 按仓库规则写 request / report / review、更新 STATUS，一轮一个中文提交并双推，推后查 CI。

**明确不做什么**：

- 不删新栈仍在用的东西：`static/img/`（`deploy/Dockerfile.web` 拷贝、样式与错误页引用）、`deploy/` 的新栈文件（含 `rehearsal_input.py`、`test_rehearsal_input.py`，割接演练要用）、`scripts/check.sh`、`scripts/remote-check.sh`、`.dockerignore`、`.gitignore`。
- 不动历史轮次记录 `handoff/rounds/`、`handoff/archive/`。
- 不改 `old` 分支内容，不删远端分支，不部署、不访问服务器。

## 授权边界

用户本轮明确授权把旧站代码移到 `old` 分支。删除旧站代码、改动旧站冻结范围是本轮授权例外，记在本 request 与 STATUS；长期规则改为「旧站只在 `old` 分支、只读」。
