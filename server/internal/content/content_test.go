package content

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type manualClock struct{ t time.Time }

func (m *manualClock) Now() time.Time      { return m.t }
func (m *manualClock) Add(d time.Duration) { m.t = m.t.Add(d) }

func newEnv(t *testing.T) (*db.DB, *Service, *Module, *manualClock) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "content.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	clk := &manualClock{t: time.Date(2026, 10, 10, 10, 0, 0, 0, time.UTC)}
	nowStr := db.FormatUTC(clk.t)
	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		s := tx.Step(ctx)
		for _, u := range []struct {
			id    int64
			mail  string
			nick  string
			super int
		}{{1, "u1@sjtu.edu.cn", "投稿员", 0}, {2, "u2@sjtu.edu.cn", "另一成员", 0}, {3, "ed@sjtu.edu.cn", "总编", 1}} {
			s.Exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,is_superuser,created_at,updated_at)
				VALUES (?,?,?,'hash',?,1,?,?,?,1,?,?,?)`, u.id, u.mail, u.mail, u.nick, nowStr, nowStr, nowStr, u.super, nowStr, nowStr)
		}
		s.Exec(`INSERT INTO article_categories (id,name,slug,description,sort_order,allow_submission,version,created_at,updated_at)
			VALUES (1,'公告','notice','通知',1,0,1,?,?),(2,'攻略','guide','玩家投稿',2,1,1,?,?)`, nowStr, nowStr, nowStr, nowStr)
		s.Exec(`INSERT INTO pages (id,kind,slug,title,live,is_public,created_at,updated_at)
			VALUES (1,'news_index','news','新闻资讯',1,1,?,?),(2,'site_page','about','关于我们',1,1,?,?)`, nowStr, nowStr, nowStr, nowStr)
		s.Exec(`INSERT INTO news_index (page_id,intro) VALUES (1,'欢迎阅读 **交大守望** 资讯。')`)
		s.Exec(`INSERT INTO site_pages (page_id,body_md,body_html,body_plain) VALUES (2,'关于社团','<p>关于社团</p>','关于社团')`)
		return s.Err
	}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewStore(d), "https://ow.sjtu.edu.cn")
	mod := NewModule(svc)
	return d, svc, mod, clk
}

func viewerCtx(clk clock.Clock, id int64, super bool, roles []string, caps ...app.Cap) *app.Ctx {
	cm := map[app.Cap]struct{}{"admin.enter": {}}
	for _, c := range caps {
		cm[c] = struct{}{}
	}
	rm := map[string]struct{}{}
	for _, r := range roles {
		rm[r] = struct{}{}
	}
	return &app.Ctx{Context: context.Background(), Clock: clk, Viewer: &app.Viewer{ID: id, EmailVerified: true, Superuser: super, Roles: rm, Caps: cm}}
}

func TestSlugAutosaveLifecycleAndScheduledPublish(t *testing.T) {
	d, svc, _, clk := newEnv(t)
	if got := Slugify("admin"); got != "admin-article" {
		t.Fatalf("reserved slug=%s", got)
	}
	if got := Slugify("   !!!   "); got != "article" {
		t.Fatalf("empty slug=%s", got)
	}
	u1 := viewerCtx(clk, 1, false, nil)
	ed := viewerCtx(clk, 3, true, nil, CapArticlesEditAny, CapArticlesEditAuthor)

	closedCat := int64(1)
	if _, err := svc.CreateDraft(u1, CreateDraftInput{Title: "测试", CategoryID: &closedCat, BodyMD: "正文"}); err == nil {
		t.Fatal("contributor should not submit to closed category")
	}
	openCat := int64(2)
	draft, err := svc.CreateDraft(u1, CreateDraftInput{Title: "守望攻略", CategoryID: &openCat, Summary: "摘要", BodyMD: "## 一\n## 二\n## 三\n正文"})
	if err != nil {
		t.Fatal(err)
	}
	s1, err := svc.SaveDraft(u1, draft.ID, SaveDraftInput{BaseVersion: draft.Version, Changes: map[string]any{"summary": "新摘要", "slug": "custom"}})
	if err != nil || len(s1.Saved) != 1 || len(s1.Fields["slug"]) == 0 {
		t.Fatalf("partial save=%+v err=%v", s1, err)
	}
	if _, err := svc.SaveDraft(u1, draft.ID, SaveDraftInput{BaseVersion: draft.Version, Changes: map[string]any{"summary": "过期"}}); err == nil {
		t.Fatal("stale save should 409")
	}
	var revCount int
	_ = d.ReadPool().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM page_revisions WHERE page_id=?`, draft.ID).Scan(&revCount)
	if revCount != 1 {
		t.Fatalf("30-min reuse expected 1 revision, got %d", revCount)
	}
	clk.Add(31 * time.Minute)
	s2, err := svc.SaveDraft(u1, draft.ID, SaveDraftInput{BaseVersion: s1.Version, Changes: map[string]any{"body_md": "## 标题A\n## 标题B\n## 标题C\n正文内容"}})
	if err != nil {
		t.Fatal(err)
	}
	_ = d.ReadPool().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM page_revisions WHERE page_id=?`, draft.ID).Scan(&revCount)
	if revCount != 2 {
		t.Fatalf("after 31m expected 2 revisions, got %d", revCount)
	}
	// Editor clears author_id -> falls back to original owner (1), not editor (3)
	s3, err := svc.SaveDraft(ed, draft.ID, SaveDraftInput{BaseVersion: s2.Version, Changes: map[string]any{"author_id": nil}})
	if err != nil || s3.Values["author_id"] != int64(1) {
		t.Fatalf("author fallback=%+v err=%v", s3, err)
	}
	pub, err := svc.Publish(u1, draft.ID, PublishInput{BaseVersion: s3.Version})
	if err != nil || !pub.Live || !strings.Contains(pub.BodyHTML, "id=") {
		t.Fatalf("publish=%+v err=%v", pub, err)
	}

	// Schedule a future update while keeping live content intact, plus newer unapproved draft
	goLive := clk.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	expire := clk.Now().Add(5 * time.Hour).UTC().Format(time.RFC3339)
	s4, err := svc.SaveDraft(ed, draft.ID, SaveDraftInput{BaseVersion: pub.Version, Changes: map[string]any{"title": "定时新版", "go_live_at": goLive, "expire_at": expire}})
	if err != nil || len(s4.Fields) > 0 {
		t.Fatalf("schedule save=%+v err=%v", s4, err)
	}
	schedArt, err := svc.Publish(ed, draft.ID, PublishInput{BaseVersion: s4.Version})
	if err != nil || !schedArt.Live || schedArt.Title != "守望攻略" || !schedArt.ApprovedSchedule {
		t.Fatalf("scheduled publish=%+v err=%v", schedArt, err)
	}
	_, err = svc.SaveDraft(ed, draft.ID, SaveDraftInput{BaseVersion: schedArt.Version, Changes: map[string]any{"title": "未发布私密草稿"}})
	if err != nil {
		t.Fatal(err)
	}
	clk.Add(3 * time.Hour)
	if err := svc.CheckScheduledWorker(context.Background(), clk.Now()); err != nil {
		t.Fatal(err)
	}
	afterSched, _ := getArticleByID(context.Background(), d.ReadPool(), draft.ID)
	if afterSched.Title != "定时新版" || !afterSched.HasUnpublishedChanges {
		t.Fatalf("worker published=%+v", afterSched)
	}
	clk.Add(3 * time.Hour)
	if err := svc.CheckScheduledWorker(context.Background(), clk.Now()); err != nil {
		t.Fatal(err)
	}
	afterExp, _ := getArticleByID(context.Background(), d.ReadPool(), draft.ID)
	if afterExp.Live || !afterExp.Expired {
		t.Fatalf("worker expired=%+v", afterExp)
	}
}

func TestHomeNewsArticleProjectionsPinsAndSitemap(t *testing.T) {
	_, svc, mod, clk := newEnv(t)
	ed := viewerCtx(clk, 3, true, nil, CapArticlesEditAny, CapArticlesEditAuthor)
	cat1, cat2 := int64(1), int64(2)

	d1, err := svc.CreateDraft(ed, CreateDraftInput{Title: "重要通知", CategoryID: &cat1, Summary: "通知摘要", BodyMD: "通知正文"})
	if err != nil {
		t.Fatal(err)
	}
	a1, err := svc.Publish(ed, d1.ID, PublishInput{BaseVersion: d1.Version})
	if err != nil {
		t.Fatal(err)
	}
	clk.Add(time.Minute)
	d2, _ := svc.CreateDraft(ed, CreateDraftInput{Title: "英雄指南", CategoryID: &cat2, Summary: "指南摘要", BodyMD: "指南正文"})
	a2, err := svc.Publish(ed, d2.ID, PublishInput{BaseVersion: d2.Version})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := mod.patchHomeDraft(ed, SiteDraftPatchIn{BaseVersion: 0, Changes: map[string]any{"article_ids": []any{1, 2, 3, 4}}}); err != nil || len(out.Fields["article_ids"]) == 0 {
		t.Fatalf("more than 3 pins should reject: out=%+v err=%v", out, err)
	}
	hp, err := mod.patchHomeDraft(ed, SiteDraftPatchIn{BaseVersion: 0, Changes: map[string]any{"article_ids": []any{a2.ID}}})
	if err != nil || len(hp.Fields) > 0 {
		t.Fatalf("patch home pins: %+v %v", hp, err)
	}
	if _, err := mod.publishHomeDraft(ed, SiteDraftPublishIn{BaseVersion: hp.Version}); err != nil {
		t.Fatal(err)
	}

	home, err := svc.HomePage(ed)
	if err != nil || home.Stats.MemberCount != 3 || len(home.News) != 2 || !home.News[0].Pinned || len(home.Notices) != 1 {
		t.Fatalf("home=%+v err=%v", home, err)
	}
	news, err := svc.NewsPage(ed, NewsListIn{Category: "guide"})
	if err != nil || news.Total != 1 || news.Items[0].ID != a2.ID || !strings.Contains(news.IntroHTML, "<strong>") {
		t.Fatalf("news=%+v err=%v", news, err)
	}
	detail, err := svc.ArticlePage(ed, a2.Slug)
	if err != nil || detail.Older == nil || detail.Older.Slug != a1.Slug || detail.Author == nil {
		t.Fatalf("detail=%+v err=%v", detail, err)
	}

	sm, err := svc.GenerateSitemap(context.Background(), clk.Now())
	if err != nil || !strings.Contains(sm, "/news/"+a1.Slug+"/") || !strings.Contains(sm, "/about/") {
		t.Fatalf("sitemap=%s err=%v", sm, err)
	}
	if !strings.Contains(svc.GenerateRobots(), "Sitemap: https://ow.sjtu.edu.cn/sitemap.xml") {
		t.Fatalf("prod robots=%s", svc.GenerateRobots())
	}
	svc.WithTestEnvironment(true)
	if svc.GenerateRobots() != "User-agent: *\nDisallow: /\n" {
		t.Fatalf("test robots=%s", svc.GenerateRobots())
	}

	reg := &api.Registry{}
	mod.Routes(reg)
	rec := httptest.NewRecorder()
	reg.Handler(func(*http.Request) *app.Viewer { return nil }).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/page/about", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "关于社团") {
		t.Fatalf("site page status=%d body=%s", rec.Code, rec.Body.String())
	}
	if caseFold("Straße \uFB03") != "strasse ffi" {
		t.Fatalf("caseFold=%q", caseFold("Straße \uFB03"))
	}
	if sres, err := svc.Search(context.Background(), "重要通知"); err != nil || len(sres.Articles) == 0 {
		t.Fatalf("search=%+v err=%v", sres, err)
	}
}

type recordSink struct{ got []string }

func (r *recordSink) Submit(_ context.Context, targetType string, targetID int64, field, text, _ string, _ int64) error {
	r.got = append(r.got, fmt.Sprintf("%s#%d:%s=%s", targetType, targetID, field, text))
	return nil
}

func setupCommentsFixture(t *testing.T) (*db.DB, *Service) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "comments.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		s := tx.Step(ctx)
		for _, u := range []struct {
			id         int64
			mail, nick string
		}{{1, "u1@sjtu.edu.cn", "选手1"}, {2, "u2@sjtu.edu.cn", "选手2"}, {3, "u3@sjtu.edu.cn", "选手3"}, {999, "mod@sjtu.edu.cn", "管理员"}} {
			s.Exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (?,?,?,'hash',?,1,?,?,?,1,?,?)`,
				u.id, u.mail, u.mail, u.nick, now, now, now, now, now)
		}
		s.Exec(`INSERT INTO pages (id,kind,slug,title,live,created_at,updated_at) VALUES (10,'article','real-slug','测试文章',1,?,?),(11,'article','draft','未发布',0,?,?)`, now, now, now, now)
		s.Exec(`INSERT INTO articles (page_id,comments_enabled,body_md,body_html) VALUES (10,1,'正文','<p>正文</p>'),(11,1,'正文','<p>正文</p>')`)
		return s.Err
	}); err != nil {
		t.Fatal(err)
	}
	return d, NewService(NewStore(d), "https://ow.sjtu.edu.cn")
}

