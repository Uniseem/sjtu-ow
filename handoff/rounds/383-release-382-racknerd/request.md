# 第 383 轮任务说明：部署 383-8e4a2a2 至 RackNerd 正式站并验证管理密钥邮箱隐私与页脚 GitHub 入口

## 任务目标

1. 从干净源码树（`8e4a2a2`）构建并校验 `383-8e4a2a2` `linux/amd64` 生产镜像。
2. 在 RackNerd 建立升级前快照备份后平滑滚动升级至 `383-8e4a2a2`。
3. 线上实测 `reconcile`、`/healthz`、公网首页页脚 GitHub 图标与链接，以及管理密钥调用 `/api/admin/users/search`、`?q=@`、`/api/admin/users/{id}` 均不返回/不匹配任何用户注册邮箱。
