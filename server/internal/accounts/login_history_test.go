package accounts

import (
	"context"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestLoginHistoryTracksRealLoginAndVerificationButNotCLISessions(t *testing.T) {
	ctx := context.Background()
	d := newTestDB(t)
	now := time.Date(2026, 10, 13, 1, 2, 3, 0, time.UTC)
	frozen := clock.Fixed(now)
	svc := NewService(d, frozen, "https://example.test", nil, nil)
	user := newVerifiedUser(t, d, "login-history@example.test", "登录历史", "Password123!@#", true)
	if _, err := svc.Login(ctx, LoginInput{Email: user.Email, Password: "Password123!@#"}); err != nil {
		t.Fatal(err)
	}
	check := func(id int64, expected time.Time) {
		t.Helper()
		var value string
		if err := d.ReadPool().QueryRowContext(ctx, "SELECT last_login_at FROM users WHERE id=?", id).Scan(&value); err != nil {
			t.Fatal(err)
		}
		if value != db.FormatUTC(expected) {
			t.Fatalf("wrong login timestamp: %q", value)
		}
	}
	check(user.ID, now)
	later := now.Add(time.Hour)
	if _, err := auth.NewStore(d, clock.Fixed(later)).Create(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	check(user.ID, now)
	if _, err := svc.Login(ctx, LoginInput{Email: user.Email, Password: "wrong-password"}); err == nil {
		t.Fatal("invalid login passed")
	}
	check(user.ID, now)
	detail, err := svc.GetUserDetail(&app.Ctx{Context: ctx, Viewer: &app.Viewer{ID: user.ID, Superuser: true}}, UserDetailInput{ID: api.ID(user.ID)})
	if err != nil || detail.LastLoginAt == nil || !detail.LastLoginAt.Equal(now) {
		t.Fatalf("admin projection: %v %v", detail, err)
	}
	svc.codeGen = fixedCode("123456")
	mustRegister(t, svc, "verify-history@example.test", "邮箱历史", "Password123!@#")
	verified, err := svc.VerifyEmail(ctx, VerifyEmailInput{Email: "verify-history@example.test", Code: "123456"})
	if err != nil {
		t.Fatal(err)
	}
	session, err := svc.sessions.Lookup(ctx, verified.Token)
	if err != nil || session == nil {
		t.Fatal("verification session missing", err)
	}
	check(session.UserID, now)
	execAll(t, d, `CREATE TRIGGER reject_history BEFORE UPDATE OF last_login_at ON users BEGIN SELECT RAISE(ABORT,'history write failed'); END`)
	before := countOf(t, d, `SELECT count(*) FROM sessions`)
	if _, err := svc.Login(ctx, LoginInput{Email: user.Email, Password: "Password123!@#"}); err == nil {
		t.Fatal("failed history write passed")
	}
	if countOf(t, d, `SELECT count(*) FROM sessions`) != before {
		t.Fatal("session survived rejected login history update")
	}
}
