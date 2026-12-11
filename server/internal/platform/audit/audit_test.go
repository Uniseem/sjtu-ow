package audit

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestAuditRecordForAndQuery(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "audit.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		return Record(ctx, tx, 0, "custom.act", "tournament", 7, map[string]any{"title": "校内赛"}, now)
	}); err != nil {
		t.Fatal(err)
	}
	entries, err := For(context.Background(), d.ReadPool(), "tournament", 7)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries=%+v err=%v", entries, err)
	}
	qr, err := Query(context.Background(), d.ReadPool(), QueryInput{Action: "custom.act"})
	if err != nil || qr.Total != 1 || qr.Items[0].Label != "校内赛" {
		t.Fatalf("query=%+v err=%v", qr, err)
	}
}
