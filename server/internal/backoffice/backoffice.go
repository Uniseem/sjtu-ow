package backoffice

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type BackupStatusReader func(context.Context, time.Time) ([]string, error)

type Service struct {
	d               *db.DB
	registry        *api.Registry
	backupStatus    BackupStatusReader
	testEnvironment bool
}

func NewService(d *db.DB, registry *api.Registry) *Service         { return &Service{d: d, registry: registry} }
func (s *Service) WithTestEnvironment(on bool) *Service            { s.testEnvironment = on; return s }
func (s *Service) SetBackupStatusReader(reader BackupStatusReader) { s.backupStatus = reader }
func (s *Service) Home(ctx *app.Ctx) (HomeOut, error)              { return s.home(ctx, struct{}{}) }

type Module struct{ svc *Service }

func NewModule(svc *Service) *Module { return &Module{svc: svc} }

type (
	NavigationTab struct {
		Key   string          `json:"key"`
		Label string          `json:"label"`
		URL   string          `json:"url"`
		Count int             `json:"count"`
		Tabs  []NavigationTab `json:"tabs"`
	}
	NavigationSection struct {
		Key   string          `json:"key"`
		Label string          `json:"label"`
		URL   string          `json:"url"`
		Tabs  []NavigationTab `json:"tabs"`
	}
	NavigationOut struct {
		Sections []NavigationSection `json:"sections"`
	}
	HomeAction struct {
		Label   string `json:"label"`
		URL     string `json:"url"`
		Primary bool   `json:"primary"`
	}
	TodoRow struct {
		Text  string `json:"text"`
		Count int    `json:"count"`
		URL   string `json:"url,omitempty"`
	}
	MyArticle struct {
		ID     int64  `json:"id"`
		Title  string `json:"title"`
		Status string `json:"status"`
	}
	SetupCheck struct {
		Label  string `json:"label"`
		Detail string `json:"detail"`
		URL    string `json:"url,omitempty"`
	}
	SetupOut struct {
		Required []SetupCheck `json:"required"`
		Optional []SetupCheck `json:"optional"`
		Done     []SetupCheck `json:"done"`
	}
	HomeOut struct {
		Nickname  string       `json:"nickname"`
		Roles     []string     `json:"roles"`
		HasDuties bool         `json:"has_duties"`
		Actions   []HomeAction `json:"actions"`
		Todo      []TodoRow    `json:"todo"`
		Articles  []MyArticle  `json:"articles"`
		Setup     *SetupOut    `json:"setup"`
	}
	IDIn struct {
		ID api.ID `path:"id"`
	}
	RuleIDIn struct {
		ID   api.ID `path:"id"`
		Rule api.ID `path:"rule"`
	}
	UserChanges struct {
		Nickname *string `json:"nickname,omitempty"`
		IsSJTU   *bool   `json:"is_sjtu,omitempty"`
	}
	PatchUserIn struct {
		ID          api.ID      `path:"id"`
		BaseVersion int64       `json:"base_version"`
		Changes     UserChanges `json:"changes"`
	}
	SaveOut struct {
		Values  map[string]any      `json:"values,omitempty"`
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		SavedAt string              `json:"saved_at"`
	}
	FeatureChoice struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	}
	FeatureRule struct {
		ID      int64  `json:"id"`
		Feature string `json:"feature"`
		Allowed bool   `json:"allowed"`
		Note    string `json:"note"`
	}
	UserRulesOut struct {
		Rules    []FeatureRule   `json:"rules"`
		Features []FeatureChoice `json:"features"`
	}
	AddUserRuleIn struct {
		ID      api.ID `path:"id"`
		Feature string `json:"feature"`
		Allowed bool   `json:"allowed"`
		Note    string `json:"note"`
	}
)

