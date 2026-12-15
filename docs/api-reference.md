# SJTU-OW 接口注册表与权限全景手册

> **注意**：本文档由 `sjtuow apigen` 从 Go 服务端注册表自动生成，单向派生，保证代码实现与架构文档 100% 同步。**严禁手动编辑**。

## 1. 架构概览与指标

- **注册接口总数**：129 个
- **公开访问接口 (Public)**：21 个
- **登录会员接口 (Member / Verified / Feature)**：32 个
- **干部管理接口 (Cap / Superuser)**：76 个
- **限流保护**：全量写接口均显式声明 `ratelimit.Decl` 集中限流规则，杜绝内联魔法数字；
- **查询预算**：关键列表接口显式声明 `api.Budget(n)` 查询上限，防范 N+1 慢查询。

## 2. 全量接口清单与准入门禁

| 方法 | 路径 | 准入门禁 (Gate) | 限流规则 (Rate Limits) | 查询预算 | 后台分类/标签 |
|---|---|---|---|---|---|
| `DELETE` | `/api/admin/api-keys/{id}` | Member（登录成员） | 不限流 (只能撤销自己的密钥) | - | account/api-keys |
| `DELETE` | `/api/admin/categories/{id}` | Cap(article_categories.manage) | 不限流 (删除分类无需限流) | - | - |
| `DELETE` | `/api/admin/member-group-people/{id}` | Cap(member_groups.manage) | 不限流 (后台，有能力的门) | - | members/groups |
| `DELETE` | `/api/admin/member-groups/{id}` | Cap(member_groups.manage) | 不限流 (后台，有能力的门) | - | members/groups |
| `DELETE` | `/api/admin/roles/{id}/restrictions/{rule}` | Superuser（超级管理员） | 不限流 (超管删除指定角色的单功能限制) | - | members/roles |
| `DELETE` | `/api/admin/team-members/{id}` | Cap(member_groups.manage) | 不限流 (后台管理密钥操作) | - | - |
| `DELETE` | `/api/admin/teams/{id}` | Cap(member_groups.manage) | 不限流 (后台管理密钥操作) | - | - |
| `DELETE` | `/api/admin/tournaments/{id}` | Cap(tournaments.manage) | 不限流 (后台，有能力的门) | - | tournaments/list |
| `DELETE` | `/api/admin/users/{id}/feature-rules/{rule}` | Superuser（超级管理员） | 不限流 (超管删除本人指定的单条规则) | - | members/users |
| `DELETE` | `/api/articles/{id}` | Member（登录成员） | 不限流 (删除文章无需限流) | - | - |
| `DELETE` | `/api/auth/email/change` | Member（登录成员） | 不限流 (只删除当前账号的待验证邮箱) | - | - |
| `DELETE` | `/api/images/{id}` | Cap(admin.enter) | 不限流 (管理员删除图片无需限流) | - | - |
| `DELETE` | `/api/me/avatar` | Member（登录成员） | 不限流 (移除头像无需限流) | - | - |
| `DELETE` | `/api/me/contacts/{id}` | Member（登录成员） | 不限流 (删除联系方式无需限流) | - | - |
| `DELETE` | `/api/me/game-accounts/{id}` | Member（登录成员） | 不限流 (删除游戏ID无需限流) | - | - |
| `DELETE` | `/api/tournaments/{id}/signup` | Member（登录成员） | 不限流 (只能取消自己的) | - | - |
| `GET` | `/api/admin/api-keys` | Member（登录成员） | 默认 | - | account/api-keys |
| `GET` | `/api/admin/articles` | Cap(admin.enter) | 默认 | - | content/articles |
| `GET` | `/api/admin/articles/new` | Cap(admin.enter) | 默认 | - | content/articles |
| `GET` | `/api/admin/articles/{id}` | Cap(admin.enter) | 默认 | - | content/article_edit |
| `GET` | `/api/admin/articles/{id}/preview-page` | Cap(admin.enter) | 默认 | - | content/articles |
| `GET` | `/api/admin/categories` | Cap(article_categories.manage) | 默认 | - | content/categories |
| `GET` | `/api/admin/home` | Cap(admin.enter) | 默认 | - | home/home |
| `GET` | `/api/admin/home-pins/draft` | Cap(site_pages.manage) | 默认 | - | content/pages |
| `GET` | `/api/admin/image-collections` | Cap(admin.enter) | 默认 | - | content/images |
| `GET` | `/api/admin/images` | Cap(admin.enter) | 默认 | - | content/images |
| `GET` | `/api/admin/images/{id}` | Cap(admin.enter) | 默认 | - | content/images |
| `GET` | `/api/admin/member-groups` | Cap(member_groups.manage) | 默认 | - | members/groups |
| `GET` | `/api/admin/member-groups/{id}` | Cap(member_groups.manage) | 默认 | - | members/groups |
| `GET` | `/api/admin/member-groups/{id}/people` | Cap(member_groups.manage) | 默认 | - | members/groups |
| `GET` | `/api/admin/navigation` | Cap(admin.enter) | 默认 | - | home/navigation |
| `GET` | `/api/admin/news-intro` | Cap(site_pages.manage) | 默认 | - | content/pages |
| `GET` | `/api/admin/pages` | Cap(site_pages.manage) | 默认 | - | content/pages |
| `GET` | `/api/admin/pages/{id}` | Cap(site_pages.manage) | 默认 | - | content/pages |
| `GET` | `/api/admin/roles` | Superuser（超级管理员） | 默认 | - | members/roles |
| `GET` | `/api/admin/settings` | Superuser（超级管理员） | 默认 | - | settings/site |
| `GET` | `/api/admin/settings/backup` | Superuser（超级管理员） | 默认 | - | settings/site |
| `GET` | `/api/admin/teams` | Cap(member_groups.manage) | 默认 | - | - |
| `GET` | `/api/admin/teams/{id}` | Cap(member_groups.manage) | 默认 | - | - |
| `GET` | `/api/admin/tournaments` | Cap(tournaments.manage) | 默认 | - | tournaments/list |
| `GET` | `/api/admin/tournaments/editor-defaults` | Cap(tournaments.manage) | 默认 | - | tournaments/list |
| `GET` | `/api/admin/tournaments/{id}` | Cap(tournaments.manage) | 默认 | - | tournaments/list |
| `GET` | `/api/admin/tournaments/{id}/board` | Cap(tournaments.manage) | 默认 | - | tournaments/board |
| `GET` | `/api/admin/tournaments/{id}/copy-preview` | Cap(tournaments.manage) | 默认 | - | tournaments/list |
| `GET` | `/api/admin/users/search` | Superuser（超级管理员） | 默认 | - | members/users |
| `GET` | `/api/admin/users/{id}` | Superuser（超级管理员） | 默认 | - | users/detail |
| `GET` | `/api/admin/users/{id}/feature-rules` | Superuser（超级管理员） | 默认 | - | members/users |
| `GET` | `/api/auth/email/state` | Member（登录成员） | 默认 | - | - |
| `GET` | `/api/auth/reset-password/code-state` | Public（公开） | 默认 | - | - |
| `GET` | `/api/auth/reset-password/state` | Public（公开） | auth_reset_password_confirm (20/1m0s) | - | - |
| `GET` | `/api/auth/verify-email/state` | Public（公开） | 默认 | - | - |
| `GET` | `/api/images/{id}` | Public（公开） | 默认 | - | - |
| `GET` | `/api/me/agenda` | Member（登录成员） | 默认 | - | - |
| `GET` | `/api/me/export` | Member（登录成员） | account_export (5/1h0m0s) | - | - |
| `GET` | `/api/me/profile` | Member（登录成员） | 默认 | - | - |
| `GET` | `/api/me/registrations` | Member（登录成员） | 默认 | - | - |
| `GET` | `/api/members` | Public（公开） | 默认 | - | - |
| `GET` | `/api/members/{id}` | Public（公开） | 默认 | - | - |
| `GET` | `/api/page/home` | Public（公开） | 默认 | - | - |
| `GET` | `/api/page/news` | Public（公开） | 默认 | - | - |
| `GET` | `/api/page/news/{slug}` | Public（公开） | 默认 | - | - |
| `GET` | `/api/page/{slug}` | Public（公开） | 默认 | - | - |
| `GET` | `/api/session` | Public（公开） | 默认 | - | - |
| `GET` | `/api/teams` | Public（公开） | 默认 | - | - |
| `GET` | `/api/tournaments` | Public（公开） | 默认 | - | - |
| `GET` | `/api/tournaments/{id}` | Public（公开） | 默认 | - | - |
| `GET` | `/api/tournaments/{id}/signup` | Member（登录成员） | 默认 | - | - |
| `PATCH` | `/api/admin/categories/{id}` | Cap(article_categories.manage) | 不限流 (修改分类无需限流) | - | - |
| `PATCH` | `/api/admin/home-pins/draft` | Cap(site_pages.manage) | 不限流 (首页置顶自动保存由客户端防抖) | - | content/pages |
| `PATCH` | `/api/admin/images/{id}` | Cap(admin.enter) | 不限流 (图片元信息自动保存由客户端防抖) | - | content/images |
| `PATCH` | `/api/admin/member-groups/{id}` | Cap(member_groups.manage) | 不限流 (后台自动保存) | - | members/groups |
| `PATCH` | `/api/admin/news-intro` | Cap(site_pages.manage) | 不限流 (资讯栏目介绍自动保存由客户端防抖) | - | content/pages |
| `PATCH` | `/api/admin/pages/{id}` | Cap(site_pages.manage) | 不限流 (普通页自动保存由客户端防抖) | - | content/pages |
| `PATCH` | `/api/admin/settings` | Superuser（超级管理员） | 不限流 (超管修改设置) | - | settings/site |
| `PATCH` | `/api/admin/settings/backup` | Superuser（超级管理员） | 不限流 (超管版本化自动保存) | - | settings/site |
| `PATCH` | `/api/admin/team-members/{id}` | Cap(member_groups.manage) | 不限流 (后台管理密钥操作) | - | - |
| `PATCH` | `/api/admin/teams/{id}` | Cap(member_groups.manage) | 不限流 (后台管理密钥操作) | - | - |
| `PATCH` | `/api/admin/tournaments/{id}` | Cap(tournaments.manage) | 不限流 (后台自动保存) | - | tournaments/list |
| `PATCH` | `/api/admin/users/{id}` | Superuser（超级管理员） | 不限流 (后台超管逐字段自动保存，乐观版本保护) | - | members/users |
| `PATCH` | `/api/admin/users/{id}/roles` | Superuser（超级管理员） | 不限流 (管理员分配角色) | - | - |
| `PATCH` | `/api/articles/{id}` | Member（登录成员） | 不限流 (自动保存由防抖控制) | - | - |
| `PATCH` | `/api/me/contacts/{id}` | Member（登录成员） | 不限流 (编辑本人联系方式按版本逐组保存) | - | - |
| `PATCH` | `/api/me/game-accounts/{id}` | Member（登录成员） | 不限流 (更新段位无需限流) | - | - |
| `PATCH` | `/api/me/profile` | Member（登录成员） | 不限流 (修改个人资料无需限流) | - | - |
| `POST` | `/api/admin/api-keys` | Member（登录成员） | 不限流 (每人最多 10 把有效密钥，只能在登录后生成) | - | account/api-keys |
| `POST` | `/api/admin/categories` | Cap(article_categories.manage) | 不限流 (创建分类无需限流) | - | - |
| `POST` | `/api/admin/home-pins/publish` | Cap(site_pages.manage) | 不限流 (发布首页置顶) | - | content/pages |
| `POST` | `/api/admin/images/upload` | Cap(images.contribute) | 不限流 (上传图片) | - | content/images |
| `POST` | `/api/admin/markdown/preview` | Cap(admin.enter) | 不限流 (预览缓存有总量和正文大小限制) | - | content/articles |
| `POST` | `/api/admin/member-group-people/{id}/move` | Cap(member_groups.manage) | 不限流 (后台，有能力的门) | - | members/groups |
| `POST` | `/api/admin/member-group-people/{id}/title` | Cap(member_groups.manage) | 不限流 (后台，有能力的门) | - | members/groups |
| `POST` | `/api/admin/member-groups` | Cap(member_groups.manage) | 不限流 (后台，有能力的门) | - | members/groups |
| `POST` | `/api/admin/member-groups/{id}/people` | Cap(member_groups.manage) | 不限流 (后台，有能力的门) | - | members/groups |
| `POST` | `/api/admin/news-intro/publish` | Cap(site_pages.manage) | 不限流 (发布资讯栏目介绍) | - | content/pages |
| `POST` | `/api/admin/pages/{id}/publish` | Cap(site_pages.manage) | 不限流 (发布网站页面) | - | content/pages |
| `POST` | `/api/admin/roles/{id}/restrictions` | Superuser（超级管理员） | 不限流 (超管单角色单功能唯一限制) | - | members/roles |
| `POST` | `/api/admin/settings/backup/secret` | Superuser（超级管理员） | 不限流 (超管显式只写密钥) | - | settings/site |
| `POST` | `/api/admin/settings/test-email` | Superuser（超级管理员） | 不限流 (超管测试发信) | - | settings/site |
| `POST` | `/api/admin/settings/test-storage` | Superuser（超级管理员） | 不限流 (超管测试保存的对象存储设置) | - | settings/site |
| `POST` | `/api/admin/teams` | Cap(member_groups.manage) | 不限流 (后台管理密钥操作) | - | - |
| `POST` | `/api/admin/teams/{id}/members` | Cap(member_groups.manage) | 不限流 (后台管理密钥操作) | - | - |
| `POST` | `/api/admin/tournaments` | Cap(tournaments.manage) | 不限流 (后台，有能力的门) | - | tournaments/list |
| `POST` | `/api/admin/tournaments/{id}/cancel` | Cap(tournaments.manage) | 不限流 (后台，有能力的门) | - | tournaments/list |
| `POST` | `/api/admin/tournaments/{id}/copy` | Cap(tournaments.manage) | 不限流 (后台，有能力的门) | - | tournaments/list |
| `POST` | `/api/admin/tournaments/{id}/finish` | Cap(tournaments.manage) | 不限流 (后台，有能力的门) | - | tournaments/list |
| `POST` | `/api/admin/tournaments/{id}/publish` | Cap(tournaments.manage) | 不限流 (后台，有能力的门) | - | tournaments/list |
| `POST` | `/api/admin/users/{id}/activate` | Superuser（超级管理员） | 不限流 (管理员启用用户) | - | - |
| `POST` | `/api/admin/users/{id}/deactivate` | Superuser（超级管理员） | 不限流 (管理员停用用户) | - | - |
| `POST` | `/api/admin/users/{id}/feature-rules` | Superuser（超级管理员） | 不限流 (超管单条功能规则，唯一约束保护) | - | members/users |
| `POST` | `/api/articles` | Member（登录成员） | 不限流 (创建草稿无需限流) | - | - |
| `POST` | `/api/articles/{id}/publish` | Member（登录成员） | 不限流 (发布文章无需限流) | - | - |
| `POST` | `/api/articles/{id}/unpublish` | Member（登录成员） | 不限流 (撤下文章无需限流) | - | - |
| `POST` | `/api/auth/change-password` | Member（登录成员） | auth_change_password (5/1m0s) | - | - |
| `POST` | `/api/auth/delete-account` | Member（登录成员） | account_delete_try (5/1h0m0s) | - | - |
| `POST` | `/api/auth/email/change` | Member（登录成员） | auth_manage_email (10/1m0s) | - | - |
| `POST` | `/api/auth/email/change/confirm` | Member（登录成员） | auth_manage_email (10/1m0s) | - | - |
| `POST` | `/api/auth/login` | Public（公开） | auth_login (30/1m0s) | - | - |
| `POST` | `/api/auth/logout` | Member（登录成员） | 不限流 (退出登录无需限流) | - | - |
| `POST` | `/api/auth/reauthenticate` | Member（登录成员） | auth_reauthenticate (10/1m0s) | - | - |
| `POST` | `/api/auth/register` | Public（公开） | auth_signup (20/1m0s) | - | - |
| `POST` | `/api/auth/resend-code` | Public（公开） | auth_resend_email_code (10/1m0s) | - | - |
| `POST` | `/api/auth/reset-password` | Public（公开） | auth_reset_password (20/1m0s) | - | - |
| `POST` | `/api/auth/reset-password/complete` | Public（公开） | auth_reset_password_confirm (20/1m0s) | - | - |
| `POST` | `/api/auth/reset-password/verify` | Public（公开） | auth_reset_password_confirm (20/1m0s) | - | - |
| `POST` | `/api/auth/verify-email` | Public（公开） | auth_verify_email (10/1m0s) | - | - |
| `POST` | `/api/me/avatar` | Member（登录成员） | avatar_upload (5/24h0m0s) | - | - |
| `POST` | `/api/me/contacts` | Member（登录成员） | 不限流 (添加联系方式由类型唯一约束控制) | - | - |
| `POST` | `/api/me/game-accounts` | Member（登录成员） | 不限流 (绑定游戏ID由上限5个控制) | - | - |
| `POST` | `/api/tournaments/{id}/signup` | Feature(tournament_register) | 不限流 (每人每项活动一条，更新同一条) | - | - |

## 3. 干部角色能力对照表 (Who Can Do What)

依据系统设计，后台功能实行细粒度能力权限控制，超级管理员与具备特定能力的角色可进入对应后台标签：

| 干部角色 | 对应后台能力 (Capabilities) | 负责后台大类/标签 |
|---|---|---|
| **超级管理员 (Superuser)** | 全量所有能力 (`*`) | 全站后台所有分类与所有页面 |
| **活动管理员 (Activity Admin)** | `tournaments.manage`<br>`contacts.view` | 活动（活动发布与编辑、个人报名名单、报名者联系方式、活动通知） |
| **内容编辑 (Content Editor)** | `articles.edit_any`<br>`articles.publish_own`<br>`site_pages.manage`<br>`member_groups.manage` | 内容与成员分组（文章与页面、首页置顶、分类、媒体库、成员分组、内容审核） |
| **普通会员 (Member)** | 基础身份权限 | 个人中心资料、个人报名活动、文章评论、投稿、头像上传 |
| **访客 (Visitor)** | 公开访问 | 首页、公开新闻阅读、活动公开展示、校队展示、成员墙浏览 |
