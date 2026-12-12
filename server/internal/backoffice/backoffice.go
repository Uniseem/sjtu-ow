package backoffice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	stdmail "net/mail"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/crypto"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
)

type BackupStatusReader func(context.Context, time.Time) ([]string, error)

type (
	Service struct {
		d                 *db.DB
		registry          *api.Registry
		backupStatus      BackupStatusReader
		siteURL, fieldKey string
		testEnvironment   bool
	}
	Module struct {
		svc     *Service
		resolve api.ViewerResolver
		samples []MailSample
		byKey   map[string]MailSample
	}
	IDIn          = api.IDIn
	PatchUserIn   = api.PatchFor[UserChanges]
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
	RuleIDIn struct {
		ID   api.ID `path:"id"`
		Rule api.ID `path:"rule"`
	}
	UserChanges struct {
		Nickname *string `json:"nickname,omitempty"`
		IsSJTU   *bool   `json:"is_sjtu,omitempty"`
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
	RoleGroup struct {
		ID           int64         `json:"id"`
		Name         string        `json:"name"`
		Label        string        `json:"label"`
		Summary      string        `json:"summary"`
		People       int           `json:"people"`
		Assignable   bool          `json:"assignable"`
		Restrictions []FeatureRule `json:"restrictions"`
	}
	RolesOut struct {
		Groups   []RoleGroup     `json:"groups"`
		Features []FeatureChoice `json:"features"`
	}
	AddRestrictionIn struct {
		ID      api.ID `path:"id"`
		Feature string `json:"feature"`
		Note    string `json:"note"`
	}
	UserSearchIn struct {
		Sort   string `query:"sort"`
		Query  string `query:"q"`
		Role   string `query:"role"`
		Active string `query:"active"`
		SJTU   string `query:"sjtu"`
		Page   int    `query:"page"`
	}
	UserRow struct {
		ID            int64    `json:"id"`
		Email         string   `json:"email"`
		Nickname      string   `json:"nickname"`
		IsSJTU        bool     `json:"is_sjtu"`
		IsActive      bool     `json:"is_active"`
		IsSuperuser   bool     `json:"is_superuser"`
		EmailVerified bool     `json:"email_verified"`
		CreatedAt     string   `json:"created_at"`
		Roles         []string `json:"roles"`
	}
	UserSearchOut struct {
		Users    []UserRow   `json:"users"`
		Total    int         `json:"total"`
		Page     int         `json:"page"`
		PageSize int         `json:"page_size"`
		Roles    []RoleGroup `json:"roles"`
	}
)

const contributorWhere = `u.is_active=1 AND u.email_verified_at IS NOT NULL AND (u.is_superuser=1 OR EXISTS (SELECT 1 FROM feature_user_rules ur WHERE ur.user_id=u.id AND ur.feature='article_submit' AND ur.denied=0) OR (NOT EXISTS (SELECT 1 FROM feature_user_rules ur WHERE ur.user_id=u.id AND ur.feature='article_submit') AND NOT EXISTS (SELECT 1 FROM feature_role_restrictions rr WHERE rr.feature='article_submit' AND (rr.role='contributor' OR rr.role=CASE WHEN u.is_sjtu=1 THEN 'sjtu_user' ELSE 'external_user' END OR EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id=u.id AND ur.role=rr.role)))))`

var (
	features      = []FeatureChoice{{"tournament_register", "报名活动"}, {"article_submit", "投稿"}, {"article_comment", "评论文章"}, {"avatar_upload", "上传头像"}}
	standardRoles = []RoleGroup{
		{ID: 1, Name: accounts.RoleContentEditor, Label: "内容编辑", Summary: "改和发布所有文章、撤下别人的文章，改网站页面、文章分类、成员分组，查看和处理内容审核记录、撤下头像、隐藏评论。", Assignable: true},
		{ID: 2, Name: accounts.RoleCertifiedAuthor, Label: "认证作者", Summary: "写文章直接发布，能设文章网址、搜索描述和定时上线下线。", Assignable: true},
		{ID: 3, Name: accounts.RoleTournamentAdmin, Label: "活动管理员", Summary: "创建和管理活动、查看报名名单，能看报名者的联系方式。", Assignable: true},
		{ID: 5, Name: accounts.RoleContributor, Label: "投稿者", Summary: "验证过邮箱的成员都在这一组，由系统维护：能进后台写文章、发布和撤下自己的文章、上传投稿图片。", Assignable: false},
		{ID: 6, Name: accounts.RoleSJTU, Label: "交大用户", Summary: "按「是否来自交大」自动分组，本身没有后台权限，用来按组关功能。", Assignable: false},
		{ID: 7, Name: accounts.RoleExternal, Label: "校外用户", Summary: "按「是否来自交大」自动分组，本身没有后台权限，用来按组关功能。", Assignable: false},
	}
	navDefinitions = []struct {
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
)

func NewService(d *db.DB, registry *api.Registry) *Service { return &Service{d: d, registry: registry} }
func NewModule(svc *Service) *Module {
	samples := MailCatalogue()
	byKey := make(map[string]MailSample, len(samples))
	for _, s := range samples {
		byKey[s.Key] = s
	}
	return &Module{svc: svc, samples: samples, byKey: byKey}
}
func (m *Module) SetViewerResolver(r api.ViewerResolver)           { m.resolve = r }
func (s *Service) WithSiteURL(u string) *Service                   { s.siteURL = strings.TrimRight(u, "/"); return s }
func (s *Service) WithFieldKey(k string) *Service                  { s.fieldKey = k; return s }
func (s *Service) WithTestEnvironment(on bool) *Service            { s.testEnvironment = on; return s }
func (s *Service) SetBackupStatusReader(reader BackupStatusReader) { s.backupStatus = reader }
func (s *Service) Home(ctx *app.Ctx) (HomeOut, error)              { return s.home(ctx, struct{}{}) }
func (m *Module) Routes(r *api.Registry) {
	users, roles := api.Nav("members", "users"), api.Nav("members", "roles")
	api.Get(r, "/api/admin/navigation", api.Cap(accounts.CapAdminEnter), m.navigation, api.Nav("home", "navigation"))
	api.Get(r, "/api/admin/users/search", api.Superuser, m.svc.searchUsers, users)
	api.Get(r, "/api/admin/home", api.Cap(accounts.CapAdminEnter), m.svc.home, api.Nav("home", "home"))
	api.Patch(r, "/api/admin/users/{id}", api.Superuser, m.svc.patchUser, users, api.NoLimit("后台超管逐字段自动保存，乐观版本保护"))
	api.Get(r, "/api/admin/users/{id}/feature-rules", api.Superuser, m.svc.userRules, users)
	api.Post(r, "/api/admin/users/{id}/feature-rules", api.Superuser, m.svc.addUserRule, users, api.NoLimit("超管单条功能规则，唯一约束保护"))
	api.Delete(r, "/api/admin/users/{id}/feature-rules/{rule}", api.Superuser, m.svc.deleteUserRule, users, api.NoLimit("超管删除本人指定的单条规则"))
	api.Get(r, "/api/admin/roles", api.Superuser, m.svc.roles, roles)
	api.Post(r, "/api/admin/roles/{id}/restrictions", api.Superuser, m.svc.addRestriction, roles, api.NoLimit("超管单角色单功能唯一限制"))
	api.Delete(r, "/api/admin/roles/{id}/restrictions/{rule}", api.Superuser, m.svc.deleteRestriction, roles, api.NoLimit("超管删除指定角色的单功能限制"))
	m.registerExtras(r)
}
func (m *Module) navigation(ctx *app.Ctx, _ struct{}) (NavigationOut, error) {
	out := NavigationOut{Sections: []NavigationSection{}}
	for _, def := range navDefinitions {
		if def.sec != "home" && !slices.ContainsFunc(m.svc.registry.Routes(), func(rt *api.Route) bool {
			return strings.HasPrefix(rt.Pattern, "/api/admin/") && (rt.Nav == def.sec+"/"+def.tab || slices.Contains(def.aliases, rt.Nav)) && rt.Allowed(ctx.Viewer)
		}) {
			continue
		}
		pos := slices.IndexFunc(out.Sections, func(s NavigationSection) bool { return s.Key == def.sec })
		if pos == -1 {
			out.Sections, pos = append(out.Sections, NavigationSection{Key: def.sec, Label: def.secLabel, URL: def.url, Tabs: []NavigationTab{}}), len(out.Sections)
		}
		tab := NavigationTab{Key: def.tab, Label: def.label, URL: def.url, Tabs: []NavigationTab{}}
		if def.tab == "users" {
			tab.Tabs = []NavigationTab{{Key: "users", Label: "用户", URL: "/admin/users/", Tabs: []NavigationTab{}}, {Key: "roles", Label: "角色", URL: "/admin/roles/", Tabs: []NavigationTab{}}}
		}
		out.Sections[pos].Tabs = append(out.Sections[pos].Tabs, tab)
	}
	return out, nil
}
func addTodo(out *HomeOut, count int, text, url string) {
	if count > 0 {
		out.Todo = append(out.Todo, TodoRow{Text: text, URL: url, Count: count})
	}
}
func (s *Service) home(ctx *app.Ctx, _ struct{}) (HomeOut, error) {
	out := HomeOut{Actions: []HomeAction{}, Todo: []TodoRow{}, Articles: []MyArticle{}, Roles: []string{}}
	v, err := api.RequireCap(ctx, accounts.CapAdminEnter)
	if err != nil {
		return out, err
	}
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
	db.Assign(&err, &letters, func() (int, error) {
		return db.Count(ctx.Context, q, `SELECT COUNT(DISTINCT batch) FROM held_letters WHERE actor_id=? AND state='waiting' AND created_at>=?`, v.ID, db.FormatUTC(now.Add(-7*24*time.Hour)))
	})
	if letters > 0 {
		out.HasDuties = true
		addTodo(&out, letters, fmt.Sprintf("有 %d 件事的信还没决定发不发", letters), "/admin/letters/")
	}
	if v.HasCap(accounts.CapTournamentsManage) {
		var titles []string
		db.Assign(&err, &titles, func() ([]string, error) {
			return db.QueryCol[string](ctx.Context, q, `SELECT title FROM tournaments WHERE status='published' AND starts_at<? ORDER BY starts_at, id`, db.FormatUTC(now.Add(-3*24*time.Hour)))
		})
		for _, t := range titles {
			addTodo(&out, 1, fmt.Sprintf("「%s」开始已经 3 天以上，结束了的话在活动列表的「更多」里标记已结束", t), "/admin/tournaments/")
		}
	}
	if err == nil && v.Superuser {
		var hb string
		if qerr := q.QueryRowContext(ctx.Context, `SELECT heartbeat_at FROM worker_status WHERE id=1`).Scan(&hb); qerr != nil && qerr != sql.ErrNoRows {
			return out, qerr
		} else if stamp, pErr := db.ParseUTC(hb); qerr != nil || pErr != nil || now.Sub(stamp) > 120*time.Second || stamp.After(now.Add(30*time.Second)) {
			addTodo(&out, 1, "后台任务（worker）没在运行：心跳缺失。邮件、提醒、静态页都停了，到服务器上看 worker 容器", "/healthz")
		}
		var failures int
		db.Assign(&err, &failures, func() (int, error) {
			return db.Count(ctx.Context, q, `SELECT COUNT(*) FROM jobs WHERE kind='mail.letter' AND status='failed' AND finished_at>=?`, db.FormatUTC(now.Add(-7*24*time.Hour)))
		})
		addTodo(&out, failures, fmt.Sprintf("最近 7 天有 %d 封邮件重试后仍没发出去，检查全站设置里的 SMTP，先发一封测试邮件", failures), "/admin/settings/site/")
		if s.backupStatus != nil {
			if probs, berr := s.backupStatus(ctx.Context, now); berr != nil {
				addTodo(&out, 1, "备份状态暂时无法读取，请检查本站备份目录。", "")
			} else {
				for _, p := range probs {
					addTodo(&out, api.If(strings.TrimSpace(p) != "", 1, 0), p, "")
				}
			}
		}
		var setup SetupOut
		db.Assign(&err, &setup, func() (SetupOut, error) { return s.siteSetup(ctx.Context, q) })
		out.Setup = &setup
	}
	db.Assign(&err, &out.Articles, func() ([]MyArticle, error) {
		return db.QueryAll(ctx.Context, q, func(r db.Scanner) (a MyArticle, err error) {
			var live, changed bool
			var goLive sql.NullString
			err = r.Scan(&a.ID, &a.Title, &live, &goLive, &changed)
			t := db.NullTime(goLive)
			a.Status = api.If(live, api.If(changed, "已发布·有改动", "published"), api.If(t != nil && t.After(now), "scheduled", "draft"))
			return a, err
		}, `SELECT p.id, COALESCE(json_extract(r.content, '$.title'), p.title), p.live, p.go_live_at, p.has_unpublished_changes FROM pages p LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.kind='article' AND p.owner_id=? ORDER BY p.updated_at DESC, p.id DESC LIMIT 5`, v.ID)
	})
	return out, err
}
func (s *Service) siteSetup(ctx context.Context, q db.DBTX) (SetupOut, error) {
	out := SetupOut{Required: []SetupCheck{}, Optional: []SetupCheck{}, Done: []SetupCheck{}}
	add := func(c SetupCheck, req, done bool) {
		dst := api.If(done, &out.Done, api.If(req, &out.Required, &out.Optional))
		*dst = append(*dst, c)
	}
	var host, addr, desc, grp, founded string
	var hero sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT smtp_host, from_address, site_description, qq_group_url, founded_on, hero_image_id FROM site_settings WHERE id=1`).Scan(&host, &addr, &desc, &grp, &founded, &hero); err != nil {
		return out, err
	}
	mailDone := strings.TrimSpace(host) != "" && strings.TrimSpace(addr) != ""
	add(SetupCheck{Label: "邮件（SMTP）", URL: "/admin/settings/site/", Detail: api.If(mailDone, "已配置。改过之后在全站设置里点「发送测试邮件」确认能发出去。", "还没配置。注册要验证邮箱，没有邮件就没有人能注册、找回密码。在全站设置里填 SMTP 服务器和发件地址，再点「发送测试邮件」。")}, true, mailDone)
	type pageInfo struct {
		id   int64
		body string
	}
	pages := map[string]pageInfo{}
	if _, err := db.QueryAll(ctx, q, func(r db.Scanner) (slug string, e error) {
		var p pageInfo
		e = r.Scan(&slug, &p.id, &p.body)
		pages[slug] = p
		return
	}, `SELECT p.slug, p.id, sp.body_md FROM pages p JOIN site_pages sp ON sp.page_id=p.id WHERE p.kind='site_page' AND p.slug IN ('terms','privacy','about')`); err != nil {
		return out, err
	}
	for _, lg := range []struct{ slug, title string }{{"terms", "用户协议"}, {"privacy", "隐私政策"}} {
		pg, ok := pages[lg.slug]
		cnt := strings.Count(pg.body, "【")
		done := ok && strings.TrimSpace(pg.body) != "" && cnt == 0
		det := api.If(!ok, "页面不存在，先初始化网站页面。", api.If(strings.TrimSpace(pg.body) == "", "还没有正文，请在网站页面里填写。", api.If(cnt > 0, fmt.Sprintf("正文里还有 %d 处【】要社团填写（运营方、联系方式、生效日期等）。", cnt), "已填写。")))
		add(SetupCheck{Label: lg.title, Detail: det, URL: api.If(pg.id > 0, fmt.Sprintf("/admin/pages/%d/", pg.id), "/admin/pages/")}, true, done)
	}
	var editors, covers, avatars int
	if err := q.QueryRowContext(ctx, `SELECT (SELECT COUNT(DISTINCT ur.user_id) FROM user_roles ur JOIN users u ON u.id=ur.user_id WHERE ur.role=? AND u.is_active=1), (SELECT COUNT(*) FROM images i JOIN image_collections c ON c.id=i.collection_id WHERE c.key='default_cover'), (SELECT COUNT(*) FROM images i JOIN image_collections c ON c.id=i.collection_id WHERE c.key='default_avatar')`, accounts.RoleContentEditor).Scan(&editors, &covers, &avatars); err != nil {
		return out, err
	}
	add(SetupCheck{Label: "内容编辑", URL: "/admin/users/", Detail: api.If(editors > 0, "已有人负责。", "还没有人在「内容编辑」组。在「成员 → 用户与权限」里给社团干部勾上这个角色（活动管理员同理）。")}, false, editors > 0)
	ab, hasAbout := pages["about"]
	aboutDone := hasAbout && strings.TrimSpace(ab.body) != ""
	add(SetupCheck{Label: "关于我们", URL: api.If(ab.id > 0, fmt.Sprintf("/admin/pages/%d/", ab.id), ""), Detail: api.If(aboutDone, "已填写。", "还是空的。页脚每页都链到它，写几句社团介绍和联系方式。")}, false, aboutDone)
	var missing, picMiss []string
	for _, it := range []struct{ l, v string }{{"站点简介", desc}, {"QQ 群链接", grp}, {"成立日期", founded}} {
		if strings.TrimSpace(it.v) == "" {
			missing = append(missing, it.l)
		}
	}
	if !hero.Valid {
		missing = append(missing, "首屏图片")
	}
	add(SetupCheck{Label: "首页和分享信息", URL: "/admin/settings/site/", Detail: api.If(len(missing) == 0, "已填写。", "还没填："+strings.Join(missing, "、")+"。站点简介用在搜索结果和链接预览里，QQ 群链接是首页的「加入」按钮。")}, false, len(missing) == 0)
	for _, it := range []struct {
		l string
		n int
	}{{"默认封面", covers}, {"默认头像", avatars}} {
		if it.n == 0 {
			picMiss = append(picMiss, it.l)
		}
	}
	add(SetupCheck{Label: "默认封面和默认头像", URL: "/admin/images/", Detail: api.If(len(picMiss) == 0, "图库里有图。", "「"+strings.Join(picMiss, "」「")+"」图库是空的，没有封面、头像的地方会显示占位图。")}, false, len(picMiss) == 0)
	add(SetupCheck{Label: "测试环境标记", Detail: api.If(s.testEnvironment, "页面顶部有「测试环境」横幅、禁止搜索引擎收录。正式上线前去掉 .env 里的 TEST_ENVIRONMENT 并重启。", "已关闭。")}, false, !s.testEnvironment)
	return out, nil
}
func (s *Service) patchUser(ctx *app.Ctx, in PatchUserIn) (SaveOut, error) {
	out := SaveOut{Saved: []string{}, Fields: map[string][]string{}, Values: map[string]any{}}
	if _, err := api.RequireSuper(ctx); err != nil || in.BaseVersion < 1 {
		return out, api.ErrOr(err, api.FieldErr("base_version", "请先重新加载资料。"))
	}
	now := ctx.Now().UTC()
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		ver, nick, sjtu := int64(0), "", 0
		if err := api.Found(tx.QueryRowContext(txCtx, `SELECT version, nickname, is_sjtu FROM users WHERE id=?`, int64(in.ID)).Scan(&ver, &nick, &sjtu), "用户不存在"); err != nil {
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
		if !changed {
			return nil
		}
		if err := db.Exec(txCtx, tx, `UPDATE users SET nickname=?, is_sjtu=?, version=version+1, updated_at=? WHERE id=? AND version=?`, nick, sjtu, db.FormatUTC(now), int64(in.ID), ver); err != nil {
			return err
		}
		out.Version++
		return api.Audit(txCtx, tx, ctx.Viewer.ID, "user.update", "user", int64(in.ID), map[string]any{"saved": out.Saved}, now)
	})
	out.SavedAt = db.FormatUTC(now)
	return out, err
}
func featureID(name string) int64 {
	return int64(slices.IndexFunc(features, func(c FeatureChoice) bool { return c.Key == name }) + 1)
}
func featureName(id int64) string {
	return api.If(id >= 1 && id <= int64(len(features)), features[max(0, min(int(id)-1, len(features)-1))].Key, "")
}
func requireUser(ctx context.Context, q db.DBTX, id int64) error {
	cnt, err := db.Count(ctx, q, `SELECT COUNT(*) FROM users WHERE id=?`, id)
	return api.If[error](err == nil && cnt == 0, api.NotFound("用户不存在"), err)
}
func validateFeatureNote(feature, note string) (string, error) {
	note = strings.TrimSpace(note)
	fe := api.FieldErrors{}
	if fe.AddIf(featureID(feature) == 0, "feature", "请选择有效功能。") || fe.AddIf(utf8.RuneCountInString(note) > 200, "note", "说明不能超过200字。") {
		return "", fe.Err()
	}
	return note, nil
}
func readUserRules(ctx context.Context, q db.DBTX, id int64) (UserRulesOut, error) {
	out := UserRulesOut{Rules: []FeatureRule{}, Features: append([]FeatureChoice{}, features...)}
	if err := requireUser(ctx, q, id); err != nil {
		return out, err
	}
	rules, err := db.QueryAll(ctx, q, func(r db.Scanner) (rule FeatureRule, err error) {
		var denied int
		err = r.Scan(&rule.Feature, &denied, &rule.Note)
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
	if _, err := api.RequireSuper(ctx); err != nil {
		return UserRulesOut{}, err
	}
	return readUserRules(ctx.Context, s.d.ReadPool(), int64(in.ID))
}
func (s *Service) addUserRule(ctx *app.Ctx, in AddUserRuleIn) (UserRulesOut, error) {
	_, err := api.RequireSuper(ctx)
	var note string
	db.Assign(&err, &note, func() (string, error) { return validateFeatureNote(in.Feature, in.Note) })
	now := ctx.Now().UTC()
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
			if err := requireUser(txCtx, tx, int64(in.ID)); err != nil {
				return err
			}
			if cnt, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM feature_user_rules WHERE user_id=? AND feature=?`, int64(in.ID), in.Feature); err != nil || cnt > 0 {
				return api.ErrOr(err, api.FieldErr("feature", "这项功能已有单独规则，请先删除原规则。"))
			}
			return errors.Join(db.Exec(txCtx, tx, `INSERT INTO feature_user_rules (user_id, feature, denied, note, created_at) VALUES (?, ?, ?, ?, ?)`, int64(in.ID), in.Feature, db.BoolInt(!in.Allowed), note, db.FormatUTC(now)), api.Audit(txCtx, tx, ctx.Viewer.ID, "feature_rule.add", "user", int64(in.ID), map[string]any{"feature": in.Feature, "allowed": in.Allowed, "note": note}, now))
		})
	})
	if err != nil {
		return UserRulesOut{}, err
	}
	return readUserRules(ctx.Context, s.d.ReadPool(), int64(in.ID))
}
func (s *Service) deleteUserRule(ctx *app.Ctx, in RuleIDIn) (UserRulesOut, error) {
	_, err := api.RequireSuper(ctx)
	feature := featureName(int64(in.Rule))
	if err == nil && feature == "" {
		err = api.NotFound("规则不存在")
	}
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
			err := requireUser(txCtx, tx, int64(in.ID))
			db.Run(&err, func() error {
				return api.ExecOne(txCtx, tx, "规则不存在", `DELETE FROM feature_user_rules WHERE user_id=? AND feature=?`, int64(in.ID), feature)
			})
			db.Run(&err, func() error {
				return api.Audit(txCtx, tx, ctx.Viewer.ID, "feature_rule.delete", "user", int64(in.ID), map[string]any{"feature": feature}, ctx.Now().UTC())
			})
			return err
		})
	})
	if err != nil {
		return UserRulesOut{}, err
	}
	return readUserRules(ctx.Context, s.d.ReadPool(), int64(in.ID))
}
func roleID(name string) int64 {
	for _, r := range standardRoles {
		if r.Name == name {
			return r.ID
		}
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return int64(h.Sum64()&((1<<52)-1)) + 100
}
func knownRoles(ctx context.Context, q db.DBTX) ([]RoleGroup, error) {
	out, ids := append([]RoleGroup{}, standardRoles...), map[int64]string{}
	for _, r := range out {
		ids[r.ID] = r.Name
	}
	names, err := db.QueryCol[string](ctx, q, `SELECT role FROM user_roles UNION SELECT role FROM feature_role_restrictions ORDER BY role`)
	for _, name := range names {
		if slices.ContainsFunc(standardRoles, func(r RoleGroup) bool { return r.Name == name }) {
			continue
		}
		id := roleID(name)
		if prev, ok := ids[id]; ok && prev != name {
			return nil, api.Invalid("角色编号冲突，请联系管理员。")
		}
		ids[id], out = name, append(out, RoleGroup{ID: id, Name: name, Label: name, Summary: "自己建的分组，用来按组关功能。", Assignable: true})
	}
	return out, err
}
func roleByID(ctx context.Context, q db.DBTX, id int64) (RoleGroup, error) {
	roles, err := knownRoles(ctx, q)
	if i := slices.IndexFunc(roles, func(r RoleGroup) bool { return r.ID == id }); err == nil && i >= 0 {
		return roles[i], nil
	}
	return RoleGroup{}, api.ErrOr(err, api.NotFound("角色不存在"))
}
func readRoles(ctx context.Context, q db.DBTX) (RolesOut, error) {
	out := RolesOut{Groups: []RoleGroup{}, Features: append([]FeatureChoice{}, features...)}
	groups, err := knownRoles(ctx, q)
	restrictions, userRoles, subRules := map[string][]FeatureRule{}, map[int64][]string{}, map[int64]bool{}
	db.Run(&err, func() error {
		_, e := db.QueryAll(ctx, q, func(r db.Scanner) (role string, e error) {
			var rule FeatureRule
			if e = r.Scan(&role, &rule.Feature, &rule.Note); e == nil {
				if rule.ID = featureID(rule.Feature); rule.ID > 0 {
					restrictions[role] = append(restrictions[role], rule)
				}
			}
			return
		}, `SELECT role, feature, note FROM feature_role_restrictions ORDER BY role, feature`)
		return e
	})
	type person struct {
		id                              int64
		sjtu, active, verified, isSuper bool
	}
	var people []person
	db.Assign(&err, &people, func() ([]person, error) {
		return db.QueryAll(ctx, q, func(r db.Scanner) (p person, err error) {
			return p, r.Scan(&p.id, &p.sjtu, &p.active, &p.verified, &p.isSuper)
		}, `SELECT id, is_sjtu, is_active, email_verified_at IS NOT NULL, is_superuser FROM users`)
	})
	db.Run(&err, func() error {
		_, e := db.QueryAll(ctx, q, func(r db.Scanner) (id int64, e error) {
			var role string
			e = r.Scan(&id, &role)
			userRoles[id] = append(userRoles[id], role)
			return
		}, `SELECT user_id, role FROM user_roles`)
		return e
	})
	db.Run(&err, func() error {
		_, e := db.QueryAll(ctx, q, func(r db.Scanner) (id int64, e error) {
			var denied bool
			e = r.Scan(&id, &denied)
			subRules[id] = !denied
			return
		}, `SELECT user_id, denied FROM feature_user_rules WHERE feature=?`, string(accounts.FeatureArticleSubmit))
		return e
	})
	if err != nil {
		return out, err
	}
	roleRestr, counts := map[string]map[app.Feature]bool{}, map[string]int{}
	for role, rules := range restrictions {
		roleRestr[role] = map[app.Feature]bool{}
		for _, rule := range rules {
			roleRestr[role][app.Feature(rule.Feature)] = true
		}
	}
	for _, p := range people {
		if !p.active {
			continue
		}
		rules := map[app.Feature]bool{}
		if allowed, ok := subRules[p.id]; ok {
			rules[accounts.FeatureArticleSubmit] = allowed
		}
		canSubmit, err := accounts.CanUse(&accounts.User{ID: p.id, IsActive: p.active, IsSJTU: p.sjtu, IsSuperuser: p.isSuper}, accounts.FeatureArticleSubmit, rules, roleRestr, userRoles[p.id])
		if err != nil {
			return out, err
		}
		for _, role := range append(append([]string{}, userRoles[p.id]...), accounts.DerivedRoles(p.sjtu, p.active, p.verified, canSubmit)...) {
			counts[role]++
		}
	}
	for _, g := range groups {
		g.People, g.Restrictions = counts[g.Name], append([]FeatureRule{}, restrictions[g.Name]...)
		out.Groups = append(out.Groups, g)
	}
	return out, nil
}
func (s *Service) roles(ctx *app.Ctx, _ struct{}) (RolesOut, error) {
	if _, err := api.RequireSuper(ctx); err != nil {
		return RolesOut{}, err
	}
	return readRoles(ctx.Context, s.d.ReadPool())
}
func (s *Service) addRestriction(ctx *app.Ctx, in AddRestrictionIn) (RolesOut, error) {
	_, err := api.RequireSuper(ctx)
	var note string
	db.Assign(&err, &note, func() (string, error) { return validateFeatureNote(in.Feature, in.Note) })
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
			role, err := roleByID(txCtx, tx, int64(in.ID))
			if err != nil {
				return err
			}
			if cnt, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM feature_role_restrictions WHERE role=? AND feature=?`, role.Name, in.Feature); err != nil || cnt > 0 {
				return api.ErrOr(err, api.FieldErr("feature", "这项功能已经关闭。"))
			}
			now := ctx.Now().UTC()
			return errors.Join(db.Exec(txCtx, tx, `INSERT INTO feature_role_restrictions (role, feature, note, created_at) VALUES (?, ?, ?, ?)`, role.Name, in.Feature, note, db.FormatUTC(now)), api.Audit(txCtx, tx, ctx.Viewer.ID, "role.restriction_add", "role", role.ID, map[string]any{"role": role.Name, "feature": in.Feature, "note": note}, now))
		})
	})
	if err != nil {
		return RolesOut{}, err
	}
	return readRoles(ctx.Context, s.d.ReadPool())
}
func (s *Service) deleteRestriction(ctx *app.Ctx, in RuleIDIn) (RolesOut, error) {
	_, err := api.RequireSuper(ctx)
	feature := featureName(int64(in.Rule))
	if err == nil && feature == "" {
		err = api.NotFound("功能限制不存在")
	}
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
			role, err := roleByID(txCtx, tx, int64(in.ID))
			db.Run(&err, func() error {
				return api.ExecOne(txCtx, tx, "功能限制不存在", `DELETE FROM feature_role_restrictions WHERE role=? AND feature=?`, role.Name, feature)
			})
			db.Run(&err, func() error {
				return api.Audit(txCtx, tx, ctx.Viewer.ID, "role.restriction_delete", "role", role.ID, map[string]any{"role": role.Name, "feature": feature}, ctx.Now().UTC())
			})
			return err
		})
	})
	if err != nil {
		return RolesOut{}, err
	}
	return readRoles(ctx.Context, s.d.ReadPool())
}
func RoleNames() map[string]string {
	out := map[string]string{}
	for _, r := range standardRoles {
		out[r.Name] = r.Label
	}
	return out
}
func sortedRoles(viewer *app.Viewer) []string {
	if viewer.Superuser {
		return []string{"超级管理员"}
	}
	names, keys := RoleNames(), make([]string, 0, len(viewer.Roles))
	for k := range viewer.Roles {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = api.If(names[k] != "", names[k], k)
	}
	return out
}
func (s *Service) searchUsers(ctx *app.Ctx, in UserSearchIn) (UserSearchOut, error) {
	if _, err := api.RequireSuper(ctx); err != nil {
		return UserSearchOut{}, err
	}
	q, out := s.d.ReadPool(), UserSearchOut{Users: []UserRow{}, Roles: []RoleGroup{}, Page: max(in.Page, 1), PageSize: 50}
	if out.Page > 1000000 {
		return out, api.Invalid("页码超出范围。")
	}
	var err error
	if out.Roles, err = knownRoles(ctx.Context, q); err != nil {
		return out, err
	}
	if in.Role != "" && !slices.ContainsFunc(out.Roles, func(r RoleGroup) bool { return r.Name == in.Role }) {
		return out, api.FieldErr("role", "请选择有效角色。")
	}
	clauses, args := []string{"1=1"}, []any{}
	if kw := strings.TrimSpace(in.Query); kw != "" {
		esc := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(kw) + "%"
		clauses, args = append(clauses, `(u.nickname LIKE ? ESCAPE '\' OR u.email LIKE ? ESCAPE '\')`), append(args, esc, esc)
	}
	for _, f := range []struct{ k, col, v string }{{"active", "u.is_active", in.Active}, {"sjtu", "u.is_sjtu", in.SJTU}} {
		if f.v != "" && f.v != "yes" && f.v != "no" {
			return out, api.FieldErr(f.k, "请选择有效条件。")
		} else if f.v != "" {
			clauses, args = append(clauses, f.col+"=?"), append(args, db.BoolInt(f.v == "yes"))
		}
	}
	switch in.Role {
	case "":
	case accounts.RoleSJTU, accounts.RoleExternal:
		clauses = append(clauses, "u.is_sjtu="+api.If(in.Role == accounts.RoleSJTU, "1", "0"))
	case accounts.RoleContributor:
		clauses = append(clauses, "("+contributorWhere+")")
	default:
		clauses, args = append(clauses, "EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id=u.id AND ur.role=?)"), append(args, in.Role)
	}
	if in.Sort != "" && in.Sort != "nickname" {
		return out, api.FieldErr("sort", "请选择有效排序。")
	}
	where, order := strings.Join(clauses, " AND "), api.If(in.Sort == "nickname", "u.nickname, u.id", "u.created_at DESC, u.id DESC")
	if out.Total, err = db.Count(ctx.Context, q, `SELECT COUNT(*) FROM users u WHERE `+where, args...); err != nil {
		return out, err
	}
	var ids []int64
	out.Users, err = db.QueryAll(ctx.Context, q, func(r db.Scanner) (UserRow, error) {
		row := UserRow{Roles: []string{}}
		err := r.Scan(&row.ID, &row.Email, &row.Nickname, &row.IsSJTU, &row.IsActive, &row.IsSuperuser, &row.EmailVerified, &row.CreatedAt)
		ids = append(ids, row.ID)
		return row, err
	}, `SELECT u.id, u.email, u.nickname, u.is_sjtu, u.is_active, u.is_superuser, u.email_verified_at IS NOT NULL, u.created_at FROM users u WHERE `+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`, append(append([]any{}, args...), out.PageSize, (out.Page-1)*out.PageSize)...)
	if err != nil || len(ids) == 0 {
		return out, err
	}
	ph, idArgs := db.InClause(ids)
	byUser, submitters := map[int64][]string{}, map[int64]bool{}
	db.Run(&err, func() error {
		_, e := db.QueryAll(ctx.Context, q, func(r db.Scanner) (uid int64, e error) {
			var role string
			e = r.Scan(&uid, &role)
			byUser[uid] = append(byUser[uid], role)
			return uid, e
		}, `SELECT user_id, role FROM user_roles WHERE user_id IN (`+ph+`) ORDER BY role`, idArgs...)
		return e
	})
	var subIDs []int64
	db.Assign(&err, &subIDs, func() ([]int64, error) {
		return db.QueryCol[int64](ctx.Context, q, `SELECT u.id FROM users u WHERE u.id IN (`+ph+`) AND (`+contributorWhere+`)`, idArgs...)
	})
	for _, uid := range subIDs {
		submitters[uid] = true
	}
	for i := range out.Users {
		u := &out.Users[i]
		u.Roles = append(append(u.Roles, byUser[u.ID]...), accounts.DerivedRoles(u.IsSJTU, u.IsActive, u.EmailVerified, submitters[u.ID])...)
	}
	return out, err
}

const sampleRoot, sampleTourName, sampleMember = "https://example.invalid", "2026 秋季校内杯", "小天使"

var (
	shLoc        = time.FixedZone("Asia/Shanghai", 8*3600)
	specimenDate = time.Date(2026, time.October, 3, 6, 20, 0, 0, time.UTC)
	ownerPart    = ManualPart{Key: "owner", Title: "超级管理员（站长）", Steps: []ManualStep{
		{Text: "上线清单：后台首页下面列着还没做的配置，逐项完成。最要紧的是全站设置里的邮件（SMTP）：注册要验证邮箱，配好后点「发送测试邮件」。", LinkURL: "/admin/", LinkLabel: "后台首页"},
		{Text: "分配角色：「成员 → 用户与权限」里编辑某人 → 角色，勾「内容编辑」「活动管理员」或「认证作者」。各角色能做什么、按组关功能在旁边的「角色」小标签里。", LinkURL: "/admin/users/", LinkLabel: "用户"},
		{Text: "出问题时看待办：邮件发不出去、后台任务没在运行、备份没跑或上传失败、AI 审核有内容没看成，每条都写了原因和去哪儿处理。"},
		{Text: "每天夜里服务器的定时任务会备份、清理过期数据，见 README「定时维护」。本地备份按全站设置中的保留天数清理。"},
		{Text: "年审、换届总结要报的数（办了几场活动、多少人参加、新增多少成员）在「数据」，选好时间段可以下载逐场的表。", LinkURL: "/admin/activity/", LinkLabel: "活动数据"},
	}}
	contentPart = ManualPart{Key: "content", Title: "内容编辑", Steps: []ManualStep{
		{Text: "网站默认信任所有人：投稿、头像都是发了就公开，不用你先审。", LinkURL: "/admin/", LinkLabel: "后台首页"},
		{Text: "在「审核 → 内容」查看已有记录并填写人工复核结果。需要作者修改时，用「要求作者修改」发一段说明。文章有问题，打开它撤下或直接改。", LinkURL: "/admin/moderation/", LinkLabel: "内容审核记录"},
		{Text: "头像：「审核 → 头像」按上传时间列出，看到不合适的就撤下（要选原因，撤下后问要不要发信告诉本人）。", LinkURL: "/admin/avatars/", LinkLabel: "头像"},
		{Text: "评论：在文章页上直接隐藏、恢复、置顶，也可以到「审核 → 评论」统一看，每行直接点隐藏或置顶。", LinkURL: "/admin/comments/", LinkLabel: "评论"},
		{Text: "发文章和群发：「内容 → 文章」右上的「写文章」，写完点「发布」。重要的公告发布后，在文章列表这一行的「通知全体成员」里群发给开着活动通知的成员。正文用 Markdown 写，工具栏点「?」看写法，图片拖进来或粘贴就上传。", LinkURL: "/admin/articles/", LinkLabel: "文章"},
		{Text: "定时上线和下线：编辑页「网址和发布时间」一组里填定时上线（到点自动发布）或定时下线（到点自动撤下），再点「发布」。到点后半分钟内生效。要上线时同时群发，在文章列表这一行的「通知全体成员」里安排好。"},
		{Text: "首页的置顶文章、资讯栏目的介绍、关于我们和两份协议在「内容 → 网站页面」里改；文章分类在「内容 → 分类」。", LinkURL: "/admin/pages/", LinkLabel: "网站页面"},
		{Text: "成员展示上的分组和职务（比如「社团干部 · 社长」）在这里维护。", LinkURL: "/admin/member-groups/", LinkLabel: "成员分组"},
	}}
	tournamentsPart = ManualPart{Key: "tournaments", Title: "活动管理员", Steps: []ManualStep{
		{Text: "新建活动时填写标题和报名时间。发布前可以预览通知，发布后成员可以自行个人报名。", LinkURL: "/admin/tournaments/new/", LinkLabel: "新建活动"},
		{Text: "在活动列表打开报名名单。改期后可通知报名者，活动结束后在更多菜单里标记已结束。", LinkURL: "/admin/tournaments/", LinkLabel: "活动"},
	}}
	authorsPart = ManualPart{Key: "authors", Title: "认证作者", Steps: []ManualStep{
		{Text: "你的文章发布后直接上线；网址、搜索描述和定时上线下线在编辑页的「网址和发布时间」一组里。只能改自己的文章。正文用 Markdown 写，工具栏点「?」看写法，图片拖进来或粘贴就上传。", LinkURL: "/admin/articles/", LinkLabel: "我的文章"},
	}}
)

type (
	ManualStep struct {
		Text      string `json:"text"`
		LinkURL   string `json:"link_url,omitempty"`
		LinkLabel string `json:"link_label,omitempty"`
	}
	ManualPart struct {
		Key   string       `json:"key"`
		Title string       `json:"title"`
		Steps []ManualStep `json:"steps"`
	}
	GetManualOut struct {
		Parts []ManualPart `json:"parts"`
	}
	MailSample struct {
		Key, Group, Title, To, Name, Source string
		Letter                              mail.Letter
	}
	MailListIn struct {
		Group  string `query:"group"`
		Q      string `query:"q"`
		Legacy bool   `query:"legacy"`
	}
	MailSampleIn struct {
		Key string `path:"key"`
	}
	MailSampleOut struct {
		HTML             string `json:"html,omitempty"`
		Key              string `json:"key"`
		Group            string `json:"group"`
		Title            string `json:"title"`
		To               string `json:"to"`
		Subject          string `json:"subject"`
		DeliveredSubject string `json:"delivered_subject"`
		Text             string `json:"text"`
		PreviewURL       string `json:"preview_url"`
		TextURL          string `json:"text_url"`
		Source           string `json:"source"`
		Fictional        bool   `json:"fictional"`
		Date             string `json:"date"`
	}
	MailSampleGroup struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	MailListOut struct {
		Items   []MailSampleOut   `json:"items"`
		Groups  []MailSampleGroup `json:"groups"`
		Total   int               `json:"total"`
		RootURL string            `json:"root_url"`
		Prefix  string            `json:"prefix"`
	}
	ActivityEvent struct {
		When    time.Time `json:"when"`
		Kind    string    `json:"kind"`
		Title   string    `json:"title"`
		Status  string    `json:"status"`
		Entries int       `json:"entries"`
		Players int       `json:"players"`
		URL     string    `json:"url"`
	}
	ActivityTotals struct {
		Members           int `json:"members"`
		SJTUMembers       int `json:"sjtu_members"`
		Tournaments       int `json:"tournaments"`
		TournamentSignups int `json:"tournament_signups"`
		TournamentPeople  int `json:"tournament_people"`
		Articles          int `json:"articles"`
		Comments          int `json:"comments"`
	}
	ActivityPeriod struct {
		Start time.Time `json:"start"`
		End   time.Time `json:"end"`
	}
	GetActivityIn struct {
		Preset string `query:"preset"`
		Start  string `query:"start"`
		End    string `query:"end"`
	}
	GetActivityOut struct {
		ExportURL string          `json:"export_url"`
		Period    ActivityPeriod  `json:"period"`
		Notice    string          `json:"notice,omitempty"`
		Totals    ActivityTotals  `json:"totals"`
		Events    []ActivityEvent `json:"events"`
		Presets   []string        `json:"presets"`
	}
)

func ManualPartsFor(v *app.Viewer) []ManualPart {
	if v == nil || v.Disabled {
		return nil
	}
	if v.Superuser {
		return []ManualPart{ownerPart, contentPart, tournamentsPart}
	}
	var parts []ManualPart
	if v.HasRole(accounts.RoleContentEditor) || v.HasCap(accounts.CapArticlesEditAny) {
		parts = append(parts, contentPart)
	}
	if v.HasRole(accounts.RoleTournamentAdmin) || v.HasCap(accounts.CapTournamentsManage) {
		parts = append(parts, tournamentsPart)
	}
	if v.HasRole(accounts.RoleCertifiedAuthor) && !v.HasRole(accounts.RoleContentEditor) {
		parts = append(parts, authorsPart)
	}
	return parts
}
func MailCatalogue() []MailSample {
	u := func(p string) string { return sampleRoot + p }
	link, unsub := u("/tournaments/1/"), u("/unsubscribe/sample/")
	actR, regR := "你收到这封邮件，是因为你在社区开着「活动通知」。", "你收到这封邮件，是因为你报名了「"+sampleTourName+"」。"
	facts := [][2]string{{"活动时间", "2026-11-08 14:00"}, {"选手联系方式", "选手群（虚构）987654321"}}
	upd := mail.Letter{Subject: "活动有更新：" + sampleTourName, Lead: "「" + sampleTourName + "」的时间改了：原来 2026-11-07 14:00，现在 2026-11-08 14:00。", Facts: facts, Paragraphs: []string{"管理员的说明：场地改到了线上，开赛前一小时进群看房间号。"}, Action: []string{"查看活动页面", link}, Reason: regR}
	upd2 := upd
	upd2.Notice = "关于这场活动「" + sampleTourName + "」，之前已经发过 1 次邮件，这次可能有修改，请以这封为准。"
	return []MailSample{
		{"verify", "账号", "注册 / 修改邮箱验证码", "注册人", sampleMember, "server/internal/accounts/accounts.go", mail.Letter{Subject: "邮箱验证码", Lead: "你正在注册 SJTU-OW，或者给账号换一个邮箱。请在页面上输入下面的验证码：", Code: "482915", Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在本站填写了这个邮箱。"}},
		{"reset", "账号", "找回密码验证码", "本人", sampleMember, "server/internal/accounts/accounts.go", mail.Letter{Subject: "找回密码验证码", Lead: "你正在重置 SJTU-OW 账号的密码。请在页面上输入下面的验证码：", Code: "730264", Note: "验证码 3 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，你的密码不会改变。", Reason: "你收到这封邮件，是因为有人用这个邮箱申请了找回密码。"}},
		{"unknown", "账号", "没有注册的邮箱", "填写的邮箱", "", "server/internal/accounts/accounts.go", mail.Letter{Subject: "这个邮箱还没有注册", Lead: "有人用这个邮箱在 SJTU-OW 申请了账号操作（比如找回密码），但这个邮箱还没有注册过。", Paragraphs: []string{"你可以用这个邮箱注册一个新账号。如果不是你本人的操作，请忽略这封邮件。"}, Action: []string{"注册账号", u("/accounts/signup/")}, Reason: "你收到这封邮件，是因为有人在找回密码页面填写了此邮箱。"}},
		{"exists", "账号", "已经注册过的邮箱", "填写的邮箱", "", "server/internal/accounts/accounts.go", mail.Letter{Subject: "这个邮箱已经注册过", Lead: "有人用这个邮箱（member@example.invalid）在 SJTU-OW 注册，但它已经注册过了，所以没有新建账号。", Paragraphs: []string{"如果忘了密码，可以在找回密码页面重置。如果不是你本人的操作，请忽略这封邮件。"}, Action: []string{"找回密码", u("/accounts/password/reset/")}, Reason: "你收到这封邮件，是因为有人用此邮箱尝试注册 SJTU-OW。"}},
		{"verify-resend", "账号", "重新发送邮箱验证码", "未验证成员", sampleMember, "server/internal/accounts/accounts.go", mail.Letter{Subject: "邮箱验证码", Lead: "你的 SJTU-OW 邮箱验证码如下：", Code: "482915", Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在 SJTU-OW 申请重新发送邮箱验证码。"}},
		{"verify-already", "账号", "邮箱已经完成验证", "已验证成员", sampleMember, "server/internal/accounts/accounts.go", mail.Letter{Subject: "你的邮箱已完成验证", Lead: "有人在 SJTU-OW 尝试为这个邮箱重新发送验证码，但该邮箱此前已经完成了验证，无需再次验证。", Action: []string{"登录账号", u("/accounts/login/")}, Note: "如果你忘记了密码，可以通过找回密码重新设置。", Reason: "你收到这封邮件，是因为有人在 SJTU-OW 尝试重新发送邮箱验证码。"}},
		{"verify-at-login", "账号", "登录时验证邮箱", "未验证成员", sampleMember, "server/internal/accounts/accounts.go", mail.Letter{Subject: "邮箱验证码", Lead: "有人用这个邮箱登录 SJTU-OW，但它还没有验证过。请输入下面的验证码完成验证：", Code: "518204", Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在本站用这个邮箱登录。"}},
		{"email-change-code", "账号", "更换登录邮箱验证码", "新邮箱", sampleMember, "server/internal/accounts/accounts.go", mail.Letter{Subject: "验证你的新邮箱", Lead: "你正在更换 SJTU-OW 账号的登录邮箱。请在页面上输入下面的验证码：", Code: "610248", Note: "验证码 15 分钟内有效、最多尝试 3 次。如果这不是你本人的操作，请忽略这封邮件。", Reason: "你收到这封邮件，是因为有人申请将此邮箱绑定为 SJTU-OW 账号。"}},
		{"email-changed", "账号", "登录邮箱已更换", "原邮箱", sampleMember, "server/internal/accounts/accounts.go", mail.Letter{Subject: "你的登录邮箱已更换", Lead: "你的 SJTU-OW 账号登录邮箱已更换。", Facts: [][2]string{{"新邮箱", "new-member@example.invalid"}}, Paragraphs: []string{"如果不是你本人的操作，请尽快联系管理员。"}, Reason: "你收到这封邮件，是因为这是该账号原来的登录邮箱。"}},
		{"avatar-taken-down", "账号", "头像被撤下", "上传的人", sampleMember, "server/internal/accounts/accounts.go", mail.Letter{Subject: "你的头像已被撤下", Lead: "管理员撤下了你上传的头像，网站会使用默认头像。", Facts: [][2]string{{"原因", "色情低俗"}}, Paragraphs: []string{"你可以上传符合社区规则的新头像。"}, Action: []string{"打开个人中心", u("/me/")}, Reason: "你收到这封邮件，是因为你在 SJTU-OW 上传过头像。"}},
		{"tournament-reminder", "活动", "活动开始提醒", "已报名的成员", sampleMember, "server/internal/tournaments/tournaments.go", mail.Letter{Subject: "活动提醒：" + sampleTourName, Lead: "「" + sampleTourName + "」将在 2026-11-08 14:00 开始，你已报名参加。", Facts: facts, Paragraphs: []string{"请以活动页面上的安排为准。临时无法参加时，请尽早联系管理员。"}, Action: []string{"查看活动页面", link}, Reason: regR}},
		{"tournament-update", "活动", "活动有更新", "已报名的成员", sampleMember, "server/internal/tournaments/tournaments.go", upd},
		{"tournament-update-again", "活动", "活动有更新（多次通知）", "已报名的成员", sampleMember, "server/internal/notify/notify.go", upd2},
		{"cancelled", "活动", "活动取消", "已报名的成员", sampleMember, "server/internal/tournaments/tournaments.go", mail.Letter{Subject: "活动已取消：" + sampleTourName, Lead: "「" + sampleTourName + "」已经取消，你的报名不再有效。", Facts: [][2]string{{"说明", "场地临时不能用，改期另行通知。"}}, Paragraphs: []string{"之后有新的活动会在网站上公布。"}, Action: []string{"查看活动页面", link}, Reason: regR}},
		{"new-tournament", "活动通知", "新活动通知（群发）", "开着活动通知的成员", sampleMember, "server/internal/tournaments/tournaments.go", mail.Letter{Subject: "新活动：" + sampleTourName, Lead: "社团发布了新的活动「" + sampleTourName + "」，现在可以报名了。", Facts: [][2]string{{"活动时间", "2026-11-08 14:00"}, {"报名开始", "2026-10-01 00:00"}, {"报名截止", "2026-11-01 23:59"}, {"参与资格", "仅限交大成员"}}, Paragraphs: []string{"个人直接报名，欢迎社团成员参与。"}, Action: []string{"查看并报名", link}, Reason: actR, Unsubscribe: unsub}},
		{"new-tournament-upcoming", "活动通知", "新活动通知（报名尚未开始）", "开着活动通知的成员", sampleMember, "server/internal/tournaments/tournaments.go", mail.Letter{Subject: "新活动：" + sampleTourName, Lead: "社团发布了新的活动「" + sampleTourName + "」，报名将在 2026-10-10 00:00 开始。", Facts: [][2]string{{"活动时间", "2026-11-08 14:00"}, {"报名开始", "2026-10-10 00:00"}, {"报名截止", "2026-11-01 23:59"}}, Paragraphs: []string{"请先完善游戏 ID 和联系方式。"}, Action: []string{"查看活动页面", link}, Reason: actR, Unsubscribe: unsub}},
		{"new-article", "活动通知", "新文章通知（群发）", "开着活动通知的成员", sampleMember, "server/internal/content/content.go", mail.Letter{Subject: "公告：秋季招新开始了", Lead: "社团发布了一篇公告「秋季招新开始了」。", Paragraphs: []string{"面向全校，不限段位，欢迎加入。"}, Action: []string{"阅读全文", u("/news/autumn-recruiting/")}, Reason: actR, Unsubscribe: unsub}},
		{"patrol", "审核", "AI 巡查发现可能不妥的内容", "全部超级管理员", "站长", "server/internal/moderation/moderation.go", mail.Letter{Subject: "AI 巡查发现 3 条可能不妥的内容", Lead: "这一轮内容巡查发现了 3 条可能需要人工复核的内容。AI 的判断仅供参考。", Items: [][2]string{{"评论 · 高风险：不当言论示例", u("/admin/moderation/42/")}, {"文章 · 中风险：隐私信息示例", u("/admin/moderation/43/")}}, ItemLink: "巡查详情", Action: []string{"打开巡查记录", u("/admin/moderation/")}, Reason: "你收到这封邮件，是因为你是站点管理员。"}},
		{"ask-author", "审核", "要求修改内容", "内容的作者", sampleMember, "server/internal/moderation/moderation.go", mail.Letter{Subject: "请修改你的文章", Lead: "社区的管理员看过你发布的一篇文章，请你按下面的说明修改。", Facts: [][2]string{{"内容类型", "文章"}, {"内容片段", "比赛录像里出现了未经同意的真实姓名。"}}, Paragraphs: []string{"管理员的说明：请移除未经同意公开的姓名。", "改完保存就行，不用回复这封邮件。"}, Action: []string{"去修改", u("/admin/articles/1/")}, Reason: "你收到这封邮件，是因为你在社区发布的内容需要修改。"}},
		{"ask-author-again", "审核", "再次要求修改内容", "内容的作者", sampleMember, "server/internal/moderation/moderation.go", mail.Letter{Subject: "请修改你的文章", Notice: "关于这条文章，之前已经发过 1 次修改提醒，这次可能有修改，请以这封为准。", Lead: "社区的管理员看过你发布的一篇文章，请你按下面的说明修改。", Facts: [][2]string{{"内容类型", "文章"}, {"内容片段", "比赛录像里出现了未经同意的真实姓名。"}}, Paragraphs: []string{"管理员的说明：请移除未经同意公开的姓名。"}, Action: []string{"去修改", u("/admin/articles/1/")}, Reason: "你收到这封邮件，是因为你在社区发布的内容需要修改。"}},
		{"smtp", "后台", "SMTP 测试邮件", "操作的管理员", "管理员", "server/internal/settings/settings.go", mail.Letter{Subject: "SMTP 测试邮件", Lead: "这是一封来自网站后台的测试邮件。你能读到它，说明 SMTP 配置可用。", Paragraphs: []string{"正式的通知邮件也是这个样子：先说结论，再列要点，最后落款。"}}},
	}
}
func describeMailSample(s MailSample) MailSampleOut {
	return MailSampleOut{Key: s.Key, Group: s.Group, Title: s.Title, To: s.To, Subject: strings.TrimSpace(s.Letter.Subject), DeliveredSubject: mail.PrefixSubject(s.Letter.Subject, mail.DefaultPrefix), Text: s.Letter.Text(s.Name, sampleRoot, specimenDate), PreviewURL: "/api/admin/mail-samples/" + s.Key + "/preview", TextURL: "/api/admin/mail-samples/" + s.Key + "/text", Source: s.Source, Fictional: true, Date: mail.Dated(specimenDate)}
}
func BrowserHTML(letter mail.Letter, name string) (string, error) {
	body, err := letter.HTML(name, sampleRoot, specimenDate)
	for k, raw := range mail.Art() {
		body = strings.ReplaceAll(body, "cid:"+k, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(raw))
	}
	return body, err
}
func (m *Module) serveMailRaw(w http.ResponseWriter, r *http.Request, ct string, html bool) {
	api.SetHeaders(w, "Content-Type", ct, "Cache-Control", "no-store, private", "Pragma", "no-cache", "X-Content-Type-Options", "nosniff", "X-Frame-Options", "SAMEORIGIN", "Referrer-Policy", "no-referrer", "Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'self'; base-uri 'none'; form-action 'none'; sandbox")
	if m.resolve == nil {
		http.Error(w, "邮件样张暂时不可用", http.StatusServiceUnavailable)
		return
	}
	v, s, ok := m.resolve(r), MailSample{}, false
	if v != nil && !v.Disabled && v.ID > 0 && v.HasCap("admin.enter") {
		s, ok = m.byKey[r.PathValue("key")]
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !html {
		_, _ = fmt.Fprint(w, s.Letter.Text(s.Name, sampleRoot, specimenDate))
	} else if body, err := BrowserHTML(s.Letter, s.Name); err != nil {
		http.Error(w, "邮件样张暂时无法渲染", http.StatusInternalServerError)
	} else {
		_, _ = fmt.Fprint(w, body)
	}
}
func DatesToPeriod(preset, startStr, endStr string, now time.Time) (ActivityPeriod, string) {
	today := now.In(shLoc)
	todayDate, year := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, shLoc), api.If(today.Month() < time.September, today.Year()-1, today.Year())
	def := ActivityPeriod{Start: time.Date(year, time.September, 1, 0, 0, 0, 0, shLoc), End: todayDate.AddDate(0, 0, 1).Add(-time.Second)}
	switch preset {
	case "last_year":
		return ActivityPeriod{Start: time.Date(year-1, time.September, 1, 0, 0, 0, 0, shLoc), End: time.Date(year, time.September, 1, 0, 0, 0, 0, shLoc).Add(-time.Second)}, ""
	case "recent_30":
		return ActivityPeriod{Start: todayDate.AddDate(0, 0, -29), End: todayDate.AddDate(0, 0, 1).Add(-time.Second)}, ""
	}
	if startStr == "" && endStr == "" {
		return def, ""
	}
	s, err1 := time.ParseInLocation("2006-01-02", startStr, shLoc)
	e, err2 := time.ParseInLocation("2006-01-02", endStr, shLoc)
	if err1 != nil || err2 != nil {
		return def, "日期没填全或格式不对，下面是本学年的数据。"
	}
	if s.Year() < 2000 || e.Year() > 2100 || s.After(e) {
		return def, api.If(s.After(e), "开始日期晚于结束日期，下面是本学年的数据。", "日期只能在 2000 年到 2100 年之间，下面是本学年的数据。")
	}
	return ActivityPeriod{Start: time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, shLoc), End: time.Date(e.Year(), e.Month(), e.Day()+1, 0, 0, 0, 0, shLoc).Add(-time.Second)}, ""
}
func (s *Service) QueryEvents(ctx context.Context, p ActivityPeriod) ([]ActivityEvent, error) {
	evs, err := db.QueryAll(ctx, s.d.ReadPool(), func(sc db.Scanner) (ActivityEvent, error) {
		id, title, status, dt, signups := int64(0), "", "", "", 0
		err := sc.Scan(&id, &title, &status, &dt, &signups)
		return ActivityEvent{When: db.MustTime(dt).In(shLoc), Kind: "活动", Title: title, Status: api.If(status == "finished", "已结束", "已发布"), Entries: signups, Players: signups, URL: fmt.Sprintf("/admin/tournaments/edit/%d/", id)}, err
	}, `SELECT t.id,t.title,t.status,COALESCE(t.starts_at,t.registration_closes_at) AS day_time,(SELECT COUNT(*) FROM individual_signups s WHERE s.tournament_id=t.id) FROM tournaments t WHERE t.status IN ('published','finished') AND COALESCE(t.starts_at,t.registration_closes_at)>=? AND COALESCE(t.starts_at,t.registration_closes_at)<? ORDER BY day_time ASC`, db.FormatUTC(p.Start), db.FormatUTC(p.End.Add(time.Second)))
	if err != nil {
		return nil, fmt.Errorf("查询活动失败: %w", err)
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].When.Before(evs[j].When) })
	return evs, nil
}
func (s *Service) QueryTotals(ctx context.Context, p ActivityPeriod, evs []ActivityEvent) (t ActivityTotals, err error) {
	since, until, rd := db.FormatUTC(p.Start), db.FormatUTC(p.End.Add(time.Second)), s.d.ReadPool()
	for _, e := range evs {
		t.Tournaments++
		t.TournamentSignups += e.Entries
	}
	st := db.NewStep(ctx, rd)
	st.Count(&t.TournamentPeople, `SELECT COUNT(DISTINCT s.user_id) FROM individual_signups s JOIN tournaments t ON t.id=s.tournament_id WHERE t.status IN ('published','finished') AND COALESCE(t.starts_at,t.registration_closes_at)>=? AND COALESCE(t.starts_at,t.registration_closes_at)<?`, since, until)
	st.Scan(`SELECT COUNT(*),COALESCE(SUM(CASE WHEN is_sjtu=1 THEN 1 ELSE 0 END),0) FROM users WHERE is_active=1 AND email_verified_at IS NOT NULL AND created_at>=? AND created_at<?`, []any{since, until}, &t.Members, &t.SJTUMembers)
	st.Count(&t.Articles, `SELECT COUNT(*) FROM pages WHERE kind='article' AND live=1 AND first_published_at>=? AND first_published_at<?`, since, until)
	st.Count(&t.Comments, `SELECT COUNT(*) FROM comments WHERE is_deleted=0 AND is_hidden=0 AND created_at>=? AND created_at<?`, since, until)
	return t, st.Err
}
func GenerateCSV(events []ActivityEvent) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\xef\xbb\xbf")
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	if err := w.Write([]string{"日期", "类型", "标题", "状态", "报名人次", "参与人数"}); err != nil {
		return nil, err
	}
	for _, e := range events {
		title := e.Title
		if tr := strings.TrimLeft(title, " \t\r\n"); tr != "" && strings.ContainsRune("=+-@", rune(tr[0])) {
			title = "'" + title
		}
		if err := w.Write([]string{e.When.In(shLoc).Format("2006-01-02 15:04"), e.Kind, title, e.Status, fmt.Sprintf("%d", e.Entries), fmt.Sprintf("%d", e.Players)}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}
func (m *Module) resolveViewer(r *http.Request) *app.Viewer {
	if m.resolve == nil {
		return nil
	}
	return m.resolve(r)
}
func (m *Module) exportCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	v := m.resolveViewer(r)
	if v == nil || v.Disabled || v.ID <= 0 || !v.HasCap(accounts.CapActivityView) {
		http.Error(w, api.If(v == nil || v.Disabled || v.ID <= 0, "要先登录", "没有权限"), api.If(v == nil || v.Disabled || v.ID <= 0, http.StatusUnauthorized, http.StatusForbidden))
		return
	}
	q := r.URL.Query()
	period, _ := DatesToPeriod(q.Get("preset"), q.Get("start"), q.Get("end"), time.Now())
	events, err := m.svc.QueryEvents(r.Context(), period)
	var data []byte
	db.Assign(&err, &data, func() ([]byte, error) { return GenerateCSV(events) })
	if err != nil {
		http.Error(w, "暂时无法导出。", http.StatusInternalServerError)
		return
	}
	api.SetHeaders(w, "Content-Type", "text/csv; charset=utf-8", "Content-Disposition", fmt.Sprintf("attachment; filename=\"activity-%s-%s.csv\"", period.Start.Format("2006-01-02"), period.End.Format("2006-01-02")))
	_, _ = w.Write(data)
}
func (m *Module) registerExtras(r *api.Registry) {
	api.Get(r, "/api/admin/manual", api.Member, func(ctx *app.Ctx, _ struct{}) (GetManualOut, error) {
		parts := ManualPartsFor(ctx.Viewer)
		return GetManualOut{Parts: parts}, api.If[error](len(parts) == 0, api.Forbidden(), nil)
	}, api.Nav("manual", "manual"))
	api.Get(r, "/api/admin/mail-samples", api.Cap("admin.enter"), func(_ *app.Ctx, in MailListIn) (MailListOut, error) {
		out, counts, order := MailListOut{Items: []MailSampleOut{}, Groups: []MailSampleGroup{}, RootURL: sampleRoot, Prefix: mail.DefaultPrefix}, map[string]int{}, []string{}
		q := strings.ToLower(strings.TrimSpace(in.Q))
		if utf8.RuneCountInString(q) > 50 {
			return out, api.FieldErr("q", "搜索不超过50字")
		}
		for _, s := range m.samples {
			out.Total++
			if counts[s.Group] == 0 {
				order = append(order, s.Group)
			}
			counts[s.Group]++
			if (in.Group == "" || s.Group == in.Group) && (q == "" || strings.Contains(strings.ToLower(s.Title+" "+s.Letter.Subject+" "+s.Key), q)) {
				out.Items = append(out.Items, describeMailSample(s))
			}
		}
		for _, g := range order {
			out.Groups = append(out.Groups, MailSampleGroup{Name: g, Count: counts[g]})
		}
		return out, nil
	})
	api.Get(r, "/api/admin/mail-samples/{key}", api.Cap("admin.enter"), func(_ *app.Ctx, in MailSampleIn) (MailSampleOut, error) {
		s, ok := m.byKey[in.Key]
		if !ok {
			return MailSampleOut{}, api.NotFound("邮件样张不存在")
		}
		out := describeMailSample(s)
		var err error
		out.HTML, err = BrowserHTML(s.Letter, s.Name)
		return out, err
	})
	api.Raw(r, http.MethodGet, "/api/admin/mail-samples/{key}/preview", nil, func(w http.ResponseWriter, r *http.Request) { m.serveMailRaw(w, r, "text/html; charset=utf-8", true) })
	api.Raw(r, http.MethodGet, "/api/admin/mail-samples/{key}/text", nil, func(w http.ResponseWriter, r *http.Request) { m.serveMailRaw(w, r, "text/plain; charset=utf-8", false) })
	api.Get(r, "/api/admin/activity", api.Cap(accounts.CapActivityView), func(ctx *app.Ctx, in GetActivityIn) (GetActivityOut, error) {
		period, notice := DatesToPeriod(in.Preset, in.Start, in.End, ctx.Now())
		events, err := m.svc.QueryEvents(ctx.Context, period)
		var totals ActivityTotals
		db.Assign(&err, &totals, func() (ActivityTotals, error) { return m.svc.QueryTotals(ctx.Context, period, events) })
		return GetActivityOut{ExportURL: "/admin/activity/?" + url.Values{"format": {"csv"}, "start": {period.Start.Format("2006-01-02")}, "end": {period.End.Format("2006-01-02")}}.Encode(), Period: period, Notice: notice, Totals: totals, Events: events, Presets: []string{"this_year", "last_year", "recent_30"}}, err
	}, api.Nav("data", "activity"))
	api.Raw(r, http.MethodGet, "/api/admin/activity/export", nil, m.exportCSV)
	api.Raw(r, http.MethodGet, "/admin/activity/{$}", nil, func(w http.ResponseWriter, r *http.Request) {
		api.SetHeaders(w, "Cache-Control", "private, no-store", "Vary", "Cookie")
		if r.URL.Query().Get("format") != "csv" {
			api.LegacyErrorPage(w, http.StatusNotFound)
			return
		}
		if v := m.resolveViewer(r); v == nil || v.Disabled || v.ID <= 0 {
			http.Redirect(w, r, "/accounts/login/?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
		} else if !v.HasCap(accounts.CapActivityView) {
			api.LegacyErrorPage(w, http.StatusForbidden)
		} else {
			m.exportCSV(w, r)
		}
	})
	m.registerSettingsAndModeration(r)
}

const (
	TargetNickname, TargetMotto, TargetArticle, TargetTournamentDesc = "nickname", "motto", "article", "tournament_description"
	TargetPage, TargetImage, TargetComment                           = "page", "image", "comment"
	ModExcerptChars, ModReviseMax, ModNoteMax, ModKeepDays, ModSize  = 2000, 500, 300, 180, 25
	ModStatusPending, ModStatusOK, ModStatusHandled, ModStatusIgnore = "pending", "ok", "handled", "ignored"
	modItemCols                                                      = `id, target_type, target_id, field, url, author_id, excerpt, full_text, text_hash, risk, categories, reason, quote, model, status, reviewed_by, reviewed_at, handling_note, checked_at, notified_at, attempts, last_error, failed_at, created_at`
)

var (
	modTargetLabels = map[string]string{TargetNickname: "昵称", TargetMotto: "个人宣言", TargetArticle: "文章 / 稿件", TargetTournamentDesc: "活动说明", TargetPage: "普通页面", TargetImage: "图片", TargetComment: "评论"}
	modShortTypes   = map[string]bool{TargetNickname: true, TargetMotto: true, TargetComment: true}
	modHandleStatus = map[string]string{"ok": ModStatusOK, "handled": ModStatusHandled, "ignored": ModStatusIgnore}
	modReviseNouns  = map[string]string{TargetArticle: "文章", TargetPage: "页面"}
)

type (
	ModItem struct {
		Model        string     `json:"model"`
		AuthorName   string     `json:"author_name"`
		ReviewerName string     `json:"reviewer_name"`
		ID           int64      `json:"id"`
		TargetType   string     `json:"target_type"`
		TargetLabel  string     `json:"target_label"`
		TargetID     int64      `json:"target_id"`
		Field        string     `json:"field"`
		URL          string     `json:"url"`
		AuthorID     *int64     `json:"author_id"`
		Excerpt      string     `json:"excerpt"`
		FullText     string     `json:"full_text,omitempty"`
		TextHash     string     `json:"text_hash"`
		Risk         string     `json:"risk"`
		Categories   []string   `json:"categories"`
		Reason       string     `json:"reason"`
		Quote        string     `json:"quote"`
		Status       string     `json:"status"`
		ReviewedBy   *int64     `json:"reviewed_by"`
		ReviewedAt   *time.Time `json:"reviewed_at"`
		HandlingNote string     `json:"handling_note"`
		CheckedAt    *time.Time `json:"checked_at"`
		NotifiedAt   *time.Time `json:"notified_at"`
		Attempts     int        `json:"attempts"`
		LastError    string     `json:"last_error"`
		FailedAt     *time.Time `json:"failed_at"`
		CreatedAt    time.Time  `json:"created_at"`
	}
	ModListInput struct {
		All                      bool
		Status, Risk, TargetType string
		SinceDays, Page          int
	}
	ModListResult struct {
		api.PageOut[*ModItem]
		Enabled   bool   `json:"enabled"`
		Waiting   int    `json:"waiting"`
		Failed    int    `json:"failed"`
		LastError string `json:"last_error"`
	}
	ModHistoryRow struct {
		ID        int64  `json:"id"`
		ActorName string `json:"actor_name"`
		Result    string `json:"result"`
		Note      string `json:"note"`
		CreatedAt string `json:"created_at"`
	}
	ModDetail struct {
		HistoryRows   []ModHistoryRow  `json:"history_rows"`
		Item          *ModItem         `json:"item"`
		AuthorFlags   int              `json:"author_flags"`
		AuthorProblem string           `json:"author_problem"`
		History       []api.AuditEntry `json:"history"`
	}
	ModItemOut struct {
		Item *ModItem `json:"item"`
	}
	BackupPage      = api.Current[BackupValues]
	BackupPatchIn   = api.BodyPatchFor[BackupChanges]
	BackupReceipt   = api.PatchOut[BackupValues]
	TestEmailOut    = api.ActionOut
	SiteSettingsDTO struct {
		MaxGameAccounts         int               `json:"max_game_accounts"`
		ModerationImageEnabled  bool              `json:"moderation_image_enabled"`
		ID                      int64             `json:"id"`
		SiteDescription         string            `json:"site_description"`
		FromName                string            `json:"from_name"`
		EmailSubjectPrefix      string            `json:"email_subject_prefix"`
		SmtpHost                string            `json:"smtp_host"`
		SmtpPort                int               `json:"smtp_port"`
		SmtpSecurity            string            `json:"smtp_security"`
		SmtpUsername            string            `json:"smtp_username"`
		HasSmtpPassword         bool              `json:"has_smtp_password"`
		FromAddress             string            `json:"from_address"`
		FoundedOn               string            `json:"founded_on"`
		DefaultShareImageID     *int64            `json:"default_share_image_id"`
		HeroImageID             *int64            `json:"hero_image_id"`
		BannerNewsID            *int64            `json:"banner_news_id"`
		BannerTournamentsID     *int64            `json:"banner_tournaments_id"`
		BannerMembersID         *int64            `json:"banner_members_id"`
		ImageTitles             map[string]string `json:"image_titles"`
		QQGroupURL              string            `json:"qq_group_url"`
		TournamentReminderHours int               `json:"tournament_reminder_hours"`
		ModerationEnabled       bool              `json:"moderation_enabled"`
		ModerationConfigured    bool              `json:"moderation_configured"`
		ModerationProvider      string            `json:"moderation_provider"`
		HasModerationAPIKey     bool              `json:"has_moderation_api_key"`
		ModerationBaseURL       string            `json:"moderation_base_url"`
		ModerationModel         string            `json:"moderation_model"`
		ModerationMaxTokens     int               `json:"moderation_max_tokens"`
		ModerationTimeoutSecs   int               `json:"moderation_timeout_seconds"`
		ModerationExtraParams   string            `json:"moderation_extra_params"`
		ModerationDailyLimit    int               `json:"moderation_daily_limit"`
		ModerationNotifyEmail   string            `json:"moderation_notify_email"`
		Version                 int64             `json:"version"`
		UpdatedAt               string            `json:"updated_at"`
	}
	SettingsChanges struct {
		MaxGameAccounts         *int    `json:"max_game_accounts,omitempty"`
		ModerationImageEnabled  *bool   `json:"moderation_image_enabled,omitempty"`
		SiteDescription         *string `json:"site_description,omitempty"`
		FromName                *string `json:"from_name,omitempty"`
		EmailSubjectPrefix      *string `json:"email_subject_prefix,omitempty"`
		SmtpHost                *string `json:"smtp_host,omitempty"`
		SmtpPort                *int    `json:"smtp_port,omitempty"`
		SmtpSecurity            *string `json:"smtp_security,omitempty"`
		SmtpUsername            *string `json:"smtp_username,omitempty"`
		FromAddress             *string `json:"from_address,omitempty"`
		FoundedOn               *string `json:"founded_on,omitempty"`
		DefaultShareImageID     *int64  `json:"default_share_image_id,omitempty"`
		HeroImageID             *int64  `json:"hero_image_id,omitempty"`
		BannerNewsID            *int64  `json:"banner_news_id,omitempty"`
		BannerTournamentsID     *int64  `json:"banner_tournaments_id,omitempty"`
		BannerMembersID         *int64  `json:"banner_members_id,omitempty"`
		QQGroupURL              *string `json:"qq_group_url,omitempty"`
		TournamentReminderHours *int    `json:"tournament_reminder_hours,omitempty"`
		ModerationEnabled       *bool   `json:"moderation_enabled,omitempty"`
		ModerationProvider      *string `json:"moderation_provider,omitempty"`
		ModerationBaseURL       *string `json:"moderation_base_url,omitempty"`
		ModerationModel         *string `json:"moderation_model,omitempty"`
		ModerationMaxTokens     *int    `json:"moderation_max_tokens,omitempty"`
		ModerationTimeoutSecs   *int    `json:"moderation_timeout_seconds,omitempty"`
		ModerationExtraParams   *string `json:"moderation_extra_params,omitempty"`
		ModerationDailyLimit    *int    `json:"moderation_daily_limit,omitempty"`
		ModerationNotifyEmail   *string `json:"moderation_notify_email,omitempty"`
	}
	UpdateSettingsInput struct {
		BaseVersion           *int64           `json:"base_version,omitempty"`
		Changes               *SettingsChanges `json:"changes,omitempty"`
		SmtpPassword          *string          `json:"smtp_password,omitempty"`
		ClearSmtpPassword     *bool            `json:"clear_smtp_password,omitempty"`
		ModerationAPIKey      *string          `json:"moderation_api_key,omitempty"`
		ClearModerationAPIKey *bool            `json:"clear_moderation_api_key,omitempty"`
	}
	SettingsReceipt struct {
		Settings *SiteSettingsDTO `json:"settings"`
		api.OptPatchOut[SiteSettingsDTO]
	}
	BackupValues struct {
		Enabled            bool   `json:"enabled"`
		Endpoint           string `json:"endpoint"`
		Region             string `json:"region"`
		Bucket             string `json:"bucket"`
		Prefix             string `json:"prefix"`
		AccessKeyID        string `json:"access_key_id"`
		HasSecretAccessKey bool   `json:"has_secret_access_key"`
		RetentionDays      int    `json:"retention_days"`
	}
	BackupChanges struct {
		Enabled       *bool   `json:"enabled,omitempty"`
		Endpoint      *string `json:"endpoint,omitempty"`
		Region        *string `json:"region,omitempty"`
		Bucket        *string `json:"bucket,omitempty"`
		Prefix        *string `json:"prefix,omitempty"`
		AccessKeyID   *string `json:"access_key_id,omitempty"`
		RetentionDays *int    `json:"retention_days,omitempty"`
	}
	BackupSecretIn struct {
		SecretAccessKey string `json:"secret_access_key"`
		Clear           bool   `json:"clear"`
	}
	BackupSecretOut struct {
		HasSecretAccessKey bool   `json:"has_secret_access_key"`
		Version            int64  `json:"version"`
		Message            string `json:"message"`
	}
)

func modTruncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
func (s *Service) ModerationEnabled(ctx context.Context, q db.DBTX) bool {
	var e, c int
	return q.QueryRowContext(ctx, `SELECT moderation_enabled, moderation_configured FROM site_settings WHERE id = 1`).Scan(&e, &c) == nil && e == 1 && c == 1
}
func (s *Service) Submit(ctx context.Context, targetType string, targetID int64, field, text, url string, authorID int64) error {
	if text = strings.TrimSpace(text); text == "" || !s.ModerationEnabled(ctx, s.d.ReadPool()) {
		return nil
	}
	sum := sha256.Sum256([]byte(text))
	digest, excerpt, full, author, now := hex.EncodeToString(sum[:]), modTruncate(text, ModExcerptChars), api.If(modShortTypes[targetType], "", text), api.If[any](authorID > 0, authorID, nil), db.FormatUTC(time.Now().UTC())
	return s.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		var existing, stale int64
		if err := tx.QueryRowContext(txCtx, `SELECT id FROM moderation_items WHERE target_type=? AND target_id=? AND field=? AND text_hash=?`, targetType, targetID, field, digest).Scan(&existing); err == nil {
			return db.Exec(txCtx, tx, `DELETE FROM moderation_items WHERE target_type=? AND target_id=? AND field=? AND checked_at IS NULL AND text_hash<>?`, targetType, targetID, field, digest)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := tx.QueryRowContext(txCtx, `SELECT id FROM moderation_items WHERE target_type=? AND target_id=? AND field=? AND checked_at IS NULL ORDER BY created_at DESC,id DESC LIMIT 1`, targetType, targetID, field).Scan(&stale); err == nil {
			st := tx.Step(txCtx)
			st.Exec(`DELETE FROM moderation_items WHERE target_type=? AND target_id=? AND field=? AND checked_at IS NULL AND id<>?`, targetType, targetID, field, stale)
			st.Exec(`UPDATE moderation_items SET excerpt=?,url=?,author_id=?,full_text=?,text_hash=?,attempts=0,last_error='',failed_at=NULL WHERE id=?`, excerpt, url, author, full, digest, stale)
			return st.Err
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return db.Exec(txCtx, tx, `INSERT INTO moderation_items (target_type,target_id,field,url,author_id,excerpt,full_text,text_hash,risk,created_at) VALUES (?,?,?,?,?,?,?,?,'unknown',?)`, targetType, targetID, field, url, author, excerpt, full, digest, now)
	})
}
func scanModItem(sc db.Scanner) (*ModItem, error) {
	i, author, by, reviewed, checked, notified, failed, cats, created := ModItem{}, sql.NullInt64{}, sql.NullInt64{}, sql.NullString{}, sql.NullString{}, sql.NullString{}, sql.NullString{}, "", ""
	if err := sc.Scan(&i.ID, &i.TargetType, &i.TargetID, &i.Field, &i.URL, &author, &i.Excerpt, &i.FullText, &i.TextHash, &i.Risk, &cats, &i.Reason, &i.Quote, &i.Model, &i.Status, &by, &reviewed, &i.HandlingNote, &checked, &notified, &i.Attempts, &i.LastError, &failed, &created); err != nil {
		return nil, err
	}
	i.AuthorID, i.ReviewedBy = db.NullInt64(author), db.NullInt64(by)
	i.ReviewedAt, i.CheckedAt, i.NotifiedAt, i.FailedAt = db.NullTime(reviewed), db.NullTime(checked), db.NullTime(notified), db.NullTime(failed)
	i.CreatedAt, i.Categories, i.TargetLabel = db.MustTime(created), []string{}, modTargetLabels[i.TargetType]
	_ = json.Unmarshal([]byte(cats), &i.Categories)
	return &i, nil
}
func mustModItem(ctx context.Context, q db.DBTX, id int64) (*ModItem, error) {
	i, err := scanModItem(q.QueryRowContext(ctx, `SELECT `+modItemCols+` FROM moderation_items WHERE id = ?`, id))
	return i, api.Found(err, "记录不存在")
}
func fillModPeople(ctx context.Context, q db.DBTX, items []*ModItem) error {
	var ids []int64
	seen := map[int64]bool{}
	for _, it := range items {
		for _, id := range []*int64{it.AuthorID, it.ReviewedBy} {
			if id != nil && !seen[*id] {
				ids, seen[*id] = append(ids, *id), true
			}
		}
	}
	ph, args := db.InClause(ids)
	if ph == "" {
		return nil
	}
	names := map[int64]string{}
	if _, err := db.QueryAll(ctx, q, func(r db.Scanner) (id int64, err error) {
		var name string
		err = r.Scan(&id, &name)
		names[id] = name
		return
	}, `SELECT id,nickname FROM users WHERE id IN (`+ph+`)`, args...); err != nil {
		return err
	}
	for _, it := range items {
		if it.AuthorID != nil {
			it.AuthorName = names[*it.AuthorID]
		}
		if it.ReviewedBy != nil {
			it.ReviewerName = names[*it.ReviewedBy]
		}
	}
	return nil
}
func (s *Service) ListModeration(ctx *app.Ctx, in ModListInput) (*ModListResult, error) {
	if _, err := api.RequireCap(ctx, accounts.CapModerationReview); err != nil {
		return nil, err
	}
	rd, status := s.d.ReadPool(), api.If(in.Status == "" && !in.All, ModStatusPending, in.Status)
	where, args := []string{"risk <> 'none'"}, []any{}
	if in.SinceDays > 0 {
		where, args = append(where, "created_at >= ?"), append(args, db.FormatUTC(ctx.Now().UTC().Add(-time.Duration(in.SinceDays)*24*time.Hour)))
	}
	if status != "" {
		where, args = append(where, "status = ?"), append(args, status)
	}
	if status == ModStatusPending {
		where = append(where, "checked_at IS NOT NULL")
	}
	for _, f := range []struct{ col, v string }{{"risk", in.Risk}, {"target_type", in.TargetType}} {
		if f.v != "" {
			where, args = append(where, f.col+" = ?"), append(args, f.v)
		}
	}
	cond := strings.Join(where, " AND ")
	res := &ModListResult{PageOut: api.PageOut[*ModItem]{Items: []*ModItem{}, PageSize: ModSize, Page: max(in.Page, 1)}, Enabled: s.ModerationEnabled(ctx.Context, rd)}
	var err error
	db.Assign(&err, &res.Total, func() (int, error) {
		return db.Count(ctx.Context, rd, `SELECT COUNT(*) FROM moderation_items WHERE `+cond, args...)
	})
	db.Assign(&err, &res.Items, func() ([]*ModItem, error) {
		return db.QueryAll(ctx.Context, rd, func(sc db.Scanner) (*ModItem, error) {
			it, err := scanModItem(sc)
			if it != nil {
				it.FullText = ""
			}
			return it, err
		}, `SELECT `+modItemCols+` FROM moderation_items WHERE `+cond+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, append(args, ModSize, (res.Page-1)*ModSize)...)
	})
	db.Run(&err, func() error { return fillModPeople(ctx.Context, rd, res.Items) })
	db.Run(&err, func() error {
		return rd.QueryRowContext(ctx.Context, `SELECT COUNT(*), COALESCE(SUM(failed_at IS NOT NULL), 0) FROM moderation_items WHERE checked_at IS NULL`).Scan(&res.Waiting, &res.Failed)
	})
	if err == nil && res.Failed > 0 {
		_ = rd.QueryRowContext(ctx.Context, `SELECT last_error FROM moderation_items WHERE checked_at IS NULL AND failed_at IS NOT NULL ORDER BY failed_at DESC LIMIT 1`).Scan(&res.LastError)
	}
	return res, err
}
func modAuthorProblem(ctx context.Context, q db.DBTX, i *ModItem) (string, error) {
	if i.AuthorID == nil {
		return "这条内容没有作者（系统内容，或作者已注销），不能发信。", nil
	}
	active, email := 0, ""
	if err := q.QueryRowContext(ctx, `SELECT is_active, email FROM users WHERE id = ?`, *i.AuthorID).Scan(&active, &email); err != nil {
		return api.If(errors.Is(err, sql.ErrNoRows), "这条内容没有作者（系统内容，或作者已注销），不能发信。", ""), api.If(errors.Is(err, sql.ErrNoRows), nil, err)
	}
	return api.If(active != 1, "作者的账号已停用，不能发信。", api.If(strings.HasSuffix(email, ".invalid") || email == "", "作者没有邮箱，不能发信。", "")), nil
}
func (s *Service) GetModeration(ctx *app.Ctx, id int64) (*ModDetail, error) {
	if _, err := api.RequireCap(ctx, accounts.CapModerationReview); err != nil {
		return nil, err
	}
	rd := s.d.ReadPool()
	i, err := mustModItem(ctx.Context, rd, id)
	db.Run(&err, func() error { return fillModPeople(ctx.Context, rd, []*ModItem{i}) })
	if err != nil {
		return nil, err
	}
	d := &ModDetail{Item: i}
	if i.AuthorID != nil {
		db.Assign(&err, &d.AuthorFlags, func() (int, error) {
			return db.Count(ctx.Context, rd, `SELECT COUNT(*) FROM moderation_items WHERE author_id=? AND id<>? AND risk<>'none'`, *i.AuthorID, id)
		})
	}
	db.Assign(&err, &d.AuthorProblem, func() (string, error) { return modAuthorProblem(ctx.Context, rd, i) })
	db.Assign(&err, &d.History, func() ([]api.AuditEntry, error) { return api.AuditFor(ctx.Context, rd, "moderation_item", id) })
	db.Assign(&err, &d.HistoryRows, func() ([]ModHistoryRow, error) {
		return db.QueryAll(ctx.Context, rd, func(sc db.Scanner) (r ModHistoryRow, err error) {
			return r, sc.Scan(&r.ID, &r.ActorName, &r.Result, &r.Note, &r.CreatedAt)
		}, `SELECT a.id,COALESCE(u.nickname,'—'),COALESCE(json_extract(a.data,'$.result'),a.action),COALESCE(json_extract(a.data,'$.note'),''),a.created_at FROM audit_log a LEFT JOIN users u ON u.id=a.actor_id WHERE a.object_type='moderation_item' AND a.object_id=? ORDER BY a.created_at,a.id`, id)
	})
	return d, err
}
func (s *Service) handleModeration(ctx *app.Ctx, id int64, action, note string, clearMotto bool) (*ModItem, error) {
	v, err := api.RequireCap(ctx, accounts.CapModerationReview)
	if err != nil {
		return nil, err
	}
	status, ok := modHandleStatus[action]
	note, fe := strings.TrimSpace(note), api.FieldErrors{}
	if fe.AddIf(!ok, "action", "处置方式只能是 ok、handled 或 ignored。") || fe.AddIf(utf8.RuneCountInString(note) > ModNoteMax, "note", fmt.Sprintf("说明最多 %d 字。", ModNoteMax)) {
		return nil, fe.Err()
	}
	now := ctx.Now().UTC()
	var out *ModItem
	return out, s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		i, err := mustModItem(txCtx, tx, id)
		if err != nil {
			return err
		}
		st := tx.Step(txCtx)
		if clearMotto {
			if i.TargetType != TargetMotto {
				return api.Invalid("只有个人宣言记录能清空宣言。")
			}
			st.Exec(`UPDATE users SET motto='',version=version+1,updated_at=? WHERE id=?`, db.FormatUTC(now), i.TargetID)
		}
		st.Exec(`UPDATE moderation_items SET status=?,reviewed_by=?,reviewed_at=?,handling_note=? WHERE id=?`, status, v.ID, db.FormatUTC(now), note, id)
		st.Do(func() error {
			return api.Audit(txCtx, tx, v.ID, "moderation.handle", "moderation_item", id, map[string]any{"result": action, "note": note, "clear_motto": clearMotto}, now)
		})
		st.Do(func() (e error) { out, e = mustModItem(txCtx, tx, id); return })
		return st.Err
	})
}
func (s *Service) reviseModURL(i *ModItem) string {
	switch i.TargetType {
	case TargetNickname, TargetMotto:
		return s.siteURL + "/me/"
	case TargetArticle, TargetPage, TargetTournamentDesc:
		seg := map[string]string{TargetArticle: "articles", TargetPage: "pages", TargetTournamentDesc: "tournaments"}[i.TargetType]
		return fmt.Sprintf("%s/admin/%s/%d/", s.siteURL, seg, i.TargetID)
	case TargetComment:
		return api.If(strings.HasPrefix(i.URL, "/"), s.siteURL+i.URL, i.URL)
	}
	return ""
}
func (s *Service) AskModerationAuthor(ctx *app.Ctx, id int64, message string) (*ModItem, error) {
	v, err := api.RequireCap(ctx, accounts.CapModerationReview)
	if err != nil {
		return nil, err
	}
	message, fe := strings.TrimSpace(message), api.FieldErrors{}
	if fe.AddIf(message == "", "message", "写一段说明，告诉作者要改什么。") || fe.AddIf(utf8.RuneCountInString(message) > ModReviseMax, "message", fmt.Sprintf("说明最多 %d 字。", ModReviseMax)) {
		return nil, fe.Err()
	}
	now := ctx.Now().UTC()
	var out *ModItem
	return out, s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		i, err := mustModItem(txCtx, tx, id)
		if err != nil {
			return err
		}
		if p, err := modAuthorProblem(txCtx, tx, i); err != nil || p != "" {
			return api.ErrOr(err, api.NewErr(http.StatusConflict, "refused", p))
		}
		st := tx.Step(txCtx)
		var before int
		var nick, email string
		st.Count(&before, `SELECT COUNT(*) FROM audit_log WHERE object_type='moderation_item' AND object_id=? AND action='moderation.ask_author'`, id)
		st.Exec(`UPDATE moderation_items SET status='handled',handling_note='已发信要求作者修改',reviewed_by=?,reviewed_at=? WHERE id=?`, v.ID, db.FormatUTC(now), id)
		st.Do(func() error {
			return api.Audit(txCtx, tx, v.ID, "moderation.ask_author", "moderation_item", id, map[string]any{"result": "要求作者修改（已发信）", "note": message}, now)
		})
		st.Scan(`SELECT nickname, email FROM users WHERE id = ?`, []any{*i.AuthorID}, &nick, &email)
		if st.Err != nil {
			return st.Err
		}
		kind := modTargetLabels[i.TargetType]
		noun, quote := api.If(modReviseNouns[i.TargetType] != "", modReviseNouns[i.TargetType], kind), api.If(i.Quote != "", i.Quote, i.Excerpt)
		l := mail.Letter{Subject: "请修改你的" + noun, Lead: fmt.Sprintf("社区的管理员看过你发布的一条%s，请你按下面的说明修改。", noun), Facts: [][2]string{{"内容类型", kind}, {"内容片段", modTruncate(quote, 200)}}, Paragraphs: []string{"管理员的说明：" + message, "改完保存就行，不用回复这封邮件。"}, Reason: "你收到这封邮件，是因为你在社区发布的内容需要修改。", Notice: api.If(before > 0, fmt.Sprintf("关于这条%s，之前已经发过 %d 次修改提醒，这次可能有修改，请以这封为准。", noun, before), "")}
		if link := s.reviseModURL(i); link != "" {
			l.Action = []string{"去修改", link}
		}
		if _, err := mail.Send(txCtx, tx, nil, s.siteURL, l, []mail.Person{{Address: email, Name: nick}}, now); err != nil {
			return err
		}
		out, err = mustModItem(txCtx, tx, id)
		return err
	})
}
func (s *Service) CleanupModeration(ctx context.Context, now time.Time) (int, error) {
	cutoff := db.FormatUTC(now.Add(-ModKeepDays * 24 * time.Hour))
	var n int64
	return int(n), s.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) (err error) {
		n, err = db.ExecRows(txCtx, tx, `DELETE FROM moderation_items WHERE status <> 'pending' AND ((reviewed_at IS NOT NULL AND reviewed_at < ?) OR (reviewed_at IS NULL AND created_at < ?))`, cutoff, cutoff)
		return err
	})
}
func validWebURL(raw string, httpsOnly, bareHost bool) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", true
	}
	p, err := url.Parse(s)
	if err != nil || p.Hostname() == "" || p.User != nil || (p.Scheme != "https" && (httpsOnly || p.Scheme != "http")) {
		return s, false
	}
	return s, !bareHost || (p.RawQuery == "" && p.Fragment == "" && (p.Path == "" || p.Path == "/"))
}
func (s *Service) GetSettings(ctx context.Context) (*SiteSettingsDTO, error) {
	return s.getSettingsWith(ctx, s.d.ReadPool())
}
func (s *Service) getSettingsWith(ctx context.Context, q db.DBTX) (*SiteSettingsDTO, error) {
	dto, smtpPass, modKey, modEn, modCfg := SiteSettingsDTO{}, "", "", 0, 0
	var defShare, hero, bNews, bTourn, bMemb sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT max_game_accounts,moderation_image_enabled,id,site_description,from_name,email_subject_prefix,smtp_host,smtp_port,smtp_security,smtp_username,smtp_password,from_address,founded_on,default_share_image_id,hero_image_id,banner_news_id,banner_tournaments_id,banner_members_id,qq_group_url,tournament_reminder_hours,moderation_enabled,moderation_configured,moderation_provider,moderation_api_key,moderation_base_url,moderation_model,moderation_max_tokens,moderation_timeout_seconds,moderation_extra_params,moderation_daily_limit,moderation_notify_email,version,updated_at FROM site_settings WHERE id=1`).Scan(&dto.MaxGameAccounts, &dto.ModerationImageEnabled, &dto.ID, &dto.SiteDescription, &dto.FromName, &dto.EmailSubjectPrefix, &dto.SmtpHost, &dto.SmtpPort, &dto.SmtpSecurity, &dto.SmtpUsername, &smtpPass, &dto.FromAddress, &dto.FoundedOn, &defShare, &hero, &bNews, &bTourn, &bMemb, &dto.QQGroupURL, &dto.TournamentReminderHours, &modEn, &modCfg, &dto.ModerationProvider, &modKey, &dto.ModerationBaseURL, &dto.ModerationModel, &dto.ModerationMaxTokens, &dto.ModerationTimeoutSecs, &dto.ModerationExtraParams, &dto.ModerationDailyLimit, &dto.ModerationNotifyEmail, &dto.Version, &dto.UpdatedAt); err != nil {
		return nil, fmt.Errorf("读取全站设置失败: %w", err)
	}
	dto.HasSmtpPassword, dto.HasModerationAPIKey, dto.ModerationEnabled, dto.ModerationConfigured = smtpPass != "", modKey != "", modEn != 0, modCfg != 0
	dto.DefaultShareImageID, dto.HeroImageID = db.NullInt64(defShare), db.NullInt64(hero)
	dto.BannerNewsID, dto.BannerTournamentsID, dto.BannerMembersID, dto.ImageTitles = db.NullInt64(bNews), db.NullInt64(bTourn), db.NullInt64(bMemb), map[string]string{}
	_, err := db.QueryAll(ctx, q, func(r db.Scanner) (id int64, err error) {
		var title string
		err = r.Scan(&id, &title)
		dto.ImageTitles[fmt.Sprint(id)] = title
		return
	}, `SELECT id,title FROM images WHERE id IN (?,?,?,?,?)`, defShare, hero, bNews, bTourn, bMemb)
	return &dto, err
}
func (s *Service) patchSettingsFields(ctx *app.Ctx, base *int64, ch SettingsChanges) (*SettingsReceipt, error) {
	if _, err := api.RequireSuper(ctx); err != nil || base == nil || *base < 1 {
		return nil, api.ErrOr(err, api.Invalid("保存版本无效，请重新打开页面。"))
	}
	now := ctx.Now().UTC()
	receipt := &SettingsReceipt{OptPatchOut: api.OptPatchOut[SiteSettingsDTO]{Saved: []string{}, Fields: map[string][]string{}, SavedAt: now}}
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		cur, err := s.getSettingsWith(txCtx, tx)
		if err != nil || cur.Version != *base {
			return api.ErrOr(err, api.Stale(api.Current[*SiteSettingsDTO]{Version: cur.Version, Values: cur}))
		}
		sets, args := []string(nil), []any(nil)
		set := func(f string, v any) {
			sets, args, receipt.Saved = append(sets, f+"=?"), append(args, v), append(receipt.Saved, f)
		}
		rej := func(f, m string) { receipt.Fields[f] = []string{m} }
		strLim := func(f string, v *string, lim int) {
			if v != nil {
				if norm := strings.TrimSpace(*v); utf8.RuneCountInString(norm) > lim {
					rej(f, fmt.Sprintf("最多 %d 个字符。", lim))
				} else {
					set(f, norm)
				}
			}
		}
		intLim := func(f string, v *int, lo, hi int) {
			if v != nil {
				if *v < lo || *v > hi {
					rej(f, fmt.Sprintf("请输入 %d 到 %d 之间的整数。", lo, hi))
				} else {
					set(f, *v)
				}
			}
		}
		emailOpt := func(f string, v *string) {
			if v != nil {
				if norm := strings.TrimSpace(*v); norm != "" {
					if a, err := stdmail.ParseAddress(norm); err != nil || a.Address != norm {
						rej(f, "请输入有效的邮箱地址。")
						return
					}
					set(f, norm)
				} else {
					set(f, "")
				}
			}
		}
		imgOpt := func(f string, v *int64) {
			if v != nil && *v <= 0 {
				set(f, nil)
			} else if v != nil {
				if ex, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM images WHERE id=?`, *v); err != nil || ex != 1 {
					rej(f, "图片不存在，请重新选择。")
				} else {
					set(f, *v)
				}
			}
		}
		strLim("site_description", ch.SiteDescription, 500)
		strLim("from_name", ch.FromName, 100)
		strLim("email_subject_prefix", ch.EmailSubjectPrefix, 100)
		strLim("smtp_username", ch.SmtpUsername, 254)
		strLim("moderation_provider", ch.ModerationProvider, 64)
		strLim("moderation_model", ch.ModerationModel, 128)
		intLim("smtp_port", ch.SmtpPort, 1, 65535)
		intLim("max_game_accounts", ch.MaxGameAccounts, 0, 2147483647)
		intLim("tournament_reminder_hours", ch.TournamentReminderHours, 0, 8760)
		intLim("moderation_max_tokens", ch.ModerationMaxTokens, 1, 100000)
		intLim("moderation_timeout_seconds", ch.ModerationTimeoutSecs, 1, 300)
		intLim("moderation_daily_limit", ch.ModerationDailyLimit, 0, 100000)
		emailOpt("from_address", ch.FromAddress)
		emailOpt("moderation_notify_email", ch.ModerationNotifyEmail)
		if ch.SmtpHost != nil {
			if h := strings.TrimSpace(*ch.SmtpHost); strings.ContainsAny(h, "/\\\r\n\t ") {
				rej("smtp_host", "请输入服务器域名，不要填写网址或空格。")
			} else {
				set("smtp_host", h)
			}
		}
		if ch.SmtpSecurity != nil {
			if slices.Contains([]string{"ssl", "tls", "none", "starttls"}, *ch.SmtpSecurity) {
				set("smtp_security", *ch.SmtpSecurity)
			} else {
				rej("smtp_security", "请选择有效的连接安全方式。")
			}
		}
		if ch.FoundedOn != nil {
			if d := strings.TrimSpace(*ch.FoundedOn); d != "" && func() bool { _, e := time.Parse("2006-01-02", d); return e != nil }() {
				rej("founded_on", "请输入有效的成立日期。")
			} else {
				set("founded_on", strings.TrimSpace(*ch.FoundedOn))
			}
		}
		if ch.QQGroupURL != nil {
			if a, ok := validWebURL(*ch.QQGroupURL, true, false); !ok {
				rej("qq_group_url", "QQ 群链接必须是有效的 https:// 地址。")
			} else {
				set("qq_group_url", a)
			}
		}
		imgOpt("default_share_image_id", ch.DefaultShareImageID)
		imgOpt("hero_image_id", ch.HeroImageID)
		imgOpt("banner_news_id", ch.BannerNewsID)
		imgOpt("banner_tournaments_id", ch.BannerTournamentsID)
		imgOpt("banner_members_id", ch.BannerMembersID)
		if ch.ModerationImageEnabled != nil {
			set("moderation_image_enabled", *ch.ModerationImageEnabled)
		}
		if ch.ModerationEnabled != nil {
			set("moderation_enabled", *ch.ModerationEnabled)
		}
		if ch.ModerationBaseURL != nil {
			if a, ok := validWebURL(*ch.ModerationBaseURL, false, false); !ok {
				rej("moderation_base_url", "请输入有效的接口地址。")
			} else {
				set("moderation_base_url", a)
				set("moderation_configured", db.BoolInt(cur.HasModerationAPIKey || a != ""))
			}
		}
		if ch.ModerationExtraParams != nil {
			raw, obj := strings.TrimSpace(*ch.ModerationExtraParams), map[string]json.RawMessage{}
			if len(raw) > 10000 || (raw != "" && (json.Unmarshal([]byte(raw), &obj) != nil || obj == nil)) {
				rej("moderation_extra_params", "请填写 JSON 对象，或留空。")
			} else {
				set("moderation_extra_params", raw)
			}
		}
		if len(sets) > 0 {
			sets, args = append(sets, "version=version+1", "updated_at=?"), append(args, db.FormatUTC(now))
			if err := db.Exec(txCtx, tx, `UPDATE site_settings SET `+strings.Join(sets, ",")+` WHERE id=1`, args...); err != nil {
				return err
			}
			sort.Strings(receipt.Saved)
			if err := api.Audit(txCtx, tx, ctx.Viewer.ID, "site_settings.update", "site_settings", 1, map[string]any{"fields": receipt.Saved}, now); err != nil {
				return err
			}
		}
		vals, err := s.getSettingsWith(txCtx, tx)
		receipt.Version, receipt.Values, receipt.Settings = vals.Version, vals, vals
		return err
	})
	if len(receipt.Fields) == 0 {
		receipt.Fields = nil
	}
	return receipt, err
}
func (s *Service) UpdateSettings(ctx *app.Ctx, in UpdateSettingsInput) (*SiteSettingsDTO, error) {
	if _, err := api.RequireSuper(ctx); err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var curPass, curModKey, curModBase, newPass, newModKey string
		st := tx.Step(txCtx)
		st.Scan(`SELECT smtp_password, moderation_api_key, moderation_base_url FROM site_settings WHERE id=1`, []any{}, &curPass, &curModKey, &curModBase)
		encSecret := func(cur string, clear *bool, next *string) (string, error) {
			if clear != nil && *clear {
				return "", nil
			}
			if next != nil && *next != "" {
				return crypto.Encrypt(s.fieldKey, *next)
			}
			return cur, nil
		}
		st.Do(func() (err error) { newPass, err = encSecret(curPass, in.ClearSmtpPassword, in.SmtpPassword); return })
		st.Do(func() (err error) {
			newModKey, err = encSecret(curModKey, in.ClearModerationAPIKey, in.ModerationAPIKey)
			return
		})
		st.Exec(`UPDATE site_settings SET updated_at=?,version=version+1,smtp_password=?,moderation_api_key=?,moderation_configured=? WHERE id=1`, db.FormatUTC(now), newPass, newModKey, db.BoolInt(newModKey != "" || curModBase != ""))
		st.Do(func() error {
			raw, _ := json.Marshal(in)
			m, names := map[string]json.RawMessage{}, []string{}
			_ = json.Unmarshal(raw, &m)
			for k := range m {
				names = append(names, k)
			}
			return api.Audit(txCtx, tx, ctx.Viewer.ID, "site_settings.update", "site_settings", 1, map[string]any{"fields": names}, now)
		})
		return st.Err
	}); err != nil {
		return nil, err
	}
	return s.GetSettings(ctx.Context)
}
func (s *Service) MailConfig(ctx context.Context, fallback mail.SMTP) (mail.SMTP, error) {
	var cfg mail.SMTP
	var enc string
	if err := s.d.ReadPool().QueryRowContext(ctx, `SELECT smtp_host,smtp_port,smtp_security,smtp_username,smtp_password,from_address,from_name,email_subject_prefix FROM site_settings WHERE id=1`).Scan(&cfg.Host, &cfg.Port, &cfg.Security, &cfg.Username, &enc, &cfg.FromAddr, &cfg.FromName, &cfg.Prefix); err != nil {
		return mail.SMTP{}, err
	}
	if cfg.Host == "" && cfg.FromAddr == "" {
		return fallback, nil
	}
	if enc != "" {
		var err error
		if cfg.Password, err = crypto.Decrypt(s.fieldKey, enc); err != nil {
			return mail.SMTP{}, fmt.Errorf("无法解密已保存的 SMTP 密码，请重新保存密钥。")
		}
	}
	cfg.Security = api.If(strings.EqualFold(cfg.Security, "tls"), "starttls", api.If(cfg.Security == "none", "plain", cfg.Security))
	cfg.Allowlist, cfg.Timeout = fallback.Allowlist, fallback.Timeout
	return cfg, nil
}
func (s *Service) SendTestEmail(ctx *app.Ctx) (string, error) {
	if _, err := api.RequireSuper(ctx); err != nil {
		return "", err
	}
	cfg, err := s.MailConfig(ctx.Context, mail.SMTP{Timeout: 15 * time.Second})
	if err != nil || cfg.Host == "" || cfg.FromAddr == "" || ctx.Viewer.Email == "" {
		return "", api.ErrOr(err, errors.New(api.If(cfg.Host == "" || cfg.FromAddr == "", "后台尚未配置 SMTP 服务器或发件地址，请先在全站设置中填写并保存。", "当前账号没有绑定邮箱，无法发送测试邮件。")))
	}
	skipped, err := mail.Deliver(ctx.Context, cfg, mail.Letter{Subject: "测试邮件", Lead: "这是一封来自 SJTU-OW 管理后台的测试邮件。看到这封信说明网站的 SMTP 发信配置一切正常。", Paragraphs: []string{"测试时间：" + ctx.Now().In(shLoc).Format("2006-01-02 15:04:05")}}, mail.Person{Name: ctx.Viewer.Nickname, Address: ctx.Viewer.Email}, s.siteURL, ctx.Now())
	if err != nil {
		return "", fmt.Errorf("发信失败：%w", err)
	}
	return fmt.Sprintf("测试邮件已成功发送到 %s。", ctx.Viewer.Email), api.If[error](skipped, errors.New("由于邮箱白名单限制，测试邮件被跳过未发送。"), nil)
}
func (s *Service) getBackupWith(ctx context.Context, q db.DBTX) (*BackupPage, string, error) {
	var p BackupPage
	var secret string
	err := q.QueryRowContext(ctx, `SELECT version,enabled,endpoint,region,bucket,prefix,access_key_id,secret_access_key,retention_days FROM backup_settings WHERE id=1`).Scan(&p.Version, &p.Values.Enabled, &p.Values.Endpoint, &p.Values.Region, &p.Values.Bucket, &p.Values.Prefix, &p.Values.AccessKeyID, &secret, &p.Values.RetentionDays)
	p.Values.HasSecretAccessKey = secret != ""
	return &p, secret, err
}
func (s *Service) patchBackup(ctx *app.Ctx, in BackupPatchIn) (*BackupReceipt, error) {
	if _, err := api.RequireSuper(ctx); err != nil || in.BaseVersion < 1 {
		return nil, api.ErrOr(err, api.Invalid("保存版本无效。"))
	}
	now := ctx.Now().UTC()
	receipt := &BackupReceipt{Saved: []string{}, Fields: map[string][]string{}, SavedAt: now}
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		cur, _, err := s.getBackupWith(txCtx, tx)
		if err != nil || cur.Version != in.BaseVersion {
			return api.ErrOr(err, api.Stale(cur))
		}
		vals, sets, args := cur.Values, []string{}, []any{}
		set := func(f string, v any) {
			sets, args, receipt.Saved = append(sets, f+"=?"), append(args, v), append(receipt.Saved, f)
		}
		rej := func(f, m string) { receipt.Fields[f] = []string{m} }
		strField := func(f string, v *string, lim int, dst *string) {
			if v != nil {
				if norm := strings.TrimSpace(*v); utf8.RuneCountInString(norm) > lim || strings.ContainsAny(norm, "\x00\r\n") {
					rej(f, fmt.Sprintf("最多 %d 个字符，不能包含换行。", lim))
				} else {
					*dst = norm
					set(f, norm)
				}
			}
		}
		strField("region", in.Changes.Region, 32, &vals.Region)
		strField("bucket", in.Changes.Bucket, 64, &vals.Bucket)
		strField("access_key_id", in.Changes.AccessKeyID, 128, &vals.AccessKeyID)
		if in.Changes.Endpoint != nil {
			if ep, ok := validWebURL(*in.Changes.Endpoint, true, true); !ok {
				rej("endpoint", "请填写不带路径、参数的 HTTPS 对象存储地址。")
			} else {
				vals.Endpoint = ep
				set("endpoint", ep)
			}
		}
		if in.Changes.Prefix != nil {
			if p, err := crypto.NormalizeStoragePrefix(*in.Changes.Prefix); err != nil {
				rej("prefix", err.Error())
			} else {
				vals.Prefix = p
				set("prefix", p)
			}
		}
		if in.Changes.RetentionDays != nil {
			if *in.Changes.RetentionDays < 1 || *in.Changes.RetentionDays > 365 {
				rej("retention_days", "保留天数必须在 1 到 365 之间。")
			} else {
				vals.RetentionDays = *in.Changes.RetentionDays
				set("retention_days", vals.RetentionDays)
			}
		}
		if in.Changes.Enabled != nil {
			if *in.Changes.Enabled && (vals.Endpoint == "" || vals.Bucket == "" || vals.AccessKeyID == "" || !vals.HasSecretAccessKey) {
				rej("enabled", "请先保存地址、存储桶和访问密钥，再开启异地备份。")
			} else {
				vals.Enabled = *in.Changes.Enabled
				set("enabled", vals.Enabled)
			}
		}
		if len(sets) > 0 {
			sets, args = append(sets, "version=version+1", "updated_at=?"), append(args, db.FormatUTC(now))
			if err := errors.Join(db.Exec(txCtx, tx, `UPDATE backup_settings SET `+strings.Join(sets, ",")+` WHERE id=1`, args...), api.Audit(txCtx, tx, ctx.Viewer.ID, "backup_settings.update", "backup_settings", 1, map[string]any{"fields": receipt.Saved}, now)); err != nil {
				return err
			}
		}
		latest, _, err := s.getBackupWith(txCtx, tx)
		receipt.Version, receipt.Values = latest.Version, latest.Values
		return err
	})
	if len(receipt.Fields) == 0 {
		receipt.Fields = nil
	}
	return receipt, err
}
func (s *Service) StorageConfig(ctx context.Context) (crypto.StorageConfig, bool, int, error) {
	page, enc, err := s.getBackupWith(ctx, s.d.ReadPool())
	if err != nil {
		return crypto.StorageConfig{}, false, 0, err
	}
	secret := ""
	if enc != "" {
		if secret, err = crypto.Decrypt(s.fieldKey, enc); err != nil {
			return crypto.StorageConfig{}, false, 0, fmt.Errorf("无法解密对象存储密钥")
		}
	}
	return crypto.StorageConfig{Endpoint: page.Values.Endpoint, Region: page.Values.Region, Bucket: page.Values.Bucket, Prefix: page.Values.Prefix, AccessKeyID: page.Values.AccessKeyID, SecretAccessKey: secret}, page.Values.Enabled, page.Values.RetentionDays, nil
}
func (m *Module) registerSettingsAndModeration(r *api.Registry) {
	modGate, modNav, setNav := api.Cap(accounts.CapModerationReview), api.Nav("review", "moderation"), api.Nav("settings", "site")
	api.Get(r, "/api/admin/moderation", modGate, func(ctx *app.Ctx, in struct {
		All        bool   `query:"all"`
		Status     string `query:"status"`
		Risk       string `query:"risk"`
		TargetType string `query:"target_type"`
		Since      int    `query:"since"`
		Page       int    `query:"page"`
	}) (*ModListResult, error) {
		return m.svc.ListModeration(ctx, ModListInput{All: in.All, Status: in.Status, Risk: in.Risk, TargetType: in.TargetType, SinceDays: in.Since, Page: in.Page})
	}, modNav)
	api.Get(r, "/api/admin/moderation/{id}", modGate, func(ctx *app.Ctx, in api.IDIn) (*ModDetail, error) { return m.svc.GetModeration(ctx, int64(in.ID)) }, modNav)
	api.Post(r, "/api/admin/moderation/{id}/handle", modGate, func(ctx *app.Ctx, in struct {
		ClearMotto bool   `json:"clear_motto,omitempty"`
		ID         api.ID `path:"id"`
		Action     string `json:"action"`
		Note       string `json:"note"`
	}) (ModItemOut, error) {
		i, err := m.svc.handleModeration(ctx, int64(in.ID), in.Action, in.Note, in.ClearMotto)
		return ModItemOut{Item: i}, err
	}, modNav, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/moderation/{id}/ask-author", modGate, func(ctx *app.Ctx, in struct {
		ID      api.ID `path:"id"`
		Message string `json:"message"`
	}) (ModItemOut, error) {
		i, err := m.svc.AskModerationAuthor(ctx, int64(in.ID), in.Message)
		return ModItemOut{Item: i}, err
	}, modNav, api.NoLimit("后台，有能力的门"))
	api.Get(r, "/api/admin/settings/backup", api.Superuser, func(ctx *app.Ctx, _ struct{}) (*BackupPage, error) {
		p, _, err := m.svc.getBackupWith(ctx.Context, m.svc.d.ReadPool())
		return p, err
	}, setNav)
	api.Patch(r, "/api/admin/settings/backup", api.Superuser, m.svc.patchBackup, setNav, api.NoLimit("超管版本化自动保存"))
	api.Post(r, "/api/admin/settings/backup/secret", api.Superuser, func(ctx *app.Ctx, in BackupSecretIn) (*BackupSecretOut, error) {
		if _, err := api.RequireSuper(ctx); err != nil || len(in.SecretAccessKey) > 4096 || strings.ContainsAny(in.SecretAccessKey, "\r\n\x00") {
			return nil, api.ErrOr(err, api.FieldErr("secret_access_key", "密钥格式无效。"))
		}
		var out BackupSecretOut
		return &out, m.svc.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
			page, cur, err := m.svc.getBackupWith(txCtx, tx)
			if err != nil {
				return err
			}
			secret := api.If(in.Clear, "", cur)
			if !in.Clear && in.SecretAccessKey != "" {
				if secret, err = crypto.Encrypt(m.svc.fieldKey, in.SecretAccessKey); err != nil {
					return fmt.Errorf("加密备份密钥失败：%w", err)
				}
			}
			if secret != cur {
				now := ctx.Now().UTC()
				if err := errors.Join(db.Exec(txCtx, tx, `UPDATE backup_settings SET secret_access_key=?,version=version+1,enabled=CASE WHEN ?='' THEN 0 ELSE enabled END,updated_at=? WHERE id=1`, secret, secret, db.FormatUTC(now)), api.Audit(txCtx, tx, ctx.Viewer.ID, "backup_settings.secret", "backup_settings", 1, map[string]bool{"cleared": in.Clear, "set": !in.Clear && in.SecretAccessKey != ""}, now)); err != nil {
					return err
				}
				page.Version++
			}
			out = BackupSecretOut{HasSecretAccessKey: secret != "", Version: page.Version, Message: "访问密钥已保存。"}
			return nil
		})
	}, setNav, api.NoLimit("超管显式只写密钥"))
	api.Post(r, "/api/admin/settings/test-storage", api.Superuser, func(ctx *app.Ctx, _ struct{}) (TestEmailOut, error) {
		cfg, _, _, err := m.svc.StorageConfig(ctx.Context)
		if err != nil {
			return TestEmailOut{}, err
		}
		client, err := crypto.NewStorage(cfg, nil)
		if err != nil {
			return TestEmailOut{}, api.Invalid(err.Error())
		}
		dl, cancel := context.WithTimeout(ctx.Context, 60*time.Second)
		defer cancel()
		if err := client.Probe(dl); err != nil {
			return TestEmailOut{}, api.Invalid(err.Error())
		}
		return TestEmailOut{Result: "ok", Message: "对象存储测试成功：已写入、读取并删除测试文件。"}, nil
	}, setNav, api.NoLimit("超管测试保存的对象存储设置"))
	api.Get(r, "/api/admin/settings", api.Superuser, func(ctx *app.Ctx, _ struct{}) (out struct {
		Settings *SiteSettingsDTO `json:"settings"`
	}, err error) {
		out.Settings, err = m.svc.GetSettings(ctx.Context)
		return
	}, setNav)
	api.Patch(r, "/api/admin/settings", api.Superuser, func(ctx *app.Ctx, in UpdateSettingsInput) (SettingsReceipt, error) {
		if in.Changes != nil {
			res, err := m.svc.patchSettingsFields(ctx, in.BaseVersion, *in.Changes)
			if res == nil {
				return SettingsReceipt{}, err
			}
			return *res, err
		}
		s, err := m.svc.UpdateSettings(ctx, in)
		if err != nil {
			return SettingsReceipt{}, err
		}
		return SettingsReceipt{Settings: s, OptPatchOut: api.OptPatchOut[SiteSettingsDTO]{Version: s.Version, Saved: []string{}, SavedAt: ctx.Now().UTC()}}, nil
	}, setNav, api.NoLimit("超管修改设置"))
	api.Post(r, "/api/admin/settings/test-email", api.Superuser, func(ctx *app.Ctx, _ struct{}) (TestEmailOut, error) {
		msg, err := m.svc.SendTestEmail(ctx)
		return TestEmailOut{Result: "ok", Message: msg}, err
	}, setNav, api.NoLimit("超管测试发信"))
}