var navDefinitions = []struct {
	sec, secLabel, tab, label, url string
	aliases                        []string
}{
	{"home", "首页", "home", "首页", "/admin/", []string{"home/todo"}},
	{"content", "内容", "articles", "文章", "/admin/articles/", []string{"articles/list", "articles/edit", "articles/new"}},
	{"content", "内容", "categories", "分类", "/admin/categories/", []string{"articles/categories", "categories/list"}},
	{"content", "内容", "pages", "网站页面", "/admin/pages/", []string{"pages/list", "content/pages", "articles/home-pins"}},
	{"content", "内容", "images", "图片", "/admin/images/", []string{"images/list", "images/upload"}},
	{"activities", "活动", "tournaments", "活动", "/admin/tournaments/", []string{"tournaments/list", "tournaments/edit", "tournaments/new", "tournaments/board"}},
	{"members", "成员", "users", "用户与权限", "/admin/users/", []string{"users/list", "users/edit", "users/roles"}},
	{"members", "成员", "groups", "成员分组", "/admin/member-groups/", []string{"member-groups/list", "members/groups"}},
	{"review", "审核", "moderation", "内容", "/admin/moderation/", []string{"moderation/list", "moderation/detail"}},
	{"review", "审核", "avatars", "头像", "/admin/avatars/", []string{"users/avatars", "avatars/list"}},
	{"review", "审核", "comments", "评论", "/admin/comments/", []string{"comments/list", "comments/edit"}},
	{"data", "数据", "activity", "活动数据", "/admin/activity/", []string{"activity/list", "data/activity"}},
	{"settings", "设置", "site", "全站设置", "/admin/settings/", []string{"settings/site"}},
	{"settings", "设置", "fonts", "字体库", "/admin/settings/fonts/", []string{"settings/fonts"}},
	{"settings", "设置", "typography", "排版设置", "/admin/settings/typography/", []string{"settings/typography"}},
	{"settings", "设置", "log", "操作记录", "/admin/log/", []string{"audit/list", "settings/log"}},
	{"manual", "手册", "manual", "手册", "/admin/manual/", []string{"manual/index", "manual/list"}},
}

func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/admin/navigation", api.Cap(accounts.CapAdminEnter), m.navigation, api.Nav("home", "navigation"))
	users, roles := api.Nav("members", "users"), api.Nav("members", "roles")
	api.Get(r, "/api/admin/users/search", api.Superuser, m.svc.searchUsers, users)
	api.Get(r, "/api/admin/home", api.Cap(accounts.CapAdminEnter), m.svc.home, api.Nav("home", "home"))
	api.Patch(r, "/api/admin/users/{id}", api.Superuser, m.svc.patchUser, users, api.NoLimit("后台超管逐字段自动保存，乐观版本保护"))
	api.Get(r, "/api/admin/users/{id}/feature-rules", api.Superuser, m.svc.userRules, users)
	api.Post(r, "/api/admin/users/{id}/feature-rules", api.Superuser, m.svc.addUserRule, users, api.NoLimit("超管单条功能规则，唯一约束保护"))
	api.Delete(r, "/api/admin/users/{id}/feature-rules/{rule}", api.Superuser, m.svc.deleteUserRule, users, api.NoLimit("超管删除本人指定的单条规则"))
	api.Get(r, "/api/admin/roles", api.Superuser, m.svc.roles, roles)
	api.Post(r, "/api/admin/roles/{id}/restrictions", api.Superuser, m.svc.addRestriction, roles, api.NoLimit("超管单角色单功能唯一限制"))
	api.Delete(r, "/api/admin/roles/{id}/restrictions/{rule}", api.Superuser, m.svc.deleteRestriction, roles, api.NoLimit("超管删除指定角色的单功能限制"))
}

