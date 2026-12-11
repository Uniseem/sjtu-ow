package moderation

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestModerationSubmitListHandleAskAuthorAndCleanup(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "mod.sqlite"), db.WithWatchdog(10*time.Second, 0))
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
		st := tx.Step(ctx)
		st.Exec(`UPDATE site_settings SET moderation_enabled=1, moderation_configured=1 WHERE id=1`)
		st.Exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,motto,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,is_superuser,created_at,updated_at) VALUES (1,'a@sjtu.edu.cn','a@sjtu.edu.cn','h','站长','宣言',1,?,?,?,?,1,?,?),(2,'b@sjtu.edu.cn','b@sjtu.edu.cn','h','作者','旧宣言',1,?,?,?,?,0,?,?)`,
			ts, ts, ts, 1, ts, ts, ts, ts, ts, 1, ts, ts)
		return st.Err
	})
	svc := NewService(d, "https://ow.sjtu.edu.cn")
	if err := svc.Submit(context.Background(), TargetMotto, 2, "motto", "可疑宣言草稿", "/members/2/", 2); err != nil {
		t.Fatal(err)
	}
	if err := svc.Submit(context.Background(), TargetMotto, 2, "motto", "可疑宣言正式版", "/members/2/", 2); err != nil {
		t.Fatal(err)
	}
	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE moderation_items SET risk='medium', checked_at=?`, ts)
		return err
	})
	ctx := &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now), Viewer: &app.Viewer{ID: 1, EmailVerified: true, Superuser: true, Caps: map[app.Cap]struct{}{accounts.CapModerationReview: {}}}}
	list, err := svc.List(ctx, ListInput{})
	if err != nil || list.Total != 1 || list.Items[0].Excerpt != "可疑宣言正式版" {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	id := list.Items[0].ID
	if _, err := svc.AskAuthor(ctx, id, "请修改个人宣言"); err != nil {
		t.Fatalf("askAuthor=%v", err)
	}
	if _, err := svc.handle(ctx, id, "handled", "已清空宣言", true); err != nil {
		t.Fatalf("handle=%v", err)
	}
	det, err := svc.Get(ctx, id)
	if err != nil || len(det.HistoryRows) != 2 {
		t.Fatalf("detail=%+v err=%v", det, err)
	}
	if n, err := svc.Cleanup(context.Background(), now.Add(200*24*time.Hour)); err != nil || n != 1 {
		t.Fatalf("cleanup=%d err=%v", n, err)
	}
}
