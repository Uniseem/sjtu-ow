package outbox

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
)

func TestOutboxHoldMergeAndSendAll(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "ob.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	ts := db.FormatUTC(now)
	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (1,'a@sjtu.edu.cn','a@sjtu.edu.cn','h','星野',1,?,?,?,1,?,?)`, ts, ts, ts, ts, ts)
		return err
	})
	b := Open(1)
	l := mail.Letter{Subject: "你好", Lead: "通知"}
	var letters, people int
	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		if _, err := Send(ctx, tx, b, "https://ow.sjtu.edu.cn", l, []mail.Person{{Address: "p1@sjtu.edu.cn", Name: "P1"}}, now); err != nil {
			return err
		}
		if _, err := Send(ctx, tx, b, "https://ow.sjtu.edu.cn", l, []mail.Person{{Address: "p2@sjtu.edu.cn", Name: "P2"}}, now); err != nil {
			return err
		}
		var err error
		letters, people, err = SendAll(ctx, tx, b.Key, "https://ow.sjtu.edu.cn", now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if b.Held != 1 || letters != 1 || people != 2 {
		t.Fatalf("held=%d letters=%d people=%d", b.Held, letters, people)
	}
}