func (m *Module) navigation(ctx *app.Ctx, _ struct{}) (NavigationOut, error) {
	out := NavigationOut{Sections: []NavigationSection{}}
	for _, def := range navDefinitions {
		allowed := def.sec == "home"
		for _, rt := range m.svc.registry.Routes() {
			if strings.HasPrefix(rt.Pattern, "/api/admin/") && (rt.Nav == def.sec+"/"+def.tab || slices.Contains(def.aliases, rt.Nav)) && rt.Allowed(ctx.Viewer) {
				allowed = true
				break
			}
		}
		if !allowed {
			continue
		}
		pos := slices.IndexFunc(out.Sections, func(s NavigationSection) bool { return s.Key == def.sec })
		if pos == -1 {
			out.Sections = append(out.Sections, NavigationSection{Key: def.sec, Label: def.secLabel, URL: def.url, Tabs: []NavigationTab{}})
			pos = len(out.Sections) - 1
		}
		tab := NavigationTab{Key: def.tab, Label: def.label, URL: def.url, Tabs: []NavigationTab{}}
		if def.tab == "users" {
			tab.Tabs = []NavigationTab{{Key: "users", Label: "用户", URL: "/admin/users/", Tabs: []NavigationTab{}}, {Key: "roles", Label: "角色", URL: "/admin/roles/", Tabs: []NavigationTab{}}}
		}
		out.Sections[pos].Tabs = append(out.Sections[pos].Tabs, tab)
	}
	return out, nil
}

func require(ctx *app.Ctx, cap app.Cap, superuser bool) error {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.ID <= 0 || ctx.Viewer.Disabled {
		return api.Unauthorized("要先登录")
	}
	if (superuser && !ctx.Viewer.Superuser) || (!superuser && !ctx.Viewer.HasCap(cap)) {
		return api.Forbidden()
	}
	return nil
}

func addTodo(out *HomeOut, count int, text, url string) {
	if count > 0 {
		out.Todo = append(out.Todo, TodoRow{Text: text, URL: url, Count: count})
	}
}

