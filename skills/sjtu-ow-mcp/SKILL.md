---
name: sjtu-ow-mcp
description: 通过 MCP 或 API 密钥管理与操作 SJTU-OW（上海交通大学守望先锋社区网站，sjtu.ow-shanghaiuniversity.com）。适用于站务管理员（管理密钥 owadmin_*）维护文章、分类、网站页面、首页置顶、战队与队员名单（含真实用户与自定义头像虚构队员）、活动、成员分组、用户与站点设置，也适用于普通成员（个人密钥 owk_*）写文章发布、上传图片、维护个人资料与报名活动。
---

# SJTU-OW 网站管理与操作指南（MCP）

本技能用于指导 AI 助手通过 SJTU-OW 官方 MCP 服务（无状态 Streamable HTTP）或同源 REST API 操作网站。

## 1. 接入配置（首次使用必读）

- **MCP 端点**：`https://sjtu.ow-shanghaiuniversity.com/api/mcp`（仅支持 `POST`，无状态 JSON-RPC 2.0）
- **认证请求头**：`Authorization: Bearer <API_KEY>`
- **两种密钥**：
  - **管理密钥（`owadmin_…`）**：由站点运维发放，对应系统身份「站务」，拥有全部管理权限。
  - **个人密钥（`owk_…`）**：已登录成员在网站后台「API 密钥」页自行生成，权限与本人登录完全一致（写/发文章、上传投稿图、改资料、报名活动）。

如果当前环境尚未接入该 MCP 服务器，引导用户在 AI 客户端的 MCP 配置中添加（勿将明文密钥提交到任何仓库或公开分享）：

```json
{
  "mcpServers": {
    "sjtu-ow": {
      "url": "https://sjtu.ow-shanghaiuniversity.com/api/mcp",
      "headers": {
        "Authorization": "Bearer <你的密钥>"
      }
    }
  }
}
```

> 若客户端不支持远程 Streamable HTTP MCP，也可在取得用户提供的密钥后，用相同 `Authorization: Bearer <密钥>` 直接调用下方对应的 REST 接口（`/api/...`）或 `POST /api/mcp`。

### 1.1 安装与配置完成后：必须主动告诉用户能做什么

**每当刚帮用户安装完本技能、配置好 MCP 或保存好密钥后，不要只回复「已配置完成」就结束。** 请立即：
1. 调用一次 `get_session`（或确认密钥前缀 `owadmin_` / `owk_`）核验连通性与当前身份；
2. 用通俗、简短的中文**主动向用户介绍这把密钥能做什么**，并给出 3–5 句可以直接开口说的使用示例，方便用户立刻上手：
   - **如果是管理密钥（`owadmin_…`，站务身份）**，告知用户可以直接用自然语言让 AI 完成：
     - **发新闻/公告/战报**：写草稿、配封面、定时或立即发布、撤回修改（例：「帮我发一篇春季赛招新公告」）
     - **维护战队与教练组名单**：新建/修改战队或教练组、添加关联真实成员或自定义头像队员、调顺序（例：「把 xxx 加到校队一队担任坦克」）
     - **管理活动与报名**：创建/发布/结束/取消赛事活动，查看活动报名板（游戏 ID、分路、段位等）
     - **编辑网站页面与首页**：改「关于我们 / 用户协议 / 隐私政策」、调首页置顶内容与新闻栏目介绍、上传图库图片、改站点设置（如 QQ 群链接、横幅等）
     - **社团分组与成员管理**：维护「社团干部」等成员分组、调整用户停用/启用状态与功能规则（注：为保护隐私，管理密钥**无法查看或搜索其他用户的注册邮箱**）
   - **如果是个人密钥（`owk_…`，普通成员身份）**，告知用户可以直接让 AI 帮忙：
     - **投稿写文章**：起草、修改、发布或撤回自己的文章并上传配图
     - **维护个人主页**：更新昵称、宣言、主玩位置/英雄、头像、游戏 ID（战网 ID 与段位）和联系方式
     - **报名社区活动**：查看开放报名的活动、一键报名或取消报名

## 2. 通用调用规则

1. **先查身份**：不确定当前密钥身份或权限时，先调用 `get_session`。
2. **参数位置**：路径参数（如 `id`、`slug`）和查询参数放顶层；JSON 请求体统一包在 `body` 字段中。
3. **乐观锁 `base_version`**：绝大多数 `PATCH` 与 `publish` 接口要求 `body.base_version`（文章/页面/活动/战队/分组/设置/个人资料）。**务必先 `GET` 读取最新 `version`，保存后再用返回的新 `version`**；若收到 `409 stale`，重新 `GET` 合并后再提交。
4. **高危写操作先确认**：执行删除（文章、活动、战队、分组、图片）、停用用户、取消活动、修改全站设置或发布公开重要公告前，先向用户列出具体目标与改动摘要，获确认后再执行。
5. **严禁泄露密钥**：不要在回复、日志、文件或公开内容中回显用户的完整密钥。
6. **用户隐私边界**：管理密钥看不到任何其他用户的注册邮箱，也无法按邮箱搜索用户；活动报名名单仅按业务需要提供游戏 ID 等参赛信息。

## 3. 常用站务与社区工作流

### 3.1 写文章、改文章与发布
- 查可选分类：`get_admin_articles_new`（或公开 `get_page_news`；含公告、战报、攻略、暴雪官方等）
- 新建草稿：`post_articles` → `body: { title, category_id, summary, body_md }`（正文为 Markdown，返回 `id` 与 `version`）
- 修改草稿：`get_admin_articles_id` → `patch_articles_id`（`body: { base_version, changes: { title, slug, category_id, summary, body_md, cover_image_id, go_live_at, expire_at, related_tournament_id } }`）
- 发布上线：`post_articles_id_publish` → `body: { base_version }`（`go_live_at` 在未来时自动定时发布）
- 撤回 / 删除：`post_articles_id_unpublish` / `delete_articles_id`

