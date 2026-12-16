# 371 构建 371-1f09319 镜像并滚动升级至 Syntrofic RackNerd 正式站

## 背景

第 370 轮（提交 `1f09319fe51ae61ce9fb0946ad6b71719f99fba1`）已完成页头景深对焦轮播单段连续曲线拆分（彻底消除 `18%`、`34%` 两次分段缓动刹停与 `35%` `filter: none` 离屏纹理销毁抖动）及空闲期备用 DOM `<img>` 预解码绑定。按用户此前明确授权直接发版上线至 Syntrofic RackNerd 正式站。

## 本轮范围

1. 在 GitHub Actions 从 `1f09319` 干净源码树构建 `sjtu-ow-next-{server,web}:371-1f09319`（`linux/amd64`），探针校验后立即删除临时分支。
2. 在 RackNerd 完成升级前快照备份后平滑滚动升级容器，确认双域名六路径 `/healthz`、`reconcile` 与新 `worker` 租约接管全绿。
3. 通过国内 NetLab（`38.58.57.247`）无头 Chrome 对线上 `/news/` 页头景深拉焦连续采样 `80ms` 轨迹，验证线上零中段停顿回弹，并同步 `handoff/STATUS.md`、`machine-management` 与 `syntrofic/secret`。