func (s *Service) home(ctx *app.Ctx, _ struct{}) (HomeOut, error) {
	out := HomeOut{Actions: []HomeAction{}, Todo: []TodoRow{}, Articles: []MyArticle{}, Roles: []string{}}
	if err := require(ctx, accounts.CapAdminEnter, false); err != nil {
		return out, err
	}
	v := ctx.Viewer
	out.Nickname, out.Roles = v.Nickname, sortedRoles(v)
	out.HasDuties = v.Superuser || v.HasCap(accounts.CapTournamentsManage) || v.HasCap(accounts.CapModerationReview)
	if v.CanUse(accounts.FeatureArticleSubmit) {
		out.Actions = append(out.Actions, HomeAction{Label: "写文章", URL: "/admin/articles/new/", Primary: true})
	}
	if v.HasCap(accounts.CapTournamentsManage) {
		out.Actions = append(out.Actions, HomeAction{Label: "新建活动", URL: "/admin/tournaments/new/", Primary: len(out.Actions) == 0})
	}
	out.Actions = append(out.Actions, HomeAction{Label: "打开网站", URL: "/"})

	q, now := s.d.ReadPool(), ctx.Now().UTC()
	var letters int
	if err := q.QueryRowContext(ctx.Context, `SELECT COUNT(DISTINCT batch) FROM held_letters WHERE actor_id=? AND state='waiting' AND created_at>=?`, v.ID, db.FormatUTC(now.Add(-7*24*time.Hour))).Scan(&letters); err != nil {
		return out, err
	}
	if letters > 0 {
		out.HasDuties = true
		addTodo(&out, letters, fmt.Sprintf("有 %d 件事的信还没决定发不发", letters), "/admin/letters/")
	}
	if v.HasCap(accounts.CapTournamentsManage) {
		titles, err := db.QueryAll(ctx.Context, q, func(r db.Scanner) (string, error) {
			var t string
			return t, r.Scan(&t)
		}, `SELECT title FROM tournaments WHERE status='published' AND starts_at<? ORDER BY starts_at, id`, db.FormatUTC(now.Add(-3*24*time.Hour)))
		if err != nil {
			return out, err
		}
		for _, t := range titles {
			addTodo(&out, 1, fmt.Sprintf("「%s」开始已经 3 天以上，结束了的话在活动列表的「更多」里标记已结束", t), "/admin/tournaments/")
		}
	}
	if v.Superuser {
		var hb string
		err := q.QueryRowContext(ctx.Context, `SELECT heartbeat_at FROM worker_status WHERE id=1`).Scan(&hb)
		if err != nil && err != sql.ErrNoRows {
			return out, err
		}
		if stamp, pErr := db.ParseUTC(hb); err != nil || pErr != nil || now.Sub(stamp) > 120*time.Second || stamp.After(now.Add(30*time.Second)) {
			addTodo(&out, 1, "后台任务（worker）没在运行：心跳缺失。邮件、提醒、静态页都停了，到服务器上看 worker 容器", "/healthz")
		}
		var failures int
		if err := q.QueryRowContext(ctx.Context, `SELECT COUNT(*) FROM jobs WHERE kind='mail.letter' AND status='failed' AND finished_at>=?`, db.FormatUTC(now.Add(-7*24*time.Hour))).Scan(&failures); err != nil {
			return out, err
		}
		addTodo(&out, failures, fmt.Sprintf("最近 7 天有 %d 封邮件重试后仍没发出去，检查全站设置里的 SMTP，先发一封测试邮件", failures), "/admin/settings/site/")
		if s.backupStatus != nil {
			if probs, err := s.backupStatus(ctx.Context, now); err != nil {
				addTodo(&out, 1, "备份状态暂时无法读取，请检查本站备份目录。", "")
			} else {
				for _, p := range probs {
					if strings.TrimSpace(p) != "" {
						addTodo(&out, 1, p, "")
					}
				}
			}
		}
		setup, err := s.siteSetup(ctx.Context, q)
		if err != nil {
			return out, err
		}
		out.Setup = &setup
	}
	var err error
	out.Articles, err = db.QueryAll(ctx.Context, q, func(r db.Scanner) (MyArticle, error) {
		var a MyArticle
		var live, changed bool
		var goLive sql.NullString
		err := r.Scan(&a.ID, &a.Title, &live, &goLive, &changed)
		a.Status = "draft"
		if live {
			a.Status = "published"
			if changed {
				a.Status = "已发布·有改动"
			}
		} else if t := db.NullTime(goLive); t != nil && t.After(now) {
			a.Status = "scheduled"
		}
		return a, err
	}, `SELECT p.id, COALESCE(json_extract(r.content, '$.title'), p.title), p.live, p.go_live_at, p.has_unpublished_changes FROM pages p LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.kind='article' AND p.owner_id=? ORDER BY p.updated_at DESC, p.id DESC LIMIT 5`, v.ID)
	return out, err
}

