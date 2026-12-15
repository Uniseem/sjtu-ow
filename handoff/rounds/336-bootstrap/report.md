# 336 实现报告

## 结论

完成，自查通过。不涉及前台与迁移；随 337 部署。

## 逐条结果

1. `server/cmd/sjtuow/main.go`：命令 `bootstrap` 与 `Bootstrap(ctx, d, now)`。一个写事务内：`pages` 插入 `news_index/news「新闻」`、`site_page/about「关于我们」`、`terms「用户协议」`、`privacy「隐私政策」`（`live=1`、公开，`ON CONFLICT(kind,slug) DO NOTHING`），并补 `news_index`（空介绍）与 `site_pages`（空正文）行；`article_categories` 插入 公告/notice、战报/reports、攻略/guides、暴雪官方/blizzard（排序 1–4，全部允许投稿，`ON CONFLICT DO NOTHING`）。返回新增行数。
2. `main_test.go`：`TestBootstrapMakesTheEmptySkeletonOnce`。
3. `docs/operations.md`：全新部署顺序。

## 验收输出

本机，Go 1.26.12。

- `gofmt -l .` 空；`go vet ./...`、`staticcheck ./...` 通过；`go test -count=1 ./...` 17 个包 ok；`apigen` 无差异。
- 变异：去掉页面插入的 `ON CONFLICT` → 测试第二次运行报 UNIQUE 失败，已还原。
- 本地演练（全新库，迁移到 41）：`bootstrap` 输出「新增 12 项」，再跑「新增 0 项」；`/`、`/news/`、`/news/?category=blizzard`、`/about/`、`/terms/`、`/privacy/`、`/members/`、`/tournaments/`、`/teams/`、`/accounts/login/` 全部 200（演练前新闻与三页为 404）；用 `admin-key` 生成的管理密钥经 MCP 依次调用 `get_admin_pages_id` → `patch_admin_pages_id`（写入正文）→ `post_admin_pages_id_publish`，`/terms/` 显示所写正文。
- Web 未改，未重跑。

## 改动文件

- `server/cmd/sjtuow/{main.go,main_test.go}`、`docs/operations.md`
- `handoff/rounds/336-bootstrap/{request,report,review}.md`、`handoff/STATUS.md`、`handoff/archive/status-recent-333.md`
