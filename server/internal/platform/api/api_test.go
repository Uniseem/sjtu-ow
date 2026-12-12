package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestAPIRegistryGatesBindingNonNilCSRFAndIdempotency(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "api.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	ts := db.FormatUTC(time.Now().UTC())
	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (1,'a@sjtu.edu.cn','a@sjtu.edu.cn','h','星野',1,?,?,?,1,?,?)`, ts, ts, ts, ts, ts)
		return err
	})
	reg := &Registry{}
	type itemIn struct {
		ID   ID     `path:"id"`
		Name string `json:"name"`
	}
	type itemOut struct {
		ID   int64    `json:"id"`
		Name string   `json:"name"`
		Tags []string `json:"tags"`
	}
	calls := 0
	Post(reg, "/api/items/{id}", Verified, func(_ *app.Ctx, in itemIn) (itemOut, error) {
		calls++
		return itemOut{ID: int64(in.ID), Name: in.Name}, nil
	}, NoLimit("test"))
	var viewer *app.Viewer
	h := reg.Handler(func(*http.Request) *app.Viewer { return viewer }, WithIdempotency(NewIdemStore(d, nil)))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/items/42", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	viewer = &app.Viewer{ID: 1, EmailVerified: true}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/items/42", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("expected CSRF 403, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/items/42", strings.NewReader(`{"name":"x","extra":1}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	for range 2 {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/items/42", strings.NewReader(`{"name":"ok"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "k1")
		h.ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tags":[]`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	}
	if calls != 1 {
		t.Fatalf("idempotency expected 1 handler call, got %d", calls)
	}
}

func TestLimiterAuditAndHealth(t *testing.T) {
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "plat.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)

	enf := NewLimiter(d, clock.Fixed(now))
	if _, ok, err := enf.Allow(context.Background(), "k", RLAuthResendEmailCodeKey); err != nil || !ok {
		t.Fatalf("first allow ok=%v err=%v", ok, err)
	}
	if _, ok, _ := enf.Allow(context.Background(), "k", RLAuthResendEmailCodeKey); ok {
		t.Fatal("expected second allow rate-limited")
	}
	r1, r2 := httptest.NewRequest("GET", "/", nil), httptest.NewRequest("GET", "/", nil)
	r1.RemoteAddr, r2.RemoteAddr = "[2001:db8::1]:1234", "[2001:db8::2]:5678"
	if LimitClientKey(r1, nil, 0, LimitPerIP) != LimitClientKey(r2, nil, 0, LimitPerIP) {
		t.Fatal("expected /64 IPv6 folding")
	}

	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		return Audit(ctx, tx, 0, "custom.act", "tournament", 7, map[string]any{"title": "校内赛"}, now)
	}); err != nil {
		t.Fatal(err)
	}
	if entries, err := AuditFor(context.Background(), d.ReadPool(), "tournament", 7); err != nil || len(entries) != 1 {
		t.Fatalf("entries=%+v err=%v", entries, err)
	}
	if qr, err := AuditQuery(context.Background(), d.ReadPool(), AuditQueryInput{Action: "custom.act"}); err != nil || qr.Total != 1 || qr.Items[0].Label != "校内赛" {
		t.Fatalf("query=%+v err=%v", qr, err)
	}

	orig := readDisk
	readDisk = func(string) (uint64, uint64, error) { return 80, 100, nil }
	t.Cleanup(func() { readDisk = orig })
	_ = d.ExecTx(context.Background(), `INSERT INTO worker_status (id, started_at, heartbeat_at) VALUES (1, ?, ?)`, db.FormatUTC(now), db.FormatUTC(now))
	rec := httptest.NewRecorder()
	HealthHandler(d, dir, func() time.Time { return now }, func(*http.Request) bool { return false }).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != 200 {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	pub, adm := httptest.NewRecorder(), httptest.NewRecorder()
	ServeMux(d, dir, &Registry{}, SuperViewer(false)).ServeHTTP(pub, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	ServeMux(d, dir, &Registry{}, SuperViewer(true)).ServeHTTP(adm, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if strings.Contains(pub.Body.String(), "detail") || !strings.Contains(adm.Body.String(), `"detail"`) || pub.Code != adm.Code {
		t.Fatalf("serve healthz detail leak/mismatch: pub=%d %s adm=%d %s", pub.Code, pub.Body.String(), adm.Code, adm.Body.String())
	}
}
