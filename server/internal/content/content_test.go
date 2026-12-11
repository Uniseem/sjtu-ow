package content

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/comments"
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
	mod.SetComments(comments.NewService(comments.NewStore(d)))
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
	d, svc, mod, clk := newEnv(t)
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
	if err := setHomePins(context.Background(), d, []int64{a2.ID}); err != nil {
		t.Fatal(err)
	}
	if err := setHomePins(context.Background(), d, []int64{1, 2, 3, 4}); err == nil {
		t.Fatal("more than 3 pins should fail")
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
}
