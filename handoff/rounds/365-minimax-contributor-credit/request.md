# 365 补充 MiniMax 官方 GitHub 署名邮箱并按授权补记贡献者关联

## 背景

344–351 轮由 pi 调用 `MiniMax-M4` 完成共 8 轮前端改造，但当时提交尾部使用了未绑定任何 GitHub 账号的猜测邮箱 `minimax-m4@users.noreply.github.com`（GitHub GraphQL 解析 `user: null`），导致 MiniMax 未能出现在仓库首页右侧 GitHub Contributors（贡献者）栏。
用户本轮明确指示：「以及要让 minimax 出现在贡献者栏里，github 的，这个你可以单独随便改几个字然后交个 commit，没必要改写之前的 commit 记录」。按 `AGENTS.md`「本轮用户授权优先，例外记进 request 和 STATUS，不能当作长期授权」，本轮以一次单次授权提交补齐 `handoff/README.md` 中的 MiniMax 官方验证邮箱示例，并在本轮提交尾部附带 `Co-authored-by: MiniMax-M4 <model@minimax.io>`（已绑定官方 GitHub 账号 `MiniMax-AI-Dev`，UID `192945411`），不改写 344–351 历史提交记录，也不修改本地 `Uniseem` 提交作者身份。

## 本轮范围

### 做什么
1. 在 `handoff/README.md`「提交与交班」署名示例中补充 `MiniMax-M4 <model@minimax.io>`，避免后续 pi / MiniMax 轮次再误写未注册的 noreply 地址。
2. 按用户当轮明确授权，在本轮提交共同作者中同时署当前执行模型 `Gemini 4 Carbon` 与 `MiniMax-M4 <model@minimax.io>`（仅限本轮单次补记 344–351 历史贡献，不作长期跨助手代署授权），推送后通过 GitHub GraphQL 与 `stats/contributors` 接口验证 `MiniMax-AI-Dev` 已成功关联并等待 CI 全绿。

### 明确不做什么
- 不重写任何历史提交，不改动本地 `Uniseem` git author/committer 配置，不改动业务代码（线上 `364-7c12120` 无需重新发版）。
