# 308 实现报告

## 实现

- 撤下正式站的自动内容送审、worker 巡查排程、上线清单检查和 AI 设置。内容审核记录及人工处理、要求作者修改入口继续可用。
- 正式站沿用德国 Zgo 到 Bero 的 Mesh 回源。公开 DNS 将 `sjtu.ow-shanghaiuniversity.com` CNAME 到 `sjtu-ow-wesite-china-mainland-full-optimized.anylocate.cc`，接入名的灰云 A 记录指向 Zgo。

## 发布前验收

- 原编译机已移交。使用 GitHub 托管的 Linux runner。首次扫描发现 Go 1.26.10 的 GO-2026-6859，更新 CI 最低版本和服务器镜像编译阶段至 Go 1.26.11。
- [镜像构建与非 root 烟测](https://github.com/Uniseem/sjtu-ow/actions/runs/48061017019)通过。该临时构建工作流最初误把 Docker 构建接进了受源码测试约束的常规 CI 文件，触发 CI 布局断言。保留原 CI 文件后，对相同应用、构建文件和静态资源的[独立整组检查](https://github.com/Uniseem/sjtu-ow/actions/runs/48061477226)通过，包括格式、vet、staticcheck、govulncheck、Go 测试、API 生成物和 Web 检查。
- 在 Bero 核对制品和内部镜像包 SHA256、两张 amd64 镜像 ID 及源码树。备份数据库、业务数据、媒体和回退配置，SQLite 快照完整性与外键检查通过。

## 正式发布

- 2026-12-08 北京时间 20:41，新 worker 在旧租约过期后接管，镜像为 `308-1118d40`。数据库、磁盘、任务积压和 worker 心跳均通过，SQLite schema 36、数据库 inode 及原 Caddy 容器保持。定时发布任务已推进，原巡查时间停留在旧实例。
- 正式域名首页、后台入口及新设置资源返回 HTTP 200，设置资源与所部署镜像一致。在线资源显示 SMTP 字段，AI 巡查配置已移除。Zgo Caddy 在线并经 Mesh 回源。
- 验收采用应用测试、生产健康和公开资源检查。未使用生产账号执行后台写入操作。
