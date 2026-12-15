# 360 部署 359 轮正式镜像至 RackNerd 并发布《用户协议》《隐私政策》及两条暴雪官方最新资讯报告

## 结论

完成，自查通过。2026-12-16 北京时间 03:44 起，Syntrofic **RackNerd** 正式站 `https://sjtu.ow-shanghaiuniversity.com`（回环 `127.0.0.1:22887`，国内外分流域名 `https://sjtu-ow.syntrofic.com`）已平滑滚动升级至 `360-966a68d`（构建自 `main` `966a68d0c28b6d519f495a2ef5af78ec579d8fc9`）；线上既有用户数据与自定义头像（`#2 星河`，`avatar_image_id=1`）完整保留，且其已填的三位置翡翠段位（`翡翠 3` / `翡翠 5` / `翡翠 1`）按 359 新规则立即对外公开点亮；正式站已通过管理密钥发布完整的《关于我们》《用户协议》《隐私政策》、新闻栏目导语以及两条暴雪官方最新《守望先锋》资讯。

## 构建（GitHub Actions）

- 临时发布分支 `release-build/360-966a68d`（构建自父提交 `966a68d0c28b6d519f495a2ef5af78ec579d8fc9` 的 `git archive` 干净源码树）Run [`49629383233`](https://github.com/Uniseem/sjtu-ow/actions/runs/49629383233) 一次全绿；制品校验通过后已立即删除远端与本地临时分支及 worktree。
- 制品 `images.tar.gz`（157 MiB，SHA256 `059ebcc938ec0a18c73154b5d3db1d2c8da805eb6242bf1a17af6d66e57d3621`）：
  - `sjtu-ow-next-server:360-966a68d` `sha256:b01251bcc8be1927d624a69e6aeef8f85abd2f7148cb7f57539a211e5af3c0c0`（`amd64`，`10001:10001`，Go `1.26.12`）
  - `sjtu-ow-next-web:360-966a68d` `sha256:f2cded8ef4a1a25c2337a50835a1e3f188d14f4d70dd0aa1dae150ce8caa6a3f`（`amd64`，`10001:10001`，Node `24`）
- 构建内探针：非 root 静态资产拷贝（含 `error.css`、`reader.css` 与后台 SPA）、全新库 `migrate` 至版本 `43`、`bootstrap`（含关于/协议/隐私默认完整正文）与 `reconcile` 全部通过。
- `main` `966a68d` CI Run [`49628893355`](https://github.com/Uniseem/sjtu-ow/actions/runs/49628893355) 成功。

## RackNerd 升级前备份与平滑滚动发版

- **升级前快照**：在 RackNerd 建立 `/root/sjtu-ow-backups/release-360-before-upgrade-20261215-193930Z/`（`0700`/`0600`）：
  - `current-data-media.tar.gz`（119 KiB，SHA256 `fa2eacb4e193bf27aff5be06e5afd5a8c5326e5eb5f5da4b55e8a97208f2888f`）
  - `rollback.compose.json`（SHA256 `eb9c5b2ef901789926c1a340882cb6850b748ec076d70c1a4c3c706ea5ab2414`）
  - `previous-images.txt`（保留上一版 `358-da3c2b7` 镜像供随时回滚）
- **平滑滚动升级**：校验并 `docker load` 新镜像后立即彻底删除 `/tmp/release-360`；按 SQLite 单写者规范逐个 `docker stop -t 30` 优雅停止 `sjtu-ow-next-worker-1` 与 `sjtu-ow-next-server-1`，原子更新 `/opt/syntrofic/sjtu-ow/docker-compose.json` 镜像标签至 `360-966a68d`，执行 `migrate`（确认版本 `43`）后 `up -d` 拉起 `web`、`server`、`worker`（`proxy` 保持在线不中断）。

## 正式站协议页面与暴雪最新资讯上线

通过容器内 `/srv/sjtuow/data/admin-api-key`（全程内存读取，零落盘、零日志回显）调用同源管理 API 发布：
1. **三份核心站点页面与新闻导语**：
   - `/about/`（`id=2, version=3`）：《关于我们》
   - `/terms/`（`id=3, version=3`）：《用户协议》（同步「完整游戏 ID 或联系方式二选一」报名守约条款、社区规范与权利声明）
   - `/privacy/`（`id=4, version=3`）：《隐私政策》（同步最小必要收集原则、联系方式绝不强制、段位/联系方式公开自主开关、Cookie 与本地存储三档说明及自助数据导出/注销权利）
   - 新闻栏目导语（`news-intro, version=2`）
2. **两条暴雪官方最新《守望先锋》资讯**（分类：`暴雪官方` / `blizzard`）：
   - `id=6` `/news/overwatch-season-6-chasing-shadows/`：《〈守望先锋〉第六赛季「逐影追踪」现已上线：新英雄哈德逊登场，6v6 竞技限时回归》
   - `id=5` `/news/overwatch-winter-wanderland-2026/`：《〈守望先锋〉2026 雪国仙境庆典开启：中城冬日集市与「魔法恶作剧」捉迷藏回归》

## 全链路公网验收输出

1. **双域名 × 三路径 HTTPS `/healthz` 与数据库一致性**
   - `sjtu.ow-shanghaiuniversity.com` 与 `sjtu-ow.syntrofic.com` 经 RackNerd 源站（`104.223.113.108`）、国内 NetLab（`38.58.57.247`）、境外 Cloudflare for SaaS（`portal-origin.chrono-well.top` / `198.18.8.60`）共 6 条 HTTPS 请求全部返回 `200` `{"status":"ok","checks":{"database":{"ok":true},"disk":{"ok":true},"task_backlog":{"ok":true},"worker_heartbeat":{"ok":true}}}`。
   - `sjtuow reconcile`：综合自检、`PRAGMA integrity_check`、`PRAGMA foreign_key_check` 三项均 `[PASS]`（`articles_published: 2`）。
2. **既有真实用户资料与头像保留及 359 新规则生效核验**
   - `GET /api/members` 返回用户 `#2 星河`（`avatar_image_id=1`，`namecard="moira"`），三档头像缩略图 `/media/r/1/fill-{88x88,176x176,288x288}.webp` 均 `200 image/webp`；虽未手选常用位置，其已填的坦克 `翡翠 3`、输出 `翡翠 5`、支援 `翡翠 1` 三位置段位已全部对外公开点亮，且头像容器无 `c-hue-*` 杂色底图。
3. **无头 Chrome 公网双视口（`1440×900` 与 `390×844`）全链路 E2E 巡检（`ALL_LIVE_360_CHECKS_PASSED`）**
   - 首页 `/`：首次访问自动弹出底部海外厂商规范 Cookie 确认栏（`管理偏好` 展开三列权限卡片、`全部接受` 写入 `sjtuow_cookie_consent` 并收起、页脚 `Cookie 设置` 重新唤起、`仅必要 Cookie` 保存均通过），首页资讯区展示两条暴雪官方最新资讯卡片（自动配官方守望先锋海报）。
   - `/news/`、`/news/overwatch-season-6-chasing-shadows/`、`/news/overwatch-winter-wanderland-2026/`：列表与详情正文、目录侧栏渲染完整。
   - `/terms/`、`/privacy/`、`/about/`：完整法律与隐私条款排版清晰。
   - `/accounts/signup/`：左栏微信/Google/GitHub、右栏邮箱注册双栏展示，已无任何「境外服务器」勾选或文案。
   - `/members/` 与 `/members/2/`：`星河` 落日帆船头像清晰加载，三位置翡翠段位单行整齐点亮。
   - 桌面与移动端全部核验页面零横向溢出、零违规内联样式、零应用脚本报错。

## 改动文件

- 本仓库：`handoff/rounds/360-release-359-live-content/{request,report,review}.md`、`handoff/archive/status-recent-357.md`、`handoff/STATUS.md`
- 机器管理仓库（`Uniseem/machine-management`，双推 GitHub + GitLab）：`服务/sjtu-ow/README.md`、`变更记录.md`
- 联觉律动运维仓库（`syntrofic/secret`，经独立分支与 PR 合入 `main`）：`servers/racknerd.md`、`services/sjtu-ow/README.md`、`push-log/2026-12-16-002.md`
