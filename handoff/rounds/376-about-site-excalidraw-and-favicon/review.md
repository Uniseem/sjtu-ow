# 第 376 轮自检与复核（Review）

- **设计一致性**：已先行更新 `docs/design-next.md` 记录「关于站点」三节结构、Excalidraw 架构图源文件留存及 `/assets/ow/crest-*` 防缓存图标族方案；未改动任何已生成契约文件（`web/packages/api/src/gen/`、`docs/api-reference.md`）。
- **安全与隐私边界**：仔细核查 `/about/` 的「网络配备」正文、图片文字与 `.excalidraw` 源文件，仅描述云主机地域（美西洛杉矶）、回环隔离结构、域名 CNAME 链及境内外 DNS 分流机制，未包含任何源站公网 IP、境内反代节点 IP、SSH 端口或密钥信息。
- **CSP 与字体合规**：零内联 `style` 属性，全站严格 CSP（`script-src 'self'; style-src 'self'; img-src 'self' data:`）下无头浏览器实测零违规；HarmonyOS Sans 原始字体文件未作任何修改，并在「关于站点 → 站点功能」中保留明确的开源字体使用说明。
- **网关测试对齐**：`deploy/Caddyfile.new` 的 `/favicon.ico` 与 `/apple-touch-icon.png` 改为 `302 -> /assets/ow/crest-*` 后，`e2e/caddy/smoke.sh` 已同步更新对应断言，确保 CI 网关冒烟测试一致通过。
