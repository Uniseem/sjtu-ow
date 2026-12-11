package backoffice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestBackofficeManagementAndGates(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "admin.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	ts := db.FormatUTC(now)
	exec := func(q string, args ...any) {
		if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error { _, err := tx.ExecContext(ctx, q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,is_superuser,show_rank,created_at,updated_at) VALUES(1,'admin@example.test','admin@example.test','h','站长',1,?,?,?,1,1,0,?,?),(2,'player@example.test','player@example.test','h','百分%成员',1,?,?,?,1,0,0,?,?)`, ts, ts, ts, ts, ts, ts, ts, ts, ts, ts)
	exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES(2,'tournament_admin',?)`, ts)
	exec(`INSERT INTO worker_status(id,started_at,heartbeat_at) VALUES(1,?,?)`, ts, ts)

	svc := NewService(d, &api.Registry{})
	svc.SetBackupStatusReader(func(context.Context, time.Time) ([]string, error) {
		return []string{"最近一次备份已经超过36小时"}, nil
	})
	ctx := &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now), Viewer: &app.Viewer{ID: 1, Nickname: "站长", Superuser: true}}

	nick, sjtu := "新昵称", false
	r1, err := svc.patchUser(ctx, PatchUserIn{ID: 2, BaseVersion: 1, Changes: UserChanges{Nickname: &nick, IsSJTU: &sjtu}})
	if err != nil || r1.Version != 2 || len(r1.Saved) != 2 {
		t.Fatalf("patch=%+v err=%v", r1, err)
	}
	var ae *api.Error
	if _, err := svc.patchUser(ctx, PatchUserIn{ID: 2, BaseVersion: 1, Changes: UserChanges{Nickname: &nick}}); !errors.As(err, &ae) || ae.Status != 409 {
		t.Fatalf("expected 409, got %v", err)
	}
	if _, err := svc.addUserRule(ctx, AddUserRuleIn{ID: 2, Feature: "article_submit", Allowed: true, Note: "允许"}); err != nil {
		t.Fatal(err)
	}
	roles, err := svc.addRestriction(ctx, AddRestrictionIn{ID: 3, Feature: "article_submit", Note: "组限制"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roles.Groups {
		if r.Name == accounts.RoleContributor && r.People != 2 {
			t.Fatalf("explicit allow did not override restriction: %+v", r)
		}
	}
	sjtuTrue := true
	_, _ = svc.patchUser(ctx, PatchUserIn{ID: 2, BaseVersion: 2, Changes: UserChanges{IsSJTU: &sjtuTrue}})
	exec(`UPDATE users SET nickname='百分%成员' WHERE id=2`)
	if found, err := svc.searchUsers(ctx, UserSearchIn{Query: "%", Role: accounts.RoleTournamentAdmin, Active: "yes", SJTU: "yes"}); err != nil || found.Total != 1 {
		t.Fatalf("search=%+v err=%v", found, err)
	}
	if home, err := svc.Home(ctx); err != nil || home.Setup == nil || len(home.Todo) == 0 {
		t.Fatalf("home=%+v err=%v", home, err)
	}

	reg := &api.Registry{}
	NewModule(NewService(nil, reg)).Routes(reg)
	for _, rt := range reg.Routes() {
		if rt.Pattern == "/api/admin/navigation" {
			continue
		}
		target := strings.ReplaceAll(strings.ReplaceAll(rt.Pattern, "{id}", "1"), "{rule}", "1")
		for _, v := range []*app.Viewer{nil, {ID: 2}} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(rt.Method, target, strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			reg.Handler(func(*http.Request) *app.Viewer { return v }).ServeHTTP(rec, req)
			want := 403
			if v == nil {
				want = 401
			}
			if rec.Code != want {
				t.Fatalf("%s %s=%d want %d", rt.Method, target, rec.Code, want)
			}
		}
	}
}
