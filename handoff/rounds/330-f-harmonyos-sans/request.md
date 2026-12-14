# 330 全站字体改为 HarmonyOS Sans（中英文）

## 用户要求（2026-12-14，本聊天）

「字体都用鸿蒙字体吧，无论中英」。用户此前已指示前台视觉「自己处理和优化，自己做决定，不用中途问我」。

## 许可证核对（新增第三方素材）

HarmonyOS Sans Fonts License Agreement（华为终端有限公司；全文见 OpenHarmony 官方仓库 `global_system_resources/LICENSE_Fonts`）：免版税、可撤销，允许随软件使用、复制、嵌入、再分发**未修改**的字体副本；条件：①在软件中显著注明使用了 HarmonyOS Sans；②不得修改字体或其组件；③不得单独分发或出售字体；④保留版权声明与协议。不是 GPL/AGPL；用户明确要求使用。

据此决定：

- 只放官方字体包（`https://developer.huawei.com/images/download/next/HarmonyOS-Sans.zip`）里的原始 TTF，逐字节不改；**不子集化、不转 woff2**（都算修改）。传输压缩交给 Caddy（`encode` 默认压缩 `font/*`）。
- 页脚加一条「字体使用 HarmonyOS Sans」；许可证全文随字体放 `harmonyos/LICENSE.txt`；`THIRD_PARTY_NOTICES.md` 登记。

## 本轮范围

1. 收录 Latin 版 Regular/Medium/Semibold/Bold（各约 156 KB）与 SC 版 Regular/Bold（各约 8.4 MB）；删除 316 轮的 Chakra Petch 子集。
2. 前台、后台（共用 `input.css`）和错误页的正文、标题、导航、按钮、数字、品牌字全部改用 HarmonyOS Sans；拉丁字符与数字走 Latin 文件，汉字走 SC 文件（400/500 用 Regular，600/700 用 Bold），本机已装的优先用本机。代码块仍用等宽字体。
3. 维护页的策略不允许加载网页字体，只能用访客本机已装的 HarmonyOS Sans，没装时退回系统字体。
4. 测试：钉住 6 个字体文件的 SHA-256（防止日后被子集化或转格式而违反许可证）、许可证文件存在、样式只引用这些文件、页脚有声明。

## 代价

首次访问需要下载约 17 MB 的中文字体（gzip 实测约 11 MB，Caddy 默认压缩级别下会略大），之后长期缓存；文字先用系统字体显示，加载完替换，汉字等宽，替换时版面基本不动。

## 验收标准

`cd web && pnpm test`、`browser-check.mjs` 通过；浏览器里确认中英文都实际加载并使用 HarmonyOS Sans（前台、后台、错误页）；设计检测无告警。