func commentTestCtx(id int64, mod bool) *app.Ctx {
	caps := map[app.Cap]struct{}{}
	if mod {
		caps[CapCommentsModerate] = struct{}{}
	}
	return &app.Ctx{Context: context.Background(), Viewer: &app.Viewer{ID: id, EmailVerified: true, Superuser: mod, Caps: caps}, Clock: clock.System{}}
}

func TestCommentsLifecycleFlatteningAndModeration(t *testing.T) {
	d, svc := setupCommentsFixture(t)
	sink := &recordSink{}
	svc.SetModeration(sink)
	u1, u2, u3, mod := commentTestCtx(1, false), commentTestCtx(2, false), commentTestCtx(3, false), commentTestCtx(999, true)

	if _, err := svc.CreateComment(u1, CreateCommentInput{ArticleID: 11, Content: "x"}); err == nil {
		t.Fatal("unpublished article should fail")
	}
	for _, bad := range []string{"   ", strings.Repeat("字", 501)} {
		if _, err := svc.CreateComment(u1, CreateCommentInput{ArticleID: 10, Content: bad}); err == nil {
			t.Fatalf("bad body %q accepted", bad)
		}
	}
	root, err := svc.CreateComment(u1, CreateCommentInput{ArticleID: 10, Content: "初稿"})
	if err != nil || root.ParentID != nil || root.EditedAt != nil {
		t.Fatalf("create root=%+v err=%v", root, err)
	}
	rep1, err := svc.CreateComment(u2, CreateCommentInput{ArticleID: 10, ParentID: &root.ID, Content: "二级回复"})
	if err != nil || *rep1.ParentID != root.ID || *rep1.ReplyToUserID != 1 {
		t.Fatalf("rep1=%+v err=%v", rep1, err)
	}
	rep2, err := svc.CreateComment(u3, CreateCommentInput{ArticleID: 10, ParentID: &rep1.ID, Content: "三级回复"})
	if err != nil || *rep2.ParentID != root.ID || *rep2.ReplyToUserID != 2 {
		t.Fatalf("flatten rep2=%+v err=%v", rep2, err)
	}

	if same, err := svc.EditComment(u1, root.ID, EditCommentInput{Content: "  初稿  "}); err != nil || same.EditedAt != nil || same.Version != root.Version {
		t.Fatalf("noop edit=%+v err=%v", same, err)
	}
	if _, err := svc.EditComment(u2, root.ID, EditCommentInput{Content: "篡改"}); err == nil {
		t.Fatal("non-author edit accepted")
	}
	edited, err := svc.EditComment(u1, root.ID, EditCommentInput{Content: "修订稿"})
	if err != nil || edited.EditedAt == nil || len(sink.got) != 4 {
		t.Fatalf("edited=%+v sink=%v err=%v", edited, sink.got, err)
	}

	if liked, cnt, err := svc.ToggleLike(u2, root.ID); err != nil || !liked || cnt != 1 {
		t.Fatalf("like=%v %d %v", liked, cnt, err)
	}
	if liked, cnt, err := svc.ToggleLike(u2, root.ID); err != nil || liked || cnt != 0 {
		t.Fatalf("unlike=%v %d %v", liked, cnt, err)
	}

	if err := svc.DeleteComment(u1, root.ID); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ListComments(u2, 10, ListCommentsInput{SortBy: "new"})
	if err != nil || len(res.Comments) != 1 || !res.Comments[0].IsTombstone || res.Comments[0].Content != "[该评论已删除]" || len(res.Comments[0].Replies) != 2 {
		t.Fatalf("tombstone=%+v err=%v", res, err)
	}
	if err := svc.SetPinned(mod, 10, root.ID, true); err == nil {
		t.Fatal("pin deleted comment accepted")
	}
	c2, _ := svc.CreateComment(u2, CreateCommentInput{ArticleID: 10, Content: "活跃顶层"})
	if err := svc.SetPinned(mod, 10, c2.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetPinned(mod, 999, c2.ID, false); err == nil {
		t.Fatal("wrong article unpin accepted")
	}
	_ = svc.SetHidden(mod, rep1.ID, true)
	_ = svc.SetHidden(mod, rep2.ID, true)
	anon, _ := svc.ListComments(u2, 10, ListCommentsInput{SortBy: "top"})
	if len(anon.Comments) != 1 || anon.Comments[0].ID != c2.ID {
		t.Fatalf("anon=%+v", anon.Comments)
	}
	modRes, _ := svc.ListComments(mod, 10, ListCommentsInput{SortBy: "new"})
	if len(modRes.Comments) != 2 {
		t.Fatalf("mod len=%d", len(modRes.Comments))
	}
	rows, total, err := svc.ListAdminComments(mod, "", nil, nil, 1, 20)
	if err != nil || total != 4 || rows[0].ArticleSlug != "real-slug" {
		t.Fatalf("admin rows=%+v total=%d err=%v", rows, total, err)
	}
	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE articles SET comments_enabled=0 WHERE page_id=10`)
		return err
	})
	if _, err := svc.CreateComment(u2, CreateCommentInput{ArticleID: 10, Content: "x"}); err == nil {
		t.Fatal("closed article post accepted")
	}
	if _, err := svc.EditComment(u2, c2.ID, EditCommentInput{Content: "y"}); err == nil {
		t.Fatal("closed article edit accepted")
	}
}

func TestCommentsHTTPGatesAndRateLimit(t *testing.T) {
	d, svc := setupCommentsFixture(t)
	c, err := svc.CreateComment(commentTestCtx(1, false), CreateCommentInput{ArticleID: 10, Content: "ORIGINAL"})
	if err != nil {
		t.Fatal(err)
	}
	reg := &api.Registry{}
	NewModule(svc).Routes(reg)

	now := time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)
	lim := api.NewLimiter(d, clock.Fixed(now))
	for range 100 {
		if _, ok, err := lim.Allow(context.Background(), "u:1", api.RLCommentCreateDaily); err != nil || !ok {
			t.Fatalf("allow=%v %v", ok, err)
		}
	}
	call := func(method, path, body string, v *app.Viewer, l api.Limiter) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		var opts []api.HandlerOption
		if l != nil {
			opts = append(opts, api.WithLimiter(l))
		}
		reg.Handler(func(*http.Request) *app.Viewer { return v }, opts...).ServeHTTP(rec, req)
		return rec
	}
	if rec := call(http.MethodPatch, fmt.Sprintf("/api/comments/%d", c.ID), `{"content":"DAY"}`, &app.Viewer{ID: 1}, lim); rec.Code != 429 {
		t.Fatalf("daily limit status=%d", rec.Code)
	}
	rec := call(http.MethodPatch, fmt.Sprintf("/api/comments/%d", c.ID), `{"content":"DAY"}`, &app.Viewer{ID: 1}, api.NewLimiter(d, clock.Fixed(now.Add(24*time.Hour))))
	if rec.Code != 200 {
		t.Fatalf("next day status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Comment *Comment `json:"comment"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Comment == nil || out.Comment.EditedAt == nil {
		t.Fatalf("decode=%+v err=%v", out, err)
	}

	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE pages SET is_public=0 WHERE id=10`)
		return err
	})
	if r := call(http.MethodGet, "/api/articles/10/comments", "", nil, nil); r.Code != 404 {
		t.Fatalf("private get=%d", r.Code)
	}
	if r := call(http.MethodPost, fmt.Sprintf("/api/comments/%d/like", c.ID), `{}`, &app.Viewer{ID: 2}, nil); r.Code != 404 {
		t.Fatalf("private like=%d", r.Code)
	}
	if r := call(http.MethodPost, fmt.Sprintf("/api/comments/%d/hide", c.ID), `{"hidden":true}`, &app.Viewer{ID: 2}, nil); r.Code != 403 {
		t.Fatalf("non-mod hide=%d", r.Code)
	}
}