### 3.2 上传图片（封面、战队头像、文章配图）
1. 查可用图片集合：`get_admin_image_collections`（常用：`team_logo`、`site`、`article` 等）
2. 上传图片：`post_admin_images_upload`
   - `body: { title, file_name, collection_key, data_url: "data:image/webp;base64,..." }`
   - 返回的 `image.id` 可直接填到 `cover_image_id`、`avatar_image_id`、站点设置横幅等字段。
   - `/api/mcp` 单次请求上限为 24 MiB（图片解码与底层限制照站点规则）。

### 3.3 战队、教练组与队员名单管理（仅管理密钥）
战队页（`/teams/`）与首页战队区完全由数据库驱动，支持**代表战队（`kind: "team"`，默认）**与**独立教练组（`kind: "coach"`）**两种组别，且支持**关联真实用户**与**自定义虚构队员**并存：
- 查看全部战队与教练组（含隐藏）：`get_admin_teams`
- 新建战队或教练组：`post_admin_teams` → `body: { name, slug?, kind?: "team" | "coach", badge?, tagline?, honors?, is_visible?, sort_order? }`（`kind` 传 `"coach"` 即创建独立教练组，向其添加成员时 `role` 默认即为 `"coach"`）
- 修改 / 删除战队或教练组：`patch_admin_teams_id`（需 `base_version`，可改 `kind`）/ `delete_admin_teams_id`
- **添加真实用户队员**：
  1. 用 `get_admin_users_search`（传 `q`）找到目标用户的 `id`。
  2. 调 `post_admin_teams_id_members` → `body: { user_id, role?, captain?, heroes?, note?, rank_tank?, rank_damage?, rank_support?, sort_order? }`。
  3. 留空的 `name`、`avatar_image_id`、`game_id`、`role` 与三位置段位会自动继承该用户的真实资料与公开段位（遵循用户 `show_rank` 设置），且前台卡片姓名自动链接到 `/members/<user_id>/`。
- **添加虚构队员（真实用户尚未注册时）**：
  1. 如需自定义头像，先用 `post_admin_images_upload` 上传图片到 `team_logo` 或 `site` 集合拿到 `image.id`。
  2. 调 `post_admin_teams_id_members`（**不传 `user_id`**）→ `body: { name, game_id?, role, captain?, heroes?, avatar_image_id?, note?, rank_tank?, rank_damage?, rank_support?, sort_order? }`（段位分口径 `0..45`，未填的位置前台自动展示虚线问号段位标）。
  3. `role` 可选值：`tank`（坦克）、`damage`（输出）、`support`（支援）、`flex`（全能）、`coach`（教练）。
- **修改 / 补绑 / 移除队员**：
  - `patch_admin_team_members_id`：可修改任意字段、更换或清除头像（`clear_avatar: true`），也可在真实用户后续注册后传入 `user_id` 完成绑定。
  - `delete_admin_team_members_id`：移除指定队员条目。

### 3.4 网站页面、首页置顶与新闻简介（仅管理密钥）
- 固定页面（关于站点、用户协议、隐私政策）：`get_admin_pages` → `get_admin_pages_id` → `patch_admin_pages_id`（`base_version`）→ `post_admin_pages_id_publish`（新 `base_version`）。
- 首页置顶：`get_admin_home_pins_draft` → `patch_admin_home_pins_draft` → `post_admin_home_pins_publish`。
- 新闻栏目介绍：`get_admin_news_intro` → `patch_admin_news_intro` → `post_admin_news_intro_publish`。

### 3.5 活动（赛事）管理（仅管理密钥）
- 列表：`get_admin_tournaments`
- 新建并发布：`post_admin_tournaments` → `patch_admin_tournaments_id`（标题、简介、赛规 Markdown、活动与报名起止时间、封面、`sjtu_only`、`participant_contact`）→ `post_admin_tournaments_id_publish`。
- 查看报名名单（含联系方式）：`get_admin_tournaments_id_board`。
- 结束 / 取消 / 复制：`post_admin_tournaments_id_finish` / `post_admin_tournaments_id_cancel` / `post_admin_tournaments_id_copy`。

### 3.6 成员分组、用户与全站设置（仅管理密钥）
- **成员分组（如社团干部）**：`post_admin_member_groups` → `patch_admin_member_groups_id`（设名称与简介）→ `get_admin_member_groups_id_people` 搜成员 → `post_admin_member_groups_id_people` 加入 → `post_admin_member_group_people_id_title` 设职务 / `post_admin_member_group_people_id_move` 调序。
- **用户管理**：`get_admin_users_search`、`get_admin_users_id`、`patch_admin_users_id`、`post_admin_users_id_activate` / `deactivate`、单用户功能限制 `feature_rules`。
- **全站设置**：`get_admin_settings` → `patch_admin_settings`（站点简介、建站日期、QQ 群链接、首页大图与栏目横幅等）。

### 3.7 个人成员常用操作（个人密钥 `owk_…`）
- 个人资料：`get_me_profile` → `patch_me_profile`；头像：`post_me_avatar` / `delete_me_avatar`。
- 游戏 ID 与联系方式：`post_me_game_accounts` / `patch_me_game_accounts_id`、`post_me_contacts` / `patch_me_contacts_id`。
- 活动报名：`get_tournaments` → `get_tournaments_id_signup` → `post_tournaments_id_signup`（`body: { game_account_id, roles }`）/ `delete_tournaments_id_signup`。
