# 331 鸿蒙字体改为全量字重

## 用户要求（2026-12-14，本聊天）

330 汇报里说明了「中文只收了常规和粗体两档，为少下 8 MB；按钮等处汉字比英文略粗」后，用户：「就用全量的鸿蒙字体即可」。

## 做法

- 官方两个字体包（`HarmonyOS-Sans.zip`、`HarmonyOS-Sans-v3.zip`）都只有静态字重，没有可变字重文件；「全量」即全部 7 档：Thin、Light、Regular、Medium、Semibold、Bold、Black，SC 与 Latin 都收，仍是逐字节原始文件（v3 包与 330 收录的 6 个文件哈希一致）。
- 字重对应：100 Thin、300 Light、400 Regular、500 Medium、600 Semibold、700 Bold、900 Black；每档同时声明 Latin 与 SC 两条（同描述符），汉字不再借用相邻字重。
- 前台、后台、错误页样式同步；测试钉住全部 14 个文件的哈希。
- 浏览器只下载页面实际用到的字重，未用到的字重只增加仓库体积（SC 全量约 59 MB）。

## 验收标准

`cd web && pnpm test`、`browser-check.mjs` 通过；浏览器确认 500/600 档汉字加载 SC Medium/Semibold；设计检测无告警。