func (s *Service) siteSetup(ctx context.Context, q db.DBTX) (SetupOut, error) {
	out := SetupOut{Required: []SetupCheck{}, Optional: []SetupCheck{}, Done: []SetupCheck{}}
	add := func(c SetupCheck, req, done bool) {
		switch {
		case done:
			out.Done = append(out.Done, c)
		case req:
			out.Required = append(out.Required, c)
		default:
			out.Optional = append(out.Optional, c)
		}
	}
	var host, addr, desc, grp, founded string
	var hero sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT smtp_host, from_address, site_description, qq_group_url, founded_on, hero_image_id FROM site_settings WHERE id=1`).Scan(&host, &addr, &desc, &grp, &founded, &hero); err != nil {
		return out, err
	}
	mailDone := strings.TrimSpace(host) != "" && strings.TrimSpace(addr) != ""
	mailDet := "还没配置。注册要验证邮箱，没有邮件就没有人能注册、找回密码。在全站设置里填 SMTP 服务器和发件地址，再点「发送测试邮件」。"
	if mailDone {
		mailDet = "已配置。改过之后在全站设置里点「发送测试邮件」确认能发出去。"
	}
	add(SetupCheck{Label: "邮件（SMTP）", Detail: mailDet, URL: "/admin/settings/site/"}, true, mailDone)

	for _, lg := range []struct{ slug, title string }{{"terms", "用户协议"}, {"privacy", "隐私政策"}} {
		var id int64
		var body string
		err := q.QueryRowContext(ctx, `SELECT p.id, sp.body_md FROM pages p JOIN site_pages sp ON sp.page_id=p.id WHERE p.kind='site_page' AND p.slug=?`, lg.slug).Scan(&id, &body)
		if err != nil && err != sql.ErrNoRows {
			return out, err
		}
		cnt := strings.Count(body, "【")
		done, det, href := err == nil && strings.TrimSpace(body) != "" && cnt == 0, "已填写。", "/admin/pages/"
		switch {
		case err == sql.ErrNoRows:
			det = "页面不存在，先初始化网站页面。"
		case strings.TrimSpace(body) == "":
			det = "还没有正文，请在网站页面里填写。"
		case cnt > 0:
			det = fmt.Sprintf("正文里还有 %d 处【】要社团填写（运营方、联系方式、生效日期等）。", cnt)
		}
		if id > 0 {
			href = fmt.Sprintf("/admin/pages/%d/", id)
		}
		add(SetupCheck{Label: lg.title, Detail: det, URL: href}, true, done)
	}

	var editors, covers, avatars int
	if err := q.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(DISTINCT ur.user_id) FROM user_roles ur JOIN users u ON u.id=ur.user_id WHERE ur.role=? AND u.is_active=1),
		(SELECT COUNT(*) FROM images i JOIN image_collections c ON c.id=i.collection_id WHERE c.key='default_cover'),
		(SELECT COUNT(*) FROM images i JOIN image_collections c ON c.id=i.collection_id WHERE c.key='default_avatar')`, accounts.RoleContentEditor).Scan(&editors, &covers, &avatars); err != nil {
		return out, err
	}
	edDet := "已有人负责。"
	if editors == 0 {
		edDet = "还没有人在「内容编辑」组。在「成员 → 用户与权限」里给社团干部勾上这个角色（活动管理员同理）。"
	}
	add(SetupCheck{Label: "内容编辑", Detail: edDet, URL: "/admin/users/"}, false, editors > 0)

	var aboutID int64
	var aboutBody string
	aErr := q.QueryRowContext(ctx, `SELECT p.id, sp.body_md FROM pages p JOIN site_pages sp ON sp.page_id=p.id WHERE p.kind='site_page' AND p.slug='about'`).Scan(&aboutID, &aboutBody)
	if aErr != nil && aErr != sql.ErrNoRows {
		return out, aErr
	}
	aboutURL, aboutDone, aboutDet := "", aErr == nil && strings.TrimSpace(aboutBody) != "", "已填写。"
	if aboutID > 0 {
		aboutURL = fmt.Sprintf("/admin/pages/%d/", aboutID)
	}
	if !aboutDone {
		aboutDet = "还是空的。页脚每页都链到它，写几句社团介绍和联系方式。"
	}
	add(SetupCheck{Label: "关于我们", Detail: aboutDet, URL: aboutURL}, false, aboutDone)

	var missing []string
	for _, it := range []struct{ l, v string }{{"站点简介", desc}, {"QQ 群链接", grp}, {"成立日期", founded}} {
		if strings.TrimSpace(it.v) == "" {
			missing = append(missing, it.l)
		}
	}
	if !hero.Valid {
		missing = append(missing, "首屏图片")
	}
	homeDet := "已填写。"
	if len(missing) > 0 {
		homeDet = "还没填：" + strings.Join(missing, "、") + "。站点简介用在搜索结果和链接预览里，QQ 群链接是首页的「加入」按钮。"
	}
	add(SetupCheck{Label: "首页和分享信息", Detail: homeDet, URL: "/admin/settings/site/"}, false, len(missing) == 0)

	var picMiss []string
	if covers == 0 {
		picMiss = append(picMiss, "默认封面")
	}
	if avatars == 0 {
		picMiss = append(picMiss, "默认头像")
	}
	picDet := "图库里有图。"
	if len(picMiss) > 0 {
		picDet = "「" + strings.Join(picMiss, "」「") + "」图库是空的，没有封面、头像的地方会显示占位图。"
	}
	add(SetupCheck{Label: "默认封面和默认头像", Detail: picDet, URL: "/admin/images/"}, false, len(picMiss) == 0)

	banDet := "已关闭。"
	if s.testEnvironment {
		banDet = "页面顶部有「测试环境」横幅、禁止搜索引擎收录。正式上线前去掉 .env 里的 TEST_ENVIRONMENT 并重启。"
	}
	add(SetupCheck{Label: "测试环境标记", Detail: banDet}, false, !s.testEnvironment)
	return out, nil
}

