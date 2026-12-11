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
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/idempotency"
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
	h := reg.Handler(func(*http.Request) *app.Viewer { return viewer }, WithIdempotency(idempotency.NewStore(d, nil)))

	// Unauthenticated -> 401
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/items/42", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Cross-origin blocked -> 403
	viewer = &app.Viewer{ID: 1, EmailVerified: true}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/items/42", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("expected CSRF 403, got %d", rec.Code)
	}

	// Unknown field -> 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/items/42", strings.NewReader(`{"name":"x","extra":1}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// Valid call + nonNil slice + idempotency replay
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
