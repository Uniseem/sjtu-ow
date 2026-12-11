package agenda

import (
	"context"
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
)

func TestAgendaMineCalendarRenewAndICS(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "agenda.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	ts, fut := db.FormatUTC(now), db.FormatUTC(now.Add(24*time.Hour))
	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		st := tx.Step(ctx)
		st.Exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (1,'a@sjtu.edu.cn','a@sjtu.edu.cn','h','星野',1,?,?,?,1,?,?)`, ts, ts, ts, ts, ts)
		st.Exec(`INSERT INTO game_accounts (id,user_id,battletag,battletag_norm,ranks_updated_at,created_at,updated_at) VALUES (1,1,'S#1','s#1',?,?,?)`, ts, ts, ts)
		st.Exec(`INSERT INTO tournaments (id,title,status,starts_at,registration_opens_at,registration_closes_at,created_at,updated_at) VALUES (1,'周末杯','published',?,?,?,?,?)`, fut, ts, fut, ts, ts)
		st.Exec(`INSERT INTO individual_signups (tournament_id,user_id,game_account_id,role_tank,role_damage,role_support,created_at,updated_at) VALUES (1,1,1,1,0,0,?,?)`, ts, ts)
		return st.Err
	}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(d, "https://ow.sjtu.edu.cn", "test-signing-key-0123456789").WithClock(clock.Fixed(now))
	ctx := &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now), Viewer: &app.Viewer{ID: 1, EmailVerified: true}}
	items, err := svc.Mine(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	addr1, _ := svc.MyAddress(ctx)
	addr2, _ := svc.Renew(ctx)
	reg := &api.Registry{}
	NewModule(svc).Routes(reg)
	h := reg.Handler(func(*http.Request) *app.Viewer { return nil })
	recOld := httptest.NewRecorder()
	h.ServeHTTP(recOld, httptest.NewRequest(http.MethodGet, strings.TrimPrefix(addr1.URL, "https://ow.sjtu.edu.cn"), nil))
	if recOld.Code != 404 {
		t.Fatalf("expected revoked calendar URL 404, got %d", recOld.Code)
	}
	recNew := httptest.NewRecorder()
	h.ServeHTTP(recNew, httptest.NewRequest(http.MethodGet, strings.TrimPrefix(addr2.URL, "https://ow.sjtu.edu.cn"), nil))
	if recNew.Code != 200 || !strings.Contains(recNew.Body.String(), "BEGIN:VEVENT") {
		t.Fatalf("ics=%d %s", recNew.Code, recNew.Body.String())
	}
}