func (s *Service) patchUser(ctx *app.Ctx, in PatchUserIn) (SaveOut, error) {
	out := SaveOut{Saved: []string{}, Fields: map[string][]string{}, Values: map[string]any{}}
	if err := require(ctx, "", true); err != nil {
		return out, err
	}
	if in.BaseVersion < 1 {
		return out, api.InvalidFields(map[string][]string{"base_version": {"请先重新加载资料。"}})
	}
	now := ctx.Now().UTC()
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var ver int64
		var nick string
		var sjtu int
		if err := tx.QueryRowContext(txCtx, `SELECT version, nickname, is_sjtu FROM users WHERE id=?`, int64(in.ID)).Scan(&ver, &nick, &sjtu); err != nil {
			if err == sql.ErrNoRows {
				return api.NotFound("用户不存在")
			}
			return err
		}
		out.Version = ver
		if in.BaseVersion != ver {
			return api.Stale(map[string]any{"version": ver, "values": map[string]any{"nickname": nick, "is_sjtu": sjtu == 1}})
		}
		changed := false
		if in.Changes.Nickname != nil {
			next := strings.TrimSpace(*in.Changes.Nickname)
			if err := accounts.ValidateNickname(next); err != nil {
				out.Fields["nickname"] = []string{err.Error()}
			} else {
				changed, nick, out.Saved, out.Values["nickname"] = changed || next != nick, next, append(out.Saved, "nickname"), next
			}
		}
		if in.Changes.IsSJTU != nil {
			next := db.BoolInt(*in.Changes.IsSJTU)
			changed, sjtu, out.Saved, out.Values["is_sjtu"] = changed || sjtu != next, next, append(out.Saved, "is_sjtu"), next == 1
		}
		if changed {
			if _, err := tx.ExecContext(txCtx, `UPDATE users SET nickname=?, is_sjtu=?, version=version+1, updated_at=? WHERE id=? AND version=?`, nick, sjtu, db.FormatUTC(now), int64(in.ID), ver); err != nil {
				return err
			}
			out.Version++
			return audit.Record(txCtx, tx, ctx.Viewer.ID, "user.update", "user", int64(in.ID), map[string]any{"saved": out.Saved}, now)
		}
		return nil
	})
	out.SavedAt = db.FormatUTC(now)
	return out, err
}

var features = []FeatureChoice{
	{"tournament_register", "报名活动"},
	{"article_submit", "投稿"},
	{"article_comment", "评论文章"},
	{"avatar_upload", "上传头像"},
}

func featureID(name string) int64 {
	for i, c := range features {
		if c.Key == name {
			return int64(i + 1)
		}
	}
	return 0
}
func featureName(id int64) string {
	if id < 1 || id > int64(len(features)) {
		return ""
	}
	return features[id-1].Key
}

