package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/jobs"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/outbox"
)

func TestNotifyHeldAnnouncePreviewDeliverAndUnsubscribe(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "notify.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Now().UTC().Truncate(time.Second)
	ts := db.FormatUTC(now)
	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		st := tx.Step(ctx)
		st.Exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,accepts_announcements,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,is_superuser,created_at,updated_at)
			VALUES (1,'admin@sjtu.edu.cn','admin@sjtu.edu.cn','h','站长',1,1,?,?,?,1,1,?,?),(2,'mem@sjtu.edu.cn','mem@sjtu.edu.cn','h','社员',1,1,?,?,?,1,0,?,?)`,
			ts, ts, ts, ts, ts, ts, ts, ts, ts, ts)
		return st.Err
	})

	svc := NewService(d, "https://ow.sjtu.edu.cn", "test-signing-key-0123456789-abcdef", func() bool { return true })
	svc.SetViewerBuilder(func(_ context.Context, id int64) (*app.Viewer, error) {
		return &app.Viewer{ID: id, EmailVerified: true, Superuser: id == 1}, nil
	})
	live := true
	svc.Register(Kind{
		Key: KindArticle, Noun: "这篇文章",
		CanSend: func(v *app.Viewer) bool { return v != nil && v.Superuser },
		Load: func(context.Context, db.DBTX, int64) (*Subject, error) {
			return &Subject{Title: "测试公告", Live: live}, nil
		},
		Letter: func(_ context.Context, _ db.DBTX, _ int64, unsub string, _ time.Time) (mail.Letter, error) {
			return mail.Letter{Subject: "公告：测试公告", Lead: "发布了新文章", Unsubscribe: unsub}, nil
		},
	})
	ctx := &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now), Viewer: &app.Viewer{ID: 1, EmailVerified: true, Superuser: true}}

	// Held letters lifecycle
	var batch string
	_ = d.WriteTx(context.Background(), func(txCtx context.Context, tx *db.Tx) error {
		b := outbox.Open(1)
		if _, err := outbox.Send(txCtx, tx, b, "https://ow.sjtu.edu.cn", mail.Letter{Subject: "报名确认", Lead: "已报名"}, []mail.Person{{Address: "mem@sjtu.edu.cn", Name: "社员"}}, now); err != nil {
			return err
		}
		batch = b.Key
		return outbox.MarkBack(txCtx, tx, b.Key, "/tournaments/1/", true)
	})
	wb, err := svc.Waiting(ctx)
	if err != nil || len(wb) != 1 || wb[0].Batch != batch {
		t.Fatalf("waiting=%+v err=%v", wb, err)
	}
	hb, err := svc.Held(ctx, batch)
	if err != nil || hb.State != "waiting" || len(hb.Letters) != 1 {
		t.Fatalf("held=%+v err=%v", hb, err)
	}
	dec, err := svc.DecideHeld(ctx, batch, []int64{hb.Letters[0].ID}, false)
	if err != nil || dec.Letters != 1 || dec.People != 1 {
		t.Fatalf("decide=%+v err=%v", dec, err)
	}

	// Preview + confirm + cooldown + unsubscribe
	prev, err := svc.PreviewNotice(ctx, KindArticle, 10, "all", "")
	if err != nil || prev.Recipients != 2 || prev.Problem != "" {
		t.Fatalf("preview=%+v err=%v", prev, err)
	}
	res, err := svc.SendPreviewed(ctx, KindArticle, 10, "all", "", prev.PreviewVersion)
	if err != nil || res.Recipients != 2 {
		t.Fatalf("send previewed=%+v err=%v", res, err)
	}
	if st, err := svc.Status(ctx, KindArticle, 10); err != nil || !strings.Contains(st.Problem, "分钟内不再发") {
		t.Fatalf("cooldown status=%+v err=%v", st, err)
	}

	tok := svc.Token(2)
	if info, err := svc.UnsubscribeInfo(ctx, tok); err != nil || !info.Accepts {
		t.Fatalf("unsub info=%+v err=%v", info, err)
	}
	reg := &api.Registry{}
	NewModule(svc).Routes(reg)
	h := reg.Handler(func(*http.Request) *app.Viewer { return nil })
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/unsubscribe/"+tok+"/", nil))
	if rec.Code != 200 {
		t.Fatalf("oneclick=%d %s", rec.Code, rec.Body.String())
	}
	if info, _ := svc.UnsubscribeInfo(ctx, tok); info.Accepts {
		t.Fatal("user 2 should be unsubscribed")
	}

	// Legacy missing preview route returns 404 with error CSP
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/admin/letters/"+batch+"/1/", nil))
	if rec2.Code != 404 || !strings.Contains(rec2.Header().Get("Content-Security-Policy"), "style-src 'self'") {
		t.Fatalf("missing legacy preview=%d csp=%s", rec2.Code, rec2.Header().Get("Content-Security-Policy"))
	}

	// NoticeDocument authenticated check
	sessTok, _ := auth.NewStore(d, clock.Fixed(now)).Create(context.Background(), 1)
	req := httptest.NewRequest(http.MethodGet, prev.PreviewURL, nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: sessTok})
	rec3 := httptest.NewRecorder()
	// After SendPreviewed, before_count changed so old preview version must 409!
	h.ServeHTTP(rec3, req)
	if rec3.Code != 409 {
		t.Fatalf("stale notice doc expected 409, got %d", rec3.Code)
	}
	_ = jobs.Job{}
}
