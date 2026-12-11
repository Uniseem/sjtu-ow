package agenda

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	_ "modernc.org/sqlite"
)

var t0 = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

type testEnv struct {
	t   *testing.T
	d   *db.DB
	svc *Service
	n   int64
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "agenda.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	svc := NewService(d, "https://sjtu.example", "test-signing-key-0123456789-abcdefghij").WithClock(clock.Fixed(t0))
	return &testEnv{t: t, d: d, svc: svc}
}

func (e *testEnv) exec(q string, args ...any) {
	e.t.Helper()
	if err := e.d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, q, args...)
		return err
	}); err != nil {
		e.t.Fatalf("exec %q: %v", q, err)
	}
}

func (e *testEnv) user(nick string) int64 {
	e.t.Helper()
	e.n++
	s := db.FormatUTC(t0)
	e.exec(`INSERT INTO users (id, email, email_norm, password_hash, nickname, is_sjtu, agreed_terms_at, agreed_cross_border_at,
		email_verified_at, is_active, created_at, updated_at) VALUES (?, ?, ?, 'h', ?, 1, ?, ?, ?, 1, ?, ?)`,
		e.n, fmt.Sprintf("u%d@sjtu.example", e.n), fmt.Sprintf("u%d@sjtu.example", e.n), nick, s, s, s, s, s)
	return e.n
}

func (e *testEnv) ctxAt(id int64, now time.Time) *app.Ctx {
	return &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now), Viewer: &app.Viewer{ID: id, EmailVerified: true, Caps: map[app.Cap]struct{}{}}}
}

func TestAgendaMineAndLimit(t *testing.T) {
	e := newTestEnv(t)
	u1 := e.user("选手A")
	now, sNow := t0, db.FormatUTC(t0)

	for i, tc := range []struct {
		id     int
		title  string
		when   any
		status string
	}{
		{10, "活动C", db.FormatUTC(now.Add(8 * time.Hour)), "published"},
		{20, "活动A", db.FormatUTC(now.Add(2 * time.Hour)), "published"},
		{30, "活动B", db.FormatUTC(now.Add(5 * time.Hour)), "published"},
		{40, "活动D", db.FormatUTC(now.Add(10 * time.Hour)), "published"},
		{50, "待定活动", nil, "published"},
		{60, "已过去活动", db.FormatUTC(now.Add(-1 * time.Hour)), "published"},
		{70, "草稿活动", db.FormatUTC(now.Add(1 * time.Hour)), "draft"},
	} {
		_ = i
		e.exec(`INSERT INTO tournaments (id, title, starts_at, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			tc.id, tc.title, tc.when, tc.status, sNow, sNow)
		e.exec(`INSERT INTO individual_signups (tournament_id, user_id, role_tank, created_at, updated_at) VALUES (?, ?, 1, ?, ?)`,
			tc.id, u1, sNow, sNow)
	}

	items, err := Items(context.Background(), e.d.ReadPool(), u1, now, 0)
	if err != nil || len(items) != 5 {
		t.Fatalf("预期 5 项安排，实际 %d 项 (err=%v): %+v", len(items), err, items)
	}
	if items[0].Title != "活动A" || items[1].Title != "活动B" || items[2].Title != "活动C" || items[3].Title != "活动D" || items[4].Title != "待定活动" || items[4].When != nil {
		t.Fatalf("顺序不符: %+v", items)
	}

	mine, err := e.svc.Mine(e.ctxAt(u1, now))
	if err != nil || len(mine) != 4 {
		t.Fatalf("Mine 限制 4 项，实际 %d (err=%v)", len(mine), err)
	}
	if _, err := e.svc.Mine(&app.Ctx{Context: context.Background()}); err == nil {
		t.Fatal("未登录 Mine 应当返回未认证")
	}
}

func TestCalendarTokenRenewServeAndRoutes(t *testing.T) {
	e := newTestEnv(t)
	u1 := e.user("选手B")
	sNow := db.FormatUTC(t0)
	e.exec(`INSERT INTO tournaments (id, title, starts_at, status, created_at, updated_at) VALUES (1, '上海交通大学守望先锋社团2026年秋季超长标题活动第一轮选拔测试', ?, 'published', ?, ?)`,
		db.FormatUTC(t0.Add(2*time.Hour)), sNow, sNow)
	e.exec(`INSERT INTO individual_signups (tournament_id, user_id, role_tank, created_at, updated_at) VALUES (1, ?, 1, ?, ?)`, u1, sNow, sNow)

	ctx := e.ctxAt(u1, t0)
	addr, err := e.svc.MyAddress(ctx)
	if err != nil {
		t.Fatal(err)
	}
	oldToken := strings.TrimSuffix(strings.TrimPrefix(addr.URL, "https://sjtu.example/calendar/"), ".ics")
	renewed, err := e.svc.Renew(ctx)
	if err != nil || renewed.URL == addr.URL {
		t.Fatalf("Renew 失败: %v", err)
	}
	if _, _, ok := e.svc.userFor(context.Background(), e.d.ReadPool(), oldToken); ok {
		t.Fatal("换地址后旧令牌应当失效")
	}

	file := strings.TrimPrefix(renewed.URL, "https://sjtu.example/calendar/")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/calendar/"+file, nil)
	req.SetPathValue("file", file)
	e.svc.Serve(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "BEGIN:VEVENT") {
		t.Fatalf("Serve 失败: %d %s", rec.Code, rec.Body.String())
	}
	for _, l := range strings.Split(rec.Body.String(), "\r\n") {
		if len(l) > 75 {
			t.Fatalf("未折叠行超过 75 字节: %s", l)
		}
	}

	reg := &api.Registry{}
	NewModule(e.svc).Routes(reg)
	h := reg.Handler(func(r *http.Request) *app.Viewer {
		id, _ := strconv.ParseInt(r.Header.Get("X-Test-User"), 10, 64)
		if id == 0 {
			return nil
		}
		return &app.Viewer{ID: id, EmailVerified: true, Caps: map[app.Cap]struct{}{}}
	})
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/api/me/agenda", nil)
	req2.Header.Set("X-Test-User", strconv.FormatInt(u1, 10))
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET /api/me/agenda 应 200: %d", rec2.Code)
	}
}
