package jobs

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestJobsWorkerLockRetryAndSchedules(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "jobs.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)

	w1, w2 := New(d, clock.Fixed(now)), New(d, clock.Fixed(now))
	if err := w1.Lock(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if err := w2.Lock(context.Background(), now); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy, got %v", err)
	}

	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, _, err := EnqueueOnce(ctx, tx, Job{Kind: "mail.test", Lane: LaneMail, DedupeKey: "d1"}, now, true)
		return err
	})
	attempts := 0
	w1.Handle("mail.test", func(context.Context, *db.DB, Job) error {
		attempts++
		if attempts == 1 {
			return errors.New("temp")
		}
		return nil
	})
	if err := w1.Tick(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if err := w1.Tick(context.Background(), now.Add(2*time.Minute)); err != nil || attempts != 2 {
		t.Fatalf("attempts=%d err=%v", attempts, err)
	}
}
