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

type managementEnv struct {
	t   *testing.T
	d   *db.DB
	svc *Service
	ctx *app.Ctx
}

func managementFixture(t *testing.T) *managementEnv {
	t.Helper()
	database, err := db.Open(filepath.Join(t.TempDir(), "admin.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.Migrate(context.Background(), database); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	service := NewService(database, &api.Registry{})
	env := &managementEnv{t: t, d: database, svc: service, ctx: &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now), Viewer: &app.Viewer{ID: 1, Nickname: "站长", Superuser: true}}}
	env.exec(`INSERT INTO users(id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,is_superuser,show_rank,created_at,updated_at) VALUES(1,'admin@example.test','admin@example.test','h','站长',1,?,?,?,1,1,0,?,?)`, stamp(now), stamp(now), stamp(now), stamp(now), stamp(now))
	env.exec(`INSERT INTO users(id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,is_superuser,show_rank,created_at,updated_at) VALUES(2,'player@example.test','player@example.test','h','队员',1,?,?,?,1,0,0,?,?)`, stamp(now), stamp(now), stamp(now), stamp(now), stamp(now))
	env.exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES(2,'tournament_admin',?)`, stamp(now))
	return env
}
func stamp(value time.Time) string { return db.FormatUTC(value) }
func (env *managementEnv) exec(query string, args ...any) {
	env.t.Helper()
	if err := env.d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error { _, err := tx.ExecContext(ctx, query, args...); return err }); err != nil {
		env.t.Fatalf("query %s: %v", query, err)
	}
}
func (env *managementEnv) count(query string, args ...any) int {
	env.t.Helper()
	var count int
	if err := env.d.ReadPool().QueryRow(query, args...).Scan(&count); err != nil {
		env.t.Fatal(err)
	}
	return count
}
func managementStatus(t *testing.T, err error, want int) {
	t.Helper()
	var problem *api.Error
	if !errors.As(err, &problem) || problem.Status != want {
		t.Fatalf("error=%v want=%d", err, want)
	}
}

func TestUserPatchRulesRolesSearchAndHome(t *testing.T) {
	env := managementFixture(t)
	nickname := "新昵称"
	sjtu := false
	receipt, err := env.svc.patchUser(env.ctx, PatchUserIn{ID: 2, BaseVersion: 1, Changes: UserChanges{Nickname: &nickname, IsSJTU: &sjtu}})
	if err != nil || receipt.Version != 2 || len(receipt.Saved) != 2 {
		t.Fatalf("receipt=%+v err=%v", receipt, err)
	}
	blank := ""
	sjtu = true
	partial, err := env.svc.patchUser(env.ctx, PatchUserIn{ID: 2, BaseVersion: 2, Changes: UserChanges{Nickname: &blank, IsSJTU: &sjtu}})
	if err != nil || len(partial.Fields["nickname"]) == 0 || len(partial.Saved) != 1 || partial.Saved[0] != "is_sjtu" {
		t.Fatalf("partial=%+v err=%v", partial, err)
	}
	_, err = env.svc.patchUser(env.ctx, PatchUserIn{ID: 2, BaseVersion: 1, Changes: UserChanges{Nickname: &nickname}})
	managementStatus(t, err, 409)

	first, err := env.svc.addUserRule(env.ctx, AddUserRuleIn{ID: 2, Feature: "article_comment", Allowed: false, Note: "请先联系管理员"})
	if err != nil || len(first.Rules) != 1 || first.Rules[0].Allowed {
		t.Fatalf("rule=%+v err=%v", first, err)
	}
	if _, err := env.svc.addUserRule(env.ctx, AddUserRuleIn{ID: 2, Feature: "article_submit", Allowed: true, Note: "保留"}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.deleteUserRule(env.ctx, RuleIDIn{ID: 2, Rule: api.ID(featureID("article_comment"))}); err != nil {
		t.Fatal(err)
	}

	roles, err := env.svc.addRestriction(env.ctx, AddRestrictionIn{ID: 3, Feature: "article_submit", Note: "组限制"})
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles.Groups {
		if role.Name == accounts.RoleContributor && role.People != 2 {
			t.Fatalf("explicit allow did not override restriction: %+v", role)
		}
	}

	env.exec(`UPDATE users SET nickname='百分%成员' WHERE id=2`)
	found, err := env.svc.searchUsers(env.ctx, UserSearchIn{Query: "%", Role: accounts.RoleTournamentAdmin, Active: "yes", SJTU: "yes"})
	if err != nil || found.Total != 1 || len(found.Users) != 1 || found.Users[0].ID != 2 {
		t.Fatalf("filters=%+v err=%v", found, err)
	}

	now := stamp(env.ctx.Now())
	env.exec(`INSERT INTO worker_status(id,started_at,heartbeat_at) VALUES(1,?,?)`, now, now)
	env.svc.SetBackupStatusReader(func(context.Context, time.Time) ([]string, error) {
		return []string{"最近一次备份已经超过36小时"}, nil
	})
	page, err := env.svc.Home(env.ctx)
	if err != nil || page.Setup == nil {
		t.Fatalf("home=%+v err=%v", page, err)
	}
	backup := false
	for _, todo := range page.Todo {
		if strings.Contains(todo.Text, "备份已经") {
			backup = true
		}
	}
	if !backup {
		t.Fatalf("missing backup todo: %+v", page.Todo)
	}
}

func TestBackofficeRoutesGateBeforeDatabaseOrBodyMutation(t *testing.T) {
	registry := &api.Registry{}
	NewModule(NewService(nil, registry)).Routes(registry)
	for _, route := range registry.Routes() {
		if route.Pattern == "/api/admin/navigation" {
			continue
		}
		target := strings.ReplaceAll(strings.ReplaceAll(route.Pattern, "{id}", "1"), "{rule}", "1")
		for _, viewer := range []*app.Viewer{nil, {ID: 2}} {
			handler := registry.Handler(func(*http.Request) *app.Viewer { return viewer })
			request := httptest.NewRequest(route.Method, target, strings.NewReader(`{}`))
			request.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			expected := 403
			if viewer == nil {
				expected = 401
			}
			if recorder.Code != expected {
				t.Fatalf("%s %s=%d expected=%d body=%s", route.Method, target, recorder.Code, expected, recorder.Body.String())
			}
		}
	}
}
