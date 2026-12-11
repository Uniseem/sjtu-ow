package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestHealthReportAndHandler(t *testing.T) {
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "h.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	orig := readDisk
	readDisk = func(string) (uint64, uint64, error) { return 80, 100, nil }
	t.Cleanup(func() { readDisk = orig })
	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO worker_status (id, started_at, heartbeat_at) VALUES (1, ?, ?)`, db.FormatUTC(now), db.FormatUTC(now))
		return err
	})
	rec := httptest.NewRecorder()
	Handler(d, dir, func() time.Time { return now }, func(*http.Request) bool { return false }).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != 200 {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
}
