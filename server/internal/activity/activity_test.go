package activity

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestActivityQueriesAndCSVFormulaGuard(t *testing.T) {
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
	svc := NewService(d, "https://ow.sjtu.edu.cn")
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
