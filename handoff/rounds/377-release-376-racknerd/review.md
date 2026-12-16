# 第 377 轮发版复核（Review）

- **备份与可回滚性**：停写容器后已建立完整数据与媒体归档、Compose 配置备份、Caddyfile 备份与上一版镜像 ID 记录，校验和已登记入报告。
- **网关图标缓存彻底清除**：经国内 NetLab 边缘节点实测确认 `/favicon.ico` 已返回 `302 -> /assets/ow/crest-favicon.ico`，HTML `<head>` 首选 `/assets/ow/crest-favicon.svg`（`sizes="any"`），回访浏览器与 CDN 均不再命中旧 `/static/img/favicon.*` 缓存。
- **公开信息安全**：核验线上 `/about/` 正文及两张架构图文字，未出现任何源站直连 IP、国内反代节点 IP、SSH 端口或密钥凭据。
