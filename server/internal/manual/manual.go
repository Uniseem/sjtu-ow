package manual

import (
	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
)

// Step 是手册的一个步骤。
type Step struct {
	Text      string `json:"text"`
	LinkURL   string `json:"link_url,omitempty"`
	LinkLabel string `json:"link_label,omitempty"`
}

// Part 是手册的一个角色板块。
type Part struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Steps []Step `json:"steps"`
}

var ownerPart = Part{
	Key:   "owner",
	Title: "超级管理员（站长）",
	Steps: []Step{
		{
			Text:      "上线清单：后台首页下面列着还没做的配置，逐项完成。最要紧的是全站设置里的邮件（SMTP）：注册要验证邮箱，配好后点「发送测试邮件」。",
			LinkURL:   "/admin/",
			LinkLabel: "后台首页",
		},
		{
			Text:      "分配角色：「成员 → 用户与权限」里编辑某人 → 角色，勾「内容编辑」「赛事管理员」「内战管理员」或「认证作者」。各角色能做什么、按组关功能在旁边的「角色」小标签里。",
			LinkURL:   "/admin/users/",
			LinkLabel: "用户",
		},
		{
			Text: "出问题时看待办：邮件发不出去、后台任务没在运行、备份没跑或上传失败、AI 审核有内容没看成，每条都写了原因和去哪儿处理。",
		},
		{
			Text: "每天夜里服务器的定时任务会备份、清理旧数据（顺带提醒和关闭没人处理的入队申请），见 README「定时维护」。本地备份按全站设置中的保留天数清理。",
		},
		{
			Text:      "年审、换届总结要报的数（办了几场赛事、多少人参加、新增多少成员）在「数据」，选好时间段可以下载逐场的表。",
			LinkURL:   "/admin/activity/",
			LinkLabel: "活动数据",
		},
	},
}

var contentPart = Part{
	Key:   "content",
	Title: "内容编辑",
	Steps: []Step{
		{
			Text:      "网站默认信任所有人：投稿、头像都是发了就公开，不用你先审。",
			LinkURL:   "/admin/",
			LinkLabel: "后台首页",
		},
		{
			Text:      "在「审核 → 内容」查看已有记录并填写人工复核结果。需要作者修改时，用「要求作者修改」发一段说明。文章有问题，打开它撤下或直接改。",
			LinkURL:   "/admin/moderation/",
			LinkLabel: "内容审核记录",
		},
		{
			Text:      "头像：「审核 → 头像」按上传时间列出，看到不合适的就撤下（要选原因，撤下后问要不要发信告诉本人）。",
			LinkURL:   "/admin/avatars/",
			LinkLabel: "头像",
		},
		{
			Text:      "评论：在文章页上直接隐藏、恢复、置顶，也可以到「审核 → 评论」统一看，每行直接点隐藏或置顶。",
			LinkURL:   "/admin/comments/",
			LinkLabel: "评论",
		},
		{
			Text:      "发文章和群发：「内容 → 文章」右上的「写文章」，写完点「发布」。重要的公告发布后，在文章列表这一行的「通知全体成员」里群发给开着活动通知的成员。正文用 Markdown 写，工具栏点「?」看写法，图片拖进来或粘贴就上传。",
			LinkURL:   "/admin/articles/",
			LinkLabel: "文章",
		},
		{
			Text: "定时上线和下线：编辑页「网址和发布时间」一组里填定时上线（到点自动发布）或定时下线（到点自动撤下），再点「发布」。到点后半分钟内生效。要上线时同时群发，在文章列表这一行的「通知全体成员」里安排好。",
		},
		{
			Text:      "首页的置顶文章、资讯栏目的介绍、关于我们和两份协议在「内容 → 网站页面」里改；文章分类在「内容 → 分类」。",
			LinkURL:   "/admin/pages/",
			LinkLabel: "网站页面",
		},
		{
			Text:      "成员展示上的分组和职务（比如「社团干部 · 社长」）在这里维护。",
			LinkURL:   "/admin/member-groups/",
			LinkLabel: "成员分组",
		},
	},
}

var tournamentsPart = Part{
	Key:   "tournaments",
	Title: "赛事管理员",
	Steps: []Step{
		{Text: "新建赛事时填写标题和报名时间。发布前可以预览通知，发布后成员可以自行报名。", LinkURL: "/admin/tournaments/new/", LinkLabel: "新建赛事"},
		{Text: "在赛事列表打开报名名单。改期后可通知报名者，比赛结束后在更多菜单里标记已结束。", LinkURL: "/admin/tournaments/", LinkLabel: "赛事"},
		{Text: "需要审核的历史战队报名在审核区处理。驳回时要写备注。", LinkURL: "/admin/registrations/", LinkLabel: "报名审核"},
	},
}

var scrimsPart = Part{
	Key:   "scrims",
	Title: "历史赛事管理",
	Steps: []Step{
		{Text: "在赛事列表查看已有报名、更新赛事和通知报名者。", LinkURL: "/admin/tournaments/", LinkLabel: "赛事"},
	},
}

var authorsPart = Part{
	Key:   "authors",
	Title: "认证作者",
	Steps: []Step{
		{
			Text:      "你的文章发布后直接上线；网址、搜索描述和定时上线下线在编辑页的「网址和发布时间」一组里。只能改自己的文章。正文用 Markdown 写，工具栏点「?」看写法，图片拖进来或粘贴就上传。",
			LinkURL:   "/admin/articles/",
			LinkLabel: "我的文章",
		},
	},
}

// PartsFor 获取当前用户有权阅读的手册章节。
func PartsFor(v *app.Viewer) []Part {
	if v == nil || v.Disabled {
		return nil
	}
	if v.Superuser {
		return []Part{ownerPart, contentPart, tournamentsPart, scrimsPart}
	}

	var parts []Part
	if v.HasRole(accounts.RoleContentEditor) || v.HasCap(accounts.CapArticlesEditAny) {
		parts = append(parts, contentPart)
	}
	if v.HasRole(accounts.RoleTournamentAdmin) || v.HasCap(accounts.CapTournamentsManage) {
		parts = append(parts, tournamentsPart)
	}
	if v.HasRole(accounts.RoleScrimAdmin) || v.HasCap(accounts.CapScrimsManage) {
		parts = append(parts, scrimsPart)
	}
	if v.HasRole(accounts.RoleCertifiedAuthor) && !v.HasRole(accounts.RoleContentEditor) {
		parts = append(parts, authorsPart)
	}
	return parts
}
