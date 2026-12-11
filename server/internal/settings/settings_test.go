package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
)

func TestSettingsEditorMailAndBackup(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "settings.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,version,is_active,is_superuser,created_at,updated_at)
			VALUES (1,'admin@example.com','admin@example.com','x','站长',1,'2026-01-01','2026-01-01',1,1,1,'2026-01-01','2026-01-01')`)
		return err
	})
	const key = "01234567890123456789012345678901"
	svc := NewService(d, "https://sjtu.example", key)
	mod := NewModule(svc)
	ctx := &app.Ctx{Context: context.Background(), Clock: clock.Fixed(time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)), Viewer: &app.Viewer{ID: 1, Nickname: "站长", Superuser: true}}

	fallback := mail.SMTP{Host: "boot.example.test", FromAddr: "boot@example.test", Timeout: 3 * time.Second}
	if mc, err := svc.MailConfig(ctx.Context, fallback); err != nil || mc.Host != fallback.Host {
		t.Fatalf("bootstrap mail=%+v err=%v", mc, err)
	}

	initDTO, err := svc.Get(ctx.Context)
	if err != nil || initDTO.HasSmtpPassword {
		t.Fatalf("init=%+v err=%v", initDTO, err)
	}
	desc, badPort, games := "  社团介绍  ", 0, 2
	rec, err := svc.patchFields(ctx, &initDTO.Version, SettingsChanges{SiteDescription: &desc, SmtpPort: &badPort, MaxGameAccounts: &games})
	if err != nil || rec.Version != initDTO.Version+1 || len(rec.Fields["smtp_port"]) == 0 || rec.Values.SiteDescription != "社团介绍" || rec.Values.MaxGameAccounts != 2 {
		t.Fatalf("partial patch=%+v err=%v", rec, err)
	}

	host, sec, from, pass := "smtp.example.test", "tls", "noreply@example.test", "secret-smtp-123"
	up, err := svc.Update(ctx, UpdateSettingsInput{SmtpHost: &host, SmtpSecurity: &sec, FromAddress: &from, SmtpPassword: &pass})
	if err != nil || !up.HasSmtpPassword {
		t.Fatalf("update=%+v err=%v", up, err)
	}
	if raw, _ := json.Marshal(up); strings.Contains(string(raw), pass) {
		t.Fatal("secret leaked in DTO")
	}
	if mc, err := svc.MailConfig(ctx.Context, fallback); err != nil || mc.Host != host || mc.Password != pass || mc.Security != "starttls" {
		t.Fatalf("saved mail=%+v err=%v", mc, err)
	}

	reg := &api.Registry{}
	mod.Routes(reg)
	call := func(method, path, body string, v *app.Viewer) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		reg.Handler(func(*http.Request) *app.Viewer { return v }).ServeHTTP(rr, req)
		return rr
	}
	if r := call(http.MethodGet, "/api/admin/settings/backup", "", &app.Viewer{ID: 2}); r.Code != 403 {
		t.Fatalf("non-superuser=%d", r.Code)
	}
	if r := call(http.MethodPost, "/api/admin/settings/backup/secret", `{"secret_access_key":"s3-secret"}`, ctx.Viewer); r.Code != 200 || strings.Contains(r.Body.String(), "s3-secret") {
		t.Fatalf("backup secret=%d %s", r.Code, r.Body.String())
	}
	if r := call(http.MethodPatch, "/api/admin/settings/backup", `{"base_version":2,"changes":{"endpoint":"https://s3.example.test","bucket":"bk","access_key_id":"ak","enabled":true}}`, ctx.Viewer); r.Code != 200 {
		t.Fatalf("patch backup=%d %s", r.Code, r.Body.String())
	}
	if cfg, en, _, err := svc.StorageConfig(ctx.Context); err != nil || !en || cfg.SecretAccessKey != "s3-secret" {
		t.Fatalf("storage cfg=%+v en=%v err=%v", cfg, en, err)
	}
}
