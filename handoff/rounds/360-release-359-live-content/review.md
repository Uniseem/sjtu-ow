# 360 独立复核记录

## 复核结论

通过（`PASS`）。

## 核对清单

1. **生产安全与零覆写核验**：升级前已在 RackNerd 完成 `current-data-media.tar.gz`、`rollback.compose.json` 与旧镜像 ID 快照备份（`/root/sjtu-ow-backups/release-360-before-upgrade-20261215-193930Z/`）；采用按序 `stop -t 30`（`worker` → `server`）原地滚动升级，未清空或覆盖线上 SQLite 库与媒体卷，既有真实用户 `#2 星河` 账号、头像图片与段位完整无损。
2. **零明文凭据核验**：管理密钥仅在发布脚本进程内存中经 SSH 读取调用同源 API，未写入任何本地文件、终端输出、提交记录或三方仓库；GitHub Actions 临时构建分支与 RackNerd `/tmp/release-360` 均已彻底清理。
3. **业务需求与线上实效逐项核对**：
   - 全站头像统一、透明头像去杂色底图与三档 WebP 缩略图：`#2 星河` 头像在 `/members/` 与 `/members/2/` 实测 `naturalWidth > 0` 且无 `c-hue-*` 底图。
   - 无操作 `0.7s` 自动保存反馈、去强制联系方式、报名「完整 ID 或联系方式二选一」、开启公开段位时有填即公开、去掉我的报名页「修改邮箱」行、注册页无境外勾选且右栏原位切换验证码：`360-966a68d` 已全量搭载上线，线上 `#2 星河` 三位置翡翠段位已自动点亮。
   - 海外厂商风格底部 Cookie 确认栏、完整《用户协议》《隐私政策》《关于我们》及两条暴雪最新《守望先锋》官方资讯：公网 `https://sjtu.ow-shanghaiuniversity.com` 无头 Chrome `1440×900` 与 `390×844` 全链路实测与截图核验通过（`ALL_LIVE_360_CHECKS_PASSED`）。
