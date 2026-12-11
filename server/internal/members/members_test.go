package members

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestMembersShowcaseDetailAndAdminGroups(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "members.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	svc := NewService(d)
	t0 := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
			_, err := tx.ExecContext(ctx, q, args...)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	var seq int64
	mkUser := func(nick string) int64 {
		seq++
		ts := db.FormatUTC(t0.Add(time.Duration(seq) * time.Minute))
		exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (?,?,?,'h',?,1,?,?,?,1,?,?)`,
			seq, fmt.Sprintf("m%d@sjtu.example", seq), fmt.Sprintf("m%d@sjtu.example", seq), nick, ts, ts, ts, ts, ts)
		return seq
	}
	mkCtx := func(id int64, super bool, caps ...app.Cap) *app.Ctx {
		cm := map[app.Cap]struct{}{}
		for _, c := range caps {
			cm[c] = struct{}{}
		}
		return &app.Ctx{Context: context.Background(), Viewer: &app.Viewer{ID: id, EmailVerified: true, Superuser: super, Caps: cm}, Clock: clock.Fixed(t0)}
	}

	edID, a, b, unverified := mkUser("编辑"), mkUser("甲"), mkUser("乙"), mkUser("未验证")
	exec(`UPDATE users SET email_verified_at=NULL WHERE id=?`, unverified)
	exec(`UPDATE users SET main_role='tank',flex_roles='support,damage',motto='一句话',show_rank=1,show_contacts=1 WHERE id=?`, a)
	exec(`INSERT INTO game_accounts (user_id,battletag,battletag_norm,rank_tank,ranks_updated_at,created_at,updated_at) VALUES (?,'Hero#1234','hero#1234',20,?,?,?)`, a, db.FormatUTC(t0), db.FormatUTC(t0), db.FormatUTC(t0))
	exec(`INSERT INTO contacts (user_id,type,value,created_at,updated_at) VALUES (?,'qq','987654',?,?)`, a, db.FormatUTC(t0), db.FormatUTC(t0))

	ed := mkCtx(edID, false, accounts.CapMemberGroups)
	super := mkCtx(edID, true, accounts.CapMemberGroups)

	if _, err := svc.Detail(ed, unverified); err == nil {
		t.Fatal("unverified user should 404")
	}
	g, err := svc.CreateGroup(ed)
	if err != nil || g.Name != "" {
		t.Fatalf("create group=%+v err=%v", g, err)
	}
	name := "干部"
	up, err := svc.UpdateGroup(ed, g.ID, 1, GroupChanges{Name: &name})
	if err != nil || up.Version != 2 {
		t.Fatalf("update group=%+v err=%v", up, err)
	}
	if _, err := svc.AddMember(ed, g.ID, unverified); err == nil {
		t.Fatal("unverified add accepted")
	}
	gd, err := svc.AddMember(ed, g.ID, a)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.AddMember(ed, g.ID, b)
	if _, err := svc.SetTitle(ed, gd.Members[0].ID, strings.Repeat("长", 11)); err == nil {
		t.Fatal("11-char title accepted")
	}
	if _, err := svc.SetTitle(ed, gd.Members[0].ID, "社长、解说"); err != nil {
		t.Fatal(err)
	}
	gd2, _ := svc.GetGroup(ed, g.ID)
	if moved, err := svc.MoveMember(ed, gd2.Members[1].ID, -1); err != nil || moved.Members[0].UserID != b {
		t.Fatalf("move=%+v err=%v", moved, err)
	}
	if found, _ := svc.SearchPeople(ed, g.ID, "@sjtu"); len(found) != 0 {
		t.Fatal("editor should not search by email")
	}
	if found, _ := svc.SearchPeople(super, g.ID, "@sjtu"); len(found) == 0 || found[0].Email == "" {
		t.Fatalf("superuser email search failed: %+v", found)
	}

	wall, err := svc.Showcase(context.Background(), ShowcaseInput{Role: "flex"}, t0)
	if err != nil || wall.Total != 3 || len(wall.Members) != 1 || wall.Members[0].UserID != a || len(wall.Sections) != 1 {
		t.Fatalf("showcase=%+v err=%v", wall, err)
	}
	page, err := svc.Detail(mkCtx(a, false), a)
	if err != nil || !page.IsOwner || len(page.GameAccounts) != 1 || len(page.Contacts) != 1 || len(page.Groups) != 1 {
		t.Fatalf("detail=%+v err=%v", page, err)
	}
}
