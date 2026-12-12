package backoffice

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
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
		target := strings.NewReplacer("{id}", "1", "{rule}", "1", "{key}", "verify").Replace(rt.Pattern)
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

func TestMailPreviewAndActivityExtras(t *testing.T) {
	if len(MailCatalogue()) < 15 {
		t.Fatal("catalogue incomplete")
	}
	d, err := db.Open(filepath.Join(t.TempDir(), "act.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	ts, past := db.FormatUTC(now), db.FormatUTC(now.Add(-2*time.Hour))
	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		st := tx.Step(ctx)
		st.Exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (1,'a@sjtu.edu.cn','a@sjtu.edu.cn','h','星野',1,?,?,?,1,?,?)`, ts, ts, ts, ts, ts)
		st.Exec(`INSERT INTO game_accounts (id,user_id,battletag,battletag_norm,ranks_updated_at,created_at,updated_at) VALUES (1,1,'S#1','s#1',?,?,?)`, ts, ts, ts)
		st.Exec(`INSERT INTO tournaments (id,title,status,starts_at,registration_opens_at,registration_closes_at,created_at,updated_at) VALUES (1,'=危险杯','published',?,?,?,?,?)`, ts, past, ts, ts, ts)
		st.Exec(`INSERT INTO individual_signups (tournament_id,user_id,game_account_id,role_tank,role_damage,role_support,created_at,updated_at) VALUES (1,1,1,1,0,0,?,?)`, ts, ts)
		return st.Err
	}); err != nil {
		t.Fatal(err)
	}
	reg := &api.Registry{}
	svc := NewService(d, reg).WithSiteURL("https://ow.sjtu.edu.cn")
	v := &app.Viewer{ID: 1, EmailVerified: true, Superuser: true, Caps: map[app.Cap]struct{}{"admin.enter": {}}}
	mod := NewModule(svc)
	mod.SetViewerResolver(func(*http.Request) *app.Viewer { return v })
	mod.Routes(reg)
	h := reg.Handler(func(*http.Request) *app.Viewer { return v })
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/admin/mail-samples/verify/preview", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "482915") {
		t.Fatalf("preview=%d %s", rec.Code, rec.Body.String())
	}
	p, _ := DatesToPeriod("recent_30", "", "", now)
	evs, err := svc.QueryEvents(context.Background(), p)
	if err != nil || len(evs) != 1 || evs[0].Entries != 1 {
		t.Fatalf("evs=%+v err=%v", evs, err)
	}
	tot, err := svc.QueryTotals(context.Background(), p, evs)
	if err != nil || tot.TournamentPeople != 1 || tot.Members != 1 {
		t.Fatalf("totals=%+v err=%v", tot, err)
	}
	csvBytes, err := GenerateCSV(evs)
	if err != nil || !strings.Contains(string(csvBytes), "'=危险杯") {
		t.Fatalf("csv=%s err=%v", string(csvBytes), err)
	}
}

func TestModerationAndSettingsMerged(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "ms.sqlite"), db.WithWatchdog(10*time.Second, 0))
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
	reg := &api.Registry{}
	svc := NewService(d, reg).WithSiteURL("https://ow.sjtu.edu.cn").WithFieldKey("01234567890123456789012345678901")
	NewModule(svc).Routes(reg)
	_ = svc.Submit(context.Background(), TargetMotto, 2, "motto", "可疑宣言草稿", "/members/2/", 2)
	_ = svc.Submit(context.Background(), TargetMotto, 2, "motto", "可疑宣言正式版", "/members/2/", 2)
	_ = d.ExecTx(context.Background(), `UPDATE moderation_items SET risk='medium', checked_at=?`, ts)
	ctx := &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now), Viewer: &app.Viewer{ID: 1, EmailVerified: true, Superuser: true, Caps: map[app.Cap]struct{}{accounts.CapModerationReview: {}}}}
	list, err := svc.ListModeration(ctx, ModListInput{})
	if err != nil || list.Total != 1 || list.Items[0].Excerpt != "可疑宣言正式版" {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	id := list.Items[0].ID
	if _, err := svc.AskModerationAuthor(ctx, id, "请修改个人宣言"); err != nil {
		t.Fatalf("askAuthor=%v", err)
	}
	if _, err := svc.handleModeration(ctx, id, "handled", "已清空宣言", true); err != nil {
		t.Fatalf("handle=%v", err)
	}
	if det, err := svc.GetModeration(ctx, id); err != nil || len(det.HistoryRows) != 2 {
		t.Fatalf("detail=%+v err=%v", det, err)
	}
	if n, err := svc.CleanupModeration(context.Background(), now.Add(200*24*time.Hour)); err != nil || n != 1 {
		t.Fatalf("cleanup=%d err=%v", n, err)
	}
	initDTO, err := svc.GetSettings(ctx.Context)
	if err != nil || initDTO.HasSmtpPassword {
		t.Fatalf("init=%+v err=%v", initDTO, err)
	}
	host, sec, from, pass := "smtp.example.test", "tls", "noreply@example.test", "secret-smtp-123"
	_, _ = svc.patchSettingsFields(ctx, &initDTO.Version, SettingsChanges{SmtpHost: &host, SmtpSecurity: &sec, FromAddress: &from})
	up, err := svc.UpdateSettings(ctx, UpdateSettingsInput{SmtpPassword: &pass})
	if err != nil || !up.HasSmtpPassword {
		t.Fatalf("update=%+v err=%v", up, err)
	}
	if raw, _ := json.Marshal(up); strings.Contains(string(raw), pass) {
		t.Fatal("secret leaked in DTO")
	}
	if mc, err := svc.MailConfig(ctx.Context, mail.SMTP{}); err != nil || mc.Host != host || mc.Password != pass || mc.Security != "starttls" {
		t.Fatalf("saved mail=%+v err=%v", mc, err)
	}
	call := func(method, path, body string, v *app.Viewer) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		reg.Handler(func(*http.Request) *app.Viewer { return v }).ServeHTTP(rr, req)
		return rr
	}
	if r := call(http.MethodPost, "/api/admin/settings/backup/secret", `{"secret_access_key":"s3-secret"}`, ctx.Viewer); r.Code != 200 || strings.Contains(r.Body.String(), "s3-secret") {
		t.Fatalf("backup secret=%d %s", r.Code, r.Body.String())
	}
	if r := call(http.MethodPatch, "/api/admin/settings/backup", `{"base_version":2,"changes":{"endpoint":"https://s3.example.test","bucket":"bk","access_key_id":"ak","enabled":true}}`, ctx.Viewer); r.Code != 200 {
		t.Fatalf("patch backup=%d %s", r.Code, r.Body.String())
	}
}
