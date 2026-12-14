# 332 正式发版：328–331 部署到 BeroHost-DE

## 用户授权（2026-12-14，本聊天）

331 汇报列出待部署内容（名片背景含数据库变更、错误页、区块过渡、鸿蒙字体）后，用户：「那就部署」。

## 范围

把 `main` `f65a563`（含 325–331 全部未发布前台改动与 328 的迁移 `00039_namecard`）发布到正式站 BeroHost-DE 的 `sjtu-ow-next`，替换 312-e19ec16。

## 做法（照 docs/operations.md 与 307/312 的发版流程）

1. 镜像只在 GitHub Actions 的临时发布构建分支上构建（用 `main` 提交的原样源码树，`linux/amd64`），带 `sjtuow.source` 标签，探针检查非 root 资产复制、14 个字体文件哈希、迁移到 39、Go 版本；取回制品核对 SHA256 后删除临时分支。生产不编译。
2. 登录按机器管理仓库的 `bero-de` 入口，主机键与记录指纹核对后放在隔离 known_hosts 严格校验，不改全局 known_hosts。
3. 升级前：核对实际 Compose 与机器管理仓库一致、容器/镜像 ID、schema、库 inode、业务计数；用正在运行的旧镜像 `backup --no-upload --out -` 备份真实库与媒体，保存 `rollback.compose.json`，旧镜像补打 `pre-332-*` 标签。
4. 只替换 `web`、`server`、`worker` 三处镜像引用；旧 worker 先 TERM，等 120 秒租约自然过期后新 worker 接管，读到新 `started_at`/心跳再更新 server、web；proxy、端口、网络、私有环境、真实卷不动。
5. 验收：健康四项、`reconcile`、schema 39、业务计数与库 inode 不变、资产卷内容、公网页面与无头浏览器桌面/手机检查（含字体加载、CSP、内联样式）。
6. 同步机器管理仓库的 Compose 副本、服务文档与变更记录。

## 已知限制

- 维护页：生产 proxy 挂载的是代码目录里旧站共用的 `deploy/error_pages`，换成 `error_pages_new` 需要重建 proxy 容器；本轮不动 proxy，维护页仍为旧样式（403/404/429/500 等错误页随 web 镜像更新）。
