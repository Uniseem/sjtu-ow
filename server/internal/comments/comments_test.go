package comments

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
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
)

type recordSink struct{ got []string }

func (r *recordSink) Submit(_ context.Context, targetType string, targetID int64, field, text, _ string, _ int64) error {
	r.got = append(r.got, fmt.Sprintf("%s#%d:%s=%s", targetType, targetID, field, text))
	return nil
}

func setupFixture(t *testing.T) (*db.DB, *Service) {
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
			id   int64
			mail string
			nick string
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
	return d, NewService(NewStore(d))
}

func testCtx(id int64, mod bool) *app.Ctx {
	caps := map[app.Cap]struct{}{}
	if mod {
		caps[CapCommentsModerate] = struct{}{}
	}
	return &app.Ctx{Context: context.Background(), Viewer: &app.Viewer{ID: id, EmailVerified: true, Superuser: mod, Caps: caps}, Clock: clock.System{}}
}

func TestCommentsLifecycleFlatteningAndModeration(t *testing.T) {
	d, svc := setupFixture(t)
	sink := &recordSink{}
	svc.SetModeration(sink)
	u1, u2, u3, mod := testCtx(1, false), testCtx(2, false), testCtx(3, false), testCtx(999, true)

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
	d, svc := setupFixture(t)
	c, err := svc.CreateComment(testCtx(1, false), CreateCommentInput{ArticleID: 10, Content: "ORIGINAL"})
	if err != nil {
		t.Fatal(err)
	}
	reg := &api.Registry{}
	NewModule(svc).Routes(reg)

	now := time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)
	lim := ratelimit.NewEnforcer(d, clock.Fixed(now))
	for range 100 {
		if _, ok, err := lim.Allow(context.Background(), "u:1", ratelimit.CommentCreateDaily); err != nil || !ok {
			t.Fatalf("allow=%v %v", ok, err)
		}
	}
	call := func(method, path, body string, v *app.Viewer, l ratelimit.Limiter) *httptest.ResponseRecorder {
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
	rec := call(http.MethodPatch, fmt.Sprintf("/api/comments/%d", c.ID), `{"content":"DAY"}`, &app.Viewer{ID: 1}, ratelimit.NewEnforcer(d, clock.Fixed(now.Add(24*time.Hour))))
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
