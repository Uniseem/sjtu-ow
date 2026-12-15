# 365 报告：补充 MiniMax 官方 GitHub 署名邮箱并按授权补记贡献者关联

## 1. 原因定位与交付

- **原因定位**：通过 GitHub GraphQL 查询仓库历史提交确认，344–351 轮（`0fb965f` 至 `d1c9113`）使用的 `minimax-m4@users.noreply.github.com` 未关联任何 GitHub 用户（`user: null`）；而 MiniMax 官方已验证的 GitHub 用户账号为 `MiniMax-AI-Dev`（`databaseId: 192945411`），其绑定邮箱为 `model@minimax.io`。
- **文档与署名收口**：
  1. 在 `handoff/README.md` 的 `Co-authored-by` 示例中新增 `MiniMax-M4 <model@minimax.io>`，防止后续 MiniMax 轮次再次误用无效邮箱。
  2. 按用户本轮明确指令（不改写历史记录，单独提交一次使 MiniMax 出现在 GitHub 贡献者栏；按 `AGENTS.md` 记为当轮单次例外，不作长期授权），在本轮提交尾部附带 `Co-authored-by: MiniMax-M4 <model@minimax.io>`。

## 2. 验证

- 仅涉及 `handoff/` 文档改动，无业务代码或构建产物变更（线上运行版本保持 `364-7c12120`）。
- 推送后经 GitHub GraphQL、`repos/Uniseem/sjtu-ow/stats/contributors` 与 GitHub Actions CI 实测确认 `MiniMax-AI-Dev` 账号解析及流水线状态。