func requireUser(ctx context.Context, q db.DBTX, id int64) error {
	var cnt int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id=?`, id).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		return api.NotFound("用户不存在")
	}
	return nil
}

func validateFeatureNote(feature, note string) (string, error) {
	if featureID(feature) == 0 {
		return "", api.InvalidFields(map[string][]string{"feature": {"请选择有效功能。"}})
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 200 {
		return "", api.InvalidFields(map[string][]string{"note": {"说明不能超过200字。"}})
	}
	return note, nil
}

func readUserRules(ctx context.Context, q db.DBTX, id int64) (UserRulesOut, error) {
	out := UserRulesOut{Rules: []FeatureRule{}, Features: append([]FeatureChoice{}, features...)}
	if err := requireUser(ctx, q, id); err != nil {
		return out, err
	}
	rules, err := db.QueryAll(ctx, q, func(r db.Scanner) (FeatureRule, error) {
		var rule FeatureRule
		var denied int
		err := r.Scan(&rule.Feature, &denied, &rule.Note)
		rule.ID, rule.Allowed = featureID(rule.Feature), denied == 0
		return rule, err
	}, `SELECT feature, denied, note FROM feature_user_rules WHERE user_id=? ORDER BY feature`, id)
	for _, r := range rules {
		if r.ID > 0 {
			out.Rules = append(out.Rules, r)
		}
	}
	return out, err
}

func (s *Service) userRules(ctx *app.Ctx, in IDIn) (UserRulesOut, error) {
	if err := require(ctx, "", true); err != nil {
		return UserRulesOut{}, err
	}
	return readUserRules(ctx.Context, s.d.ReadPool(), int64(in.ID))
}

func (s *Service) addUserRule(ctx *app.Ctx, in AddUserRuleIn) (UserRulesOut, error) {
	if err := require(ctx, "", true); err != nil {
		return UserRulesOut{}, err
	}
	note, err := validateFeatureNote(in.Feature, in.Note)
	if err != nil {
		return UserRulesOut{}, err
	}
	now := ctx.Now().UTC()
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := requireUser(txCtx, tx, int64(in.ID)); err != nil {
			return err
		}
		var cnt int
		if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM feature_user_rules WHERE user_id=? AND feature=?`, int64(in.ID), in.Feature).Scan(&cnt); err != nil {
			return err
		}
		if cnt > 0 {
			return api.InvalidFields(map[string][]string{"feature": {"这项功能已有单独规则，请先删除原规则。"}})
		}
		if _, err := tx.ExecContext(txCtx, `INSERT INTO feature_user_rules (user_id, feature, denied, note, created_at) VALUES (?, ?, ?, ?, ?)`, int64(in.ID), in.Feature, db.BoolInt(!in.Allowed), note, db.FormatUTC(now)); err != nil {
			return err
		}
		return audit.Record(txCtx, tx, ctx.Viewer.ID, "feature_rule.add", "user", int64(in.ID), map[string]any{"feature": in.Feature, "allowed": in.Allowed, "note": note}, now)
	}); err != nil {
		return UserRulesOut{}, err
	}
	return readUserRules(ctx.Context, s.d.ReadPool(), int64(in.ID))
}

func (s *Service) deleteUserRule(ctx *app.Ctx, in RuleIDIn) (UserRulesOut, error) {
	if err := require(ctx, "", true); err != nil {
		return UserRulesOut{}, err
	}
	feature := featureName(int64(in.Rule))
	if feature == "" {
		return UserRulesOut{}, api.NotFound("规则不存在")
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := requireUser(txCtx, tx, int64(in.ID)); err != nil {
			return err
		}
		res, err := tx.ExecContext(txCtx, `DELETE FROM feature_user_rules WHERE user_id=? AND feature=?`, int64(in.ID), feature)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return api.NotFound("规则不存在")
		}
		return audit.Record(txCtx, tx, ctx.Viewer.ID, "feature_rule.delete", "user", int64(in.ID), map[string]any{"feature": feature}, ctx.Now().UTC())
	}); err != nil {
		return UserRulesOut{}, err
	}
	return readUserRules(ctx.Context, s.d.ReadPool(), int64(in.ID))
}
