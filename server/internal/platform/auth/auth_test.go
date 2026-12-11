package auth

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestPasswordHashValidateAndSessionLifecycle(t *testing.T) {
	if len(Validate("12345678", "a@b.com", "nick")) == 0 || len(Validate("password", "a@b.com", "nick")) == 0 {
		t.Fatal("expected weak password rejection")
	}
	if len(Validate("StrongPass!2026", "user@sjtu.edu.cn", "星野")) != 0 {
		t.Fatal("expected strong password accepted")
	}
	h, err := Hash(context.Background(), "StrongPass!2026")
	if err != nil {
		t.Fatal(err)
	}
	if ok, up, err := Verify(context.Background(), h, "StrongPass!2026"); err != nil || !ok || up {
		t.Fatalf("verify ok=%v up=%v err=%v", ok, up, err)
	}

	d, err := db.Open(filepath.Join(t.TempDir(), "auth.sqlite"), db.WithWatchdog(10*time.Second, 0))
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
	st := NewStore(d, clock.Fixed(now))
	tok, err := st.CreateLoginWithNotice(context.Background(), 1, "欢迎回来")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := st.Lookup(context.Background(), tok)
	if err != nil || sess == nil || sess.UserID != 1 {
		t.Fatalf("sess=%+v err=%v", sess, err)
	}
	if msg, err := st.PopNotice(context.Background(), tok); err != nil || msg != "欢迎回来" {
		t.Fatalf("notice=%q err=%v", msg, err)
	}
	if msg, _ := st.PopNotice(context.Background(), tok); msg != "" {
		t.Fatalf("expected second pop empty, got %q", msg)
	}
}
