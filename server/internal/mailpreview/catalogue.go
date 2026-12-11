package mailpreview

import (
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
)

const (
	sampleRoot     = "https://example.invalid"
	tournamentName = "2026 秋季校内杯"
	memberName     = "小天使"
)

var specimenDate = time.Date(2026, time.October, 3, 6, 20, 0, 0, time.UTC)

type Sample struct {
	Key    string
	Group  string
	Title  string
	To     string
	Name   string
	Source string
	Letter mail.Letter
}

func sampleURL(path string) string { return sampleRoot + path }
func specimen(key, group, title, to, name, source string, letter mail.Letter) Sample {
	return Sample{Key: key, Group: group, Title: title, To: to, Name: name, Source: source, Letter: letter}
}
func plainSubject(letter mail.Letter) string { return strings.TrimSpace(letter.Subject) }

func Catalogue() []Sample {
	link := sampleURL("/tournaments/1/")
	unsub := sampleURL("/unsubscribe/sample/")
	actReason := "你收到这封邮件，是因为你在社区开着「活动通知」。"
	regReason := "你收到这封邮件，是因为你报名了「" + tournamentName + "」。"
	facts := [][2]string{{"活动时间", "2026-11-08 14:00"}, {"选手联系方式", "选手群（虚构）987654321"}}
	updated := mail.Letter{
		Subject:    "活动有更新：" + tournamentName,
		Lead:       "「" + tournamentName + "」的时间改了：原来 2026-11-07 14:00，现在 2026-11-08 14:00。",
		Facts:      facts,
		Paragraphs: []string{"管理员的说明：场地改到了线上，开赛前一小时进群看房间号。"},
		Action:     []string{"查看活动页面", link},
		Reason:     regReason,
	}
	updatedAgain := updated
	updatedAgain.Notice = "关于这场活动「" + tournamentName + "」，之前已经发过 1 次邮件，这次可能有修改，请以这封为准。"

	return []Sample{
		specimen("verify", "账号", "注册 / 修改邮箱验证码", "注册人", memberName, "server/internal/accounts/service.go", mail.Letter{
			Subject: "邮箱验证码", Lead: "你正在注册 SJTU-OW，或者给账号换一个邮箱。请在页面上输入下面的验证码：", Code: "482915",
			Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在本站填写了这个邮箱。",
		}),
		specimen("reset", "账号", "找回密码验证码", "本人", memberName, "server/internal/accounts/service.go", mail.Letter{
			Subject: "找回密码验证码", Lead: "你正在重置 SJTU-OW 账号的密码。请在页面上输入下面的验证码：", Code: "730264",
			Note: "验证码 3 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，你的密码不会改变。", Reason: "你收到这封邮件，是因为有人用这个邮箱申请了找回密码。",
		}),
		specimen("unknown", "账号", "没有注册的邮箱", "填写的邮箱", "", "server/internal/accounts/service.go", mail.Letter{
			Subject: "这个邮箱还没有注册", Lead: "有人用这个邮箱在 SJTU-OW 申请了账号操作（比如找回密码），但这个邮箱还没有注册过。",
			Paragraphs: []string{"你可以用这个邮箱注册一个新账号。如果不是你本人的操作，请忽略这封邮件。"},
			Action:     []string{"注册账号", sampleURL("/accounts/signup/")}, Reason: "你收到这封邮件，是因为有人在找回密码页面填写了此邮箱。",
		}),
		specimen("exists", "账号", "已经注册过的邮箱", "填写的邮箱", "", "server/internal/accounts/service.go", mail.Letter{
			Subject: "这个邮箱已经注册过", Lead: "有人用这个邮箱（member@example.invalid）在 SJTU-OW 注册，但它已经注册过了，所以没有新建账号。",
			Paragraphs: []string{"如果忘了密码，可以在找回密码页面重置。如果不是你本人的操作，请忽略这封邮件。"},
			Action:     []string{"找回密码", sampleURL("/accounts/password/reset/")}, Reason: "你收到这封邮件，是因为有人用此邮箱尝试注册 SJTU-OW。",
		}),
		specimen("verify-resend", "账号", "重新发送邮箱验证码", "未验证成员", memberName, "server/internal/accounts/service.go", mail.Letter{
			Subject: "邮箱验证码", Lead: "你的 SJTU-OW 邮箱验证码如下：", Code: "482915",
			Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在 SJTU-OW 申请重新发送邮箱验证码。",
		}),
		specimen("verify-already", "账号", "邮箱已经完成验证", "已验证成员", memberName, "server/internal/accounts/service.go", mail.Letter{
			Subject: "你的邮箱已完成验证", Lead: "有人在 SJTU-OW 尝试为这个邮箱重新发送验证码，但该邮箱此前已经完成了验证，无需再次验证。",
			Action: []string{"登录账号", sampleURL("/accounts/login/")}, Note: "如果你忘记了密码，可以通过找回密码重新设置。", Reason: "你收到这封邮件，是因为有人在 SJTU-OW 尝试重新发送邮箱验证码。",
		}),
		specimen("verify-at-login", "账号", "登录时验证邮箱", "未验证成员", memberName, "server/internal/accounts/service.go", mail.Letter{
			Subject: "邮箱验证码", Lead: "有人用这个邮箱登录 SJTU-OW，但它还没有验证过。请输入下面的验证码完成验证：", Code: "518204",
			Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在本站用这个邮箱登录。",
		}),
		specimen("email-change-code", "账号", "更换登录邮箱验证码", "新邮箱", memberName, "server/internal/accounts/service.go", mail.Letter{
			Subject: "验证你的新邮箱", Lead: "你正在更换 SJTU-OW 账号的登录邮箱。请在页面上输入下面的验证码：", Code: "610248",
			Note: "验证码 15 分钟内有效、最多尝试 3 次。如果这不是你本人的操作，请忽略这封邮件。", Reason: "你收到这封邮件，是因为有人申请将此邮箱绑定为 SJTU-OW 账号。",
		}),
		specimen("email-changed", "账号", "登录邮箱已更换", "原邮箱", memberName, "server/internal/accounts/email_flow.go", mail.Letter{
			Subject: "你的登录邮箱已更换", Lead: "你的 SJTU-OW 账号登录邮箱已更换。", Facts: [][2]string{{"新邮箱", "new-member@example.invalid"}},
			Paragraphs: []string{"如果不是你本人的操作，请尽快联系管理员。"}, Reason: "你收到这封邮件，是因为这是该账号原来的登录邮箱。",
		}),
		specimen("avatar-taken-down", "账号", "头像被撤下", "上传的人", memberName, "server/internal/accounts/avatar_review.go", mail.Letter{
			Subject: "你的头像已被撤下", Lead: "管理员撤下了你上传的头像，网站会使用默认头像。", Facts: [][2]string{{"原因", "色情低俗"}},
			Paragraphs: []string{"你可以上传符合社区规则的新头像。"}, Action: []string{"打开个人中心", sampleURL("/me/")}, Reason: "你收到这封邮件，是因为你在 SJTU-OW 上传过头像。",
		}),
		specimen("tournament-reminder", "活动", "活动开始提醒", "已报名的成员", memberName, "server/internal/tournaments/notify.go", mail.Letter{
			Subject: "活动提醒：" + tournamentName, Lead: "「" + tournamentName + "」将在 2026-11-08 14:00 开始，你已报名参加。", Facts: facts,
			Paragraphs: []string{"请以活动页面上的安排为准。临时无法参加时，请尽早联系管理员。"}, Action: []string{"查看活动页面", link}, Reason: regReason,
		}),
		specimen("tournament-update", "活动", "活动有更新", "已报名的成员", memberName, "server/internal/tournaments/notify.go", updated),
		specimen("tournament-update-again", "活动", "活动有更新（多次通知）", "已报名的成员", memberName, "server/internal/notify/announce.go", updatedAgain),
		specimen("cancelled", "活动", "活动取消", "已报名的成员", memberName, "server/internal/tournaments/notify.go", mail.Letter{
			Subject: "活动已取消：" + tournamentName, Lead: "「" + tournamentName + "」已经取消，你的报名不再有效。", Facts: [][2]string{{"说明", "场地临时不能用，改期另行通知。"}},
			Paragraphs: []string{"之后有新的活动会在网站上公布。"}, Action: []string{"查看活动页面", link}, Reason: regReason,
		}),
		specimen("new-tournament", "活动通知", "新活动通知（群发）", "开着活动通知的成员", memberName, "server/internal/tournaments/announce.go", mail.Letter{
			Subject: "新活动：" + tournamentName, Lead: "社团发布了新的活动「" + tournamentName + "」，现在可以报名了。",
			Facts:      [][2]string{{"活动时间", "2026-11-08 14:00"}, {"报名开始", "2026-10-01 00:00"}, {"报名截止", "2026-11-01 23:59"}, {"参与资格", "仅限交大成员"}},
			Paragraphs: []string{"个人直接报名，欢迎社团成员参与。"}, Action: []string{"查看并报名", link}, Reason: actReason, Unsubscribe: unsub,
		}),
		specimen("new-tournament-upcoming", "活动通知", "新活动通知（报名尚未开始）", "开着活动通知的成员", memberName, "server/internal/tournaments/announce.go", mail.Letter{
			Subject: "新活动：" + tournamentName, Lead: "社团发布了新的活动「" + tournamentName + "」，报名将在 2026-10-10 00:00 开始。",
			Facts:      [][2]string{{"活动时间", "2026-11-08 14:00"}, {"报名开始", "2026-10-10 00:00"}, {"报名截止", "2026-11-01 23:59"}},
			Paragraphs: []string{"请先完善游戏 ID 和联系方式。"}, Action: []string{"查看活动页面", link}, Reason: actReason, Unsubscribe: unsub,
		}),
		specimen("new-article", "活动通知", "新文章通知（群发）", "开着活动通知的成员", memberName, "server/internal/content/announce.go", mail.Letter{
			Subject: "公告：秋季招新开始了", Lead: "社团发布了一篇公告「秋季招新开始了」。", Paragraphs: []string{"面向全校，不限段位，欢迎加入。"},
			Action: []string{"阅读全文", sampleURL("/news/autumn-recruiting/")}, Reason: actReason, Unsubscribe: unsub,
		}),
		specimen("patrol", "审核", "AI 巡查发现可能不妥的内容", "全部超级管理员", "站长", "server/internal/moderation/service.go", mail.Letter{
			Subject: "AI 巡查发现 3 条可能不妥的内容", Lead: "这一轮内容巡查发现了 3 条可能需要人工复核的内容。AI 的判断仅供参考。",
			Items:    [][2]string{{"评论 · 高风险：不当言论示例", sampleURL("/admin/moderation/42/")}, {"文章 · 中风险：隐私信息示例", sampleURL("/admin/moderation/43/")}},
			ItemLink: "巡查详情", Action: []string{"打开巡查记录", sampleURL("/admin/moderation/")}, Reason: "你收到这封邮件，是因为你是站点管理员。",
		}),
		specimen("ask-author", "审核", "要求修改内容", "内容的作者", memberName, "server/internal/moderation/service.go", mail.Letter{
			Subject: "请修改你的文章", Lead: "社区的管理员看过你发布的一篇文章，请你按下面的说明修改。", Facts: [][2]string{{"内容类型", "文章"}, {"内容片段", "比赛录像里出现了未经同意的真实姓名。"}},
			Paragraphs: []string{"管理员的说明：请移除未经同意公开的姓名。", "改完保存就行，不用回复这封邮件。"}, Action: []string{"去修改", sampleURL("/admin/articles/1/")}, Reason: "你收到这封邮件，是因为你在社区发布的内容需要修改。",
		}),
		specimen("ask-author-again", "审核", "再次要求修改内容", "内容的作者", memberName, "server/internal/moderation/service.go", mail.Letter{
			Subject: "请修改你的文章", Notice: "关于这条文章，之前已经发过 1 次修改提醒，这次可能有修改，请以这封为准。",
			Lead: "社区的管理员看过你发布的一篇文章，请你按下面的说明修改。", Facts: [][2]string{{"内容类型", "文章"}, {"内容片段", "比赛录像里出现了未经同意的真实姓名。"}},
			Paragraphs: []string{"管理员的说明：请移除未经同意公开的姓名。"}, Action: []string{"去修改", sampleURL("/admin/articles/1/")}, Reason: "你收到这封邮件，是因为你在社区发布的内容需要修改。",
		}),
		specimen("smtp", "后台", "SMTP 测试邮件", "操作的管理员", "管理员", "server/internal/settings/settings.go", mail.Letter{
			Subject: "SMTP 测试邮件", Lead: "这是一封来自网站后台的测试邮件。你能读到它，说明 SMTP 配置可用。",
			Paragraphs: []string{"正式的通知邮件也是这个样子：先说结论，再列要点，最后落款。"},
		}),
	}
}

func Find(key string) (Sample, bool) {
	for _, sample := range Catalogue() {
		if sample.Key == key {
			return sample, true
		}
	}
	return Sample{}, false
}
