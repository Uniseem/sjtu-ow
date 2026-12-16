package accounts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
)

type recordSink struct{ got []string }

func (r *recordSink) Submit(_ context.Context, kind string, _ int64, _, text, _ string, _ int64) error {
	r.got = append(r.got, kind+":"+text)
	return nil
}

type dummyMedia struct {
	d       *db.DB
	lastID  int64
	deleted []int64
}

func (m *dummyMedia) Upload(ctx *app.Ctx, in media.UploadInput) (*media.Image, error) {
	m.lastID++
	_ = m.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(txCtx, `INSERT INTO images (id, title, file_name, file_size, width, height, created_at, version) VALUES (?, ?, ?, 100, 10, 10, '2026-01-01', 1)`, m.lastID, in.Title, in.FileName)
		return err
	})
	return &media.Image{ID: m.lastID, FileName: in.FileName, Title: in.Title}, nil
}

func (m *dummyMedia) DeleteImageFiles(id int64) { m.deleted = append(m.deleted, id) }
func (m *dummyMedia) RetireUnusedUserAvatar(_ *app.Ctx, id int64) error {
	m.deleted = append(m.deleted, id)
	return nil
}

func TestProfileGameAccountsContactsAndVersionedPatches(t *testing.T) {
	e := newEnv(t)
	sink := &recordSink{}
	e.svc.SetModeration(sink)
	u, _, cookie := e.createVerifiedUser("player@sjtu.edu.cn", "源氏", "PlayerPass123!", true, false)
	_, _, otherCookie := e.createVerifiedUser("other@sjtu.edu.cn", "半藏", "PlayerPass123!", false, false)

	// Profile patch with optimistic locking, partial validation, and moderation submission
	v1 := int64(1)
	newNick, newMotto, badMain, flex := "岛田源氏", "龙神之剑", "healer", "damage,support"
	pRec := e.call("PATCH", "/api/me/profile", map[string]any{
		"base_version": v1,
		"changes":      map[string]any{"nickname": newNick, "motto": newMotto, "main_role": badMain, "flex_roles": flex, "show_contacts": true},
	}, cookie)
	if pRec.Code != http.StatusOK || !strings.Contains(pRec.Body.String(), `"main_role"`) {
		t.Fatalf("partial profile patch unexpected: %d %s", pRec.Code, pRec.Body.String())
	}
	if len(sink.got) != 2 || sink.got[0] != "nickname:岛田源氏" || sink.got[1] != "motto:龙神之剑" {
		t.Fatalf("moderation not triggered: %v", sink.got)
	}
	// Stale base_version returns 409
	if stale := e.call("PATCH", "/api/me/profile", map[string]any{"base_version": v1, "changes": map[string]any{"motto": "冲突"}}, cookie); stale.Code != http.StatusConflict {
		t.Fatalf("expected 409 on stale profile patch, got %d", stale.Code)
	}

	// Game accounts: optional # suffix, rank strength (Emerald between Platinum and Diamond), null vs omitted rank patch
	tankScore, emScore := 18, 43 // Platinum 2, Emerald 3
	g1Rec := e.call("POST", "/api/me/game-accounts", AddGameAccountInput{Battletag: "GenjiOnly", RankTank: &tankScore}, cookie)
	if g1Rec.Code != http.StatusOK {
		t.Fatalf("add game account without # failed: %d %s", g1Rec.Code, g1Rec.Body.String())
	}
	var ga1 GameAccountResult
	_ = json.Unmarshal(g1Rec.Body.Bytes(), &ga1)

	// 359: incomplete battletag (no #digits) without contact is not yet signup-ready
	profIncomplete := e.call("GET", "/api/me/profile", nil, cookie)
	if profIncomplete.Code != http.StatusOK || !strings.Contains(profIncomplete.Body.String(), `"is_complete":false`) || !strings.Contains(profIncomplete.Body.String(), `"游戏 ID 或联系方式"`) {
		t.Fatalf("expected incomplete profile when battletag lacks # suffix and no contact: %d %s", profIncomplete.Code, profIncomplete.Body.String())
	}

	if dup := e.call("POST", "/api/me/game-accounts", AddGameAccountInput{Battletag: "genjionly"}, otherCookie); dup.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected duplicate battletag rejection, got %d", dup.Code)
	}
	// Explicit null clears rank_tank, while rank_damage is set to Emerald; adding #1234 completes profile EVEN WITHOUT contacts!
	gp := e.call("PATCH", "/api/me/game-accounts/1", map[string]any{
		"base_version": ga1.Version,
		"changes":      map[string]any{"battletag": "Genji#1234", "rank_tank": nil, "rank_damage": emScore},
	}, cookie)
	if gp.Code != http.StatusOK || !strings.Contains(gp.Body.String(), `"翡翠 3"`) || !strings.Contains(gp.Body.String(), `"tank_label":"未定级"`) {
		t.Fatalf("game patch null/emerald semantics failed: %d %s", gp.Code, gp.Body.String())
	}
	profCompleteNoContact := e.call("GET", "/api/me/profile", nil, cookie)
	if profCompleteNoContact.Code != http.StatusOK || !strings.Contains(profCompleteNoContact.Body.String(), `"is_complete":true`) || !strings.Contains(profCompleteNoContact.Body.String(), `"profile_gaps":[]`) {
		t.Fatalf("expected complete profile with #1234 battletag even with zero contacts (359): %d %s", profCompleteNoContact.Code, profCompleteNoContact.Body.String())
	}
	// Non-owner gets 404
	if nonOwner := e.call("PATCH", "/api/me/game-accounts/1", map[string]any{"base_version": 2, "changes": map[string]any{"battletag": "Steal"}}, otherCookie); nonOwner.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for non-owner game patch, got %d", nonOwner.Code)
	}

	// Block deleting game account used in an active tournament signup
	_ = e.d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, _ = tx.ExecContext(ctx, `INSERT INTO tournaments (id, title, status, created_at, updated_at) VALUES (1, '春季赛', 'published', '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z')`)
		_, err := tx.ExecContext(ctx, `INSERT INTO individual_signups (tournament_id, user_id, game_account_id, role_damage, created_at, updated_at) VALUES (1, ?, ?, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z')`, u.ID, ga1.ID)
		return err
	})
	if blocked := e.call("DELETE", "/api/me/game-accounts/1", nil, cookie); blocked.Code != http.StatusBadRequest {
		t.Fatalf("expected active signup to block game account delete, got %d", blocked.Code)
	}

	// Concurrent contact creation returns clean 422 field rejection (never 500)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			codes[idx] = e.call("POST", "/api/me/contacts", AddContactInput{Type: ContactQQ, Value: "12345678"}, cookie).Code
		}(i)
	}
	wg.Wait()
	if !((codes[0] == 200 && codes[1] == 422) || (codes[0] == 422 && codes[1] == 200)) {
		t.Fatalf("expected one 200 and one 422 on concurrent contact creation, got %v", codes)
	}

	// Profile now complete; 180+ days marks rank expired
	e.clk.Advance(181 * 24 * time.Hour)
	freshTok, _ := e.sess.Create(context.Background(), u.ID)
	prof := e.call("GET", "/api/me/profile", nil, &http.Cookie{Name: "ow_session", Value: freshTok})
	if prof.Code != http.StatusOK || !strings.Contains(prof.Body.String(), `"is_complete":true`) || !strings.Contains(prof.Body.String(), `"is_expired":true`) {
		t.Fatalf("profile complete/expired rank check failed: %d %s", prof.Code, prof.Body.String())
	}
}

func TestAvatarLifecycleReviewAndAccountDeletionPrivacy(t *testing.T) {
	e := newEnv(t)
	dm := &dummyMedia{d: e.d}
	e.svc.SetMedia(dm)

	u, _, cookie := e.createVerifiedUser("ava@sjtu.edu.cn", "天使", "MercyPass123!", true, false)

	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
	up1 := e.call("POST", "/api/me/avatar", UploadAvatarIn{FileName: "a1.png", DataURL: dataURL}, cookie)
	if up1.Code != http.StatusOK {
		t.Fatalf("avatar upload 1 failed: %d %s", up1.Code, up1.Body.String())
	}
	up2 := e.call("POST", "/api/me/avatar", UploadAvatarIn{FileName: "a2.png", DataURL: dataURL}, cookie)
	if up2.Code != http.StatusOK || len(dm.deleted) != 1 || dm.deleted[0] != 1 {
		t.Fatalf("second avatar upload should retire first upload: code=%d deleted=%v", up2.Code, dm.deleted)
	}

	// Re-upload avatar 3, add group membership + signup + old held letter, then export & delete account
	_ = e.call("POST", "/api/me/avatar", UploadAvatarIn{FileName: "a3.png", DataURL: dataURL}, cookie)
	if err := e.d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO member_groups (id, name, created_at, updated_at) VALUES (1, '核心组', '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z')`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO member_group_memberships (group_id, user_id, title) VALUES (1, ?, '成员')`, u.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tournaments (id, title, status, created_at, updated_at) VALUES (2, '夏季赛', 'published', '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z')`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO individual_signups (tournament_id, user_id, role_support, created_at, updated_at) VALUES (2, ?, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z')`, u.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO held_letters (batch, actor_id, letter, recipients, state, created_at) VALUES ('old-batch', ?, '{}', '[]', 'waiting', '2026-06-01T00:00:00Z')`, u.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	exp := e.call("GET", "/api/me/export", nil, cookie)
	if exp.Code != http.StatusOK || strings.Contains(exp.Body.String(), "PasswordHash") || !strings.Contains(exp.Body.String(), "核心组") {
		t.Fatalf("export unexpected: %d %s", exp.Code, exp.Body.String())
	}

	del := e.call("POST", "/api/auth/delete-account", DeleteAccountInput{Password: "MercyPass123!"}, cookie)
	if del.Code != http.StatusOK {
		t.Fatalf("delete account failed: %d %s", del.Code, del.Body.String())
	}

	var nick, email string
	var grpCnt, sigCnt, heldCnt int
	_ = e.d.ReadPool().QueryRow(`SELECT nickname, email FROM users WHERE id=?`, u.ID).Scan(&nick, &email)
	_ = e.d.ReadPool().QueryRow(`SELECT (SELECT COUNT(*) FROM member_group_memberships WHERE user_id=?),(SELECT COUNT(*) FROM individual_signups WHERE user_id=?),(SELECT COUNT(*) FROM held_letters WHERE actor_id=?)`, u.ID, u.ID, u.ID).Scan(&grpCnt, &sigCnt, &heldCnt)
	if nick != "已注销用户" || !strings.HasSuffix(email, "@deleted.invalid") || grpCnt != 0 || sigCnt != 0 || heldCnt != 0 {
		t.Fatalf("account deletion left PII/relations: nick=%q email=%q grp=%d sig=%d held=%d", nick, email, grpCnt, sigCnt, heldCnt)
	}
}

func TestMembersShowcaseDetailAndAdminGroups(t *testing.T) {
	e := newEnv(t)
	t0 := e.clk.Now()
	var seq int64
	mkUser := func(nick string) int64 {
		seq++
		ts := db.FormatUTC(t0.Add(time.Duration(seq) * time.Minute))
		_ = e.d.ExecTx(context.Background(), `INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (?,?,?,'h',?,1,?,?,?,1,?,?)`,
			seq, fmt.Sprintf("m%d@sjtu.example", seq), fmt.Sprintf("m%d@sjtu.example", seq), nick, ts, ts, ts, ts, ts)
		return seq
	}
	mkCtx := func(id int64, super bool, caps ...app.Cap) *app.Ctx {
		cm := map[app.Cap]struct{}{}
		for _, c := range caps {
			cm[c] = struct{}{}
		}
		return &app.Ctx{Context: context.Background(), Viewer: &app.Viewer{ID: id, EmailVerified: true, Superuser: super, Caps: cm}, Clock: e.clk}
	}
	edID, a, b, unverified := mkUser("编辑"), mkUser("甲"), mkUser("乙"), mkUser("未验证")
	_ = e.d.ExecTx(context.Background(), `UPDATE users SET email_verified_at=NULL WHERE id=?`, unverified)
	_ = e.d.ExecTx(context.Background(), `UPDATE users SET main_role='tank',flex_roles='support,damage',motto='一句话',show_rank=1,show_contacts=1 WHERE id=?`, a)
	_ = e.d.ExecTx(context.Background(), `INSERT INTO game_accounts (user_id,battletag,battletag_norm,rank_tank,ranks_updated_at,created_at,updated_at) VALUES (?,'Hero#1234','hero#1234',20,?,?,?)`, a, db.FormatUTC(t0), db.FormatUTC(t0), db.FormatUTC(t0))
	_ = e.d.ExecTx(context.Background(), `INSERT INTO contacts (user_id,type,value,created_at,updated_at) VALUES (?,'qq','987654',?,?)`, a, db.FormatUTC(t0), db.FormatUTC(t0))
	ed, super := mkCtx(edID, false, CapMemberGroups), mkCtx(edID, true, CapMemberGroups)
	if _, err := e.svc.MemberDetail(ed, unverified); err == nil {
		t.Fatal("unverified user should 404")
	}
	g, err := e.svc.CreateMemberGroup(ed)
	if err != nil {
		t.Fatal(err)
	}
	name := "干部"
	if up, err := e.svc.UpdateMemberGroup(ed, g.ID, 1, GroupChanges{Name: &name}); err != nil || up.Version != 2 {
		t.Fatalf("update group=%+v err=%v", up, err)
	}
	gd, err := e.svc.AddGroupMember(ed, g.ID, a)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = e.svc.AddGroupMember(ed, g.ID, b)
	if _, err := e.svc.SetGroupMemberTitle(ed, gd.Members[0].ID, "社长、解说"); err != nil {
		t.Fatal(err)
	}
	gd2, _ := e.svc.GetMemberGroup(ed, g.ID)
	if moved, err := e.svc.MoveGroupMember(ed, gd2.Members[1].ID, -1); err != nil || moved.Members[0].UserID != b {
		t.Fatalf("move=%+v err=%v", moved, err)
	}
	if gd2, err := e.svc.GetMemberGroup(super, g.ID); err != nil || len(gd2.Members) == 0 || gd2.Members[0].Email != "" {
		t.Fatalf("member group leaked email: %+v err=%v", gd2, err)
	}
	if found, _ := e.svc.SearchGroupPeople(super, g.ID, "@sjtu"); len(found) != 0 {
		t.Fatalf("email search should not match: %+v", found)
	}
	if found, err := e.svc.SearchGroupPeople(super, g.ID, "编辑"); err != nil || len(found) != 1 || found[0].Email != "" {
		t.Fatalf("nickname search failed or leaked email: %+v err=%v", found, err)
	}
	if wall, err := e.svc.ShowcaseMembers(context.Background(), ShowcaseInput{Role: "flex"}, t0); err != nil || wall.Total != 3 || len(wall.Members) != 1 || len(wall.Sections) != 1 {
		t.Fatalf("showcase=%+v err=%v", wall, err)
	}
	if page, err := e.svc.MemberDetail(mkCtx(a, false), a); err != nil || !page.IsOwner || len(page.GameAccounts) != 1 || len(page.Contacts) != 1 || len(page.Groups) != 1 {
		t.Fatalf("detail=%+v err=%v", page, err)
	}
}

// 328: a member picks the name card background from the official hero
// banners; anything off the list is a field error and keeps the old value,
// and the choice shows on the member wall, the member page and the export.
func TestNamecardChoiceIsValidatedAndShownOnTheCards(t *testing.T) {
	e := newEnv(t)
	u, _, cookie := e.createVerifiedUser("card@sjtu.edu.cn", "名片", "PlayerPass123!", true, false)
	prof := e.call("GET", "/api/me/profile", nil, cookie)
	if prof.Code != http.StatusOK || !strings.Contains(prof.Body.String(), `"namecard":""`) {
		t.Fatalf("a new profile picks its card by number: %d %s", prof.Code, prof.Body.String())
	}
	ok := e.call("PATCH", "/api/me/profile", map[string]any{"base_version": 1, "changes": map[string]any{"namecard": "tracer"}}, cookie)
	if ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), `"saved":["namecard"]`) || !strings.Contains(ok.Body.String(), `"namecard":"tracer"`) {
		t.Fatalf("choosing an official banner should save: %d %s", ok.Code, ok.Body.String())
	}
	bad := e.call("PATCH", "/api/me/profile", map[string]any{"base_version": 2, "changes": map[string]any{"namecard": "../../etc/passwd"}}, cookie)
	if !strings.Contains(bad.Body.String(), `"namecard":["请选择列表中的名片背景。"]`) || !strings.Contains(bad.Body.String(), `"namecard":"tracer"`) || strings.Contains(bad.Body.String(), `"saved":["namecard"]`) {
		t.Fatalf("a slug off the list must be refused and leave the choice: %d %s", bad.Code, bad.Body.String())
	}
	page, err := e.svc.MemberDetail(&app.Ctx{Context: context.Background(), Clock: e.clk}, u.ID)
	if err != nil || page.Card.Namecard != "tracer" {
		t.Fatalf("member page card=%+v err=%v", page, err)
	}
	wall, err := e.svc.ShowcaseMembers(context.Background(), ShowcaseInput{}, e.clk.Now().Add(time.Minute))
	if err != nil || len(wall.Members) != 1 || wall.Members[0].Namecard != "tracer" {
		t.Fatalf("member wall=%+v err=%v", wall, err)
	}
	if back := e.call("PATCH", "/api/me/profile", map[string]any{"base_version": 2, "changes": map[string]any{"namecard": ""}}, cookie); !strings.Contains(back.Body.String(), `"namecard":""`) {
		t.Fatalf("empty goes back to picking by number: %s", back.Body.String())
	}
	for _, slug := range NamecardBanners {
		if !ValidNamecard(slug) {
			t.Fatalf("listed banner %q refused", slug)
		}
	}
	if len(NamecardBanners) != 41 || ValidNamecard("Tracer") || ValidNamecard("tracer ") {
		t.Fatalf("the list is the 41 lower-case slugs, exact match only")
	}
}

// 334: the member wall comes in a fresh random order on every request, the
// same people each time; groups keep the order set in the back office.
func TestShowcaseMembersComeInRandomOrder(t *testing.T) {
	e := newEnv(t)
	t0 := e.clk.Now()
	for i := 1; i <= 8; i++ {
		ts := db.FormatUTC(t0.Add(time.Duration(i) * time.Minute))
		_ = e.d.ExecTx(context.Background(), `INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (?,?,?,'h',?,1,?,?,?,1,?,?)`,
			i, fmt.Sprintf("r%d@sjtu.example", i), fmt.Sprintf("r%d@sjtu.example", i), fmt.Sprintf("成员%d", i), ts, ts, ts, ts, ts)
	}
	orders := map[string]bool{}
	for range 25 {
		wall, err := e.svc.ShowcaseMembers(context.Background(), ShowcaseInput{}, t0)
		if err != nil || len(wall.Members) != 8 {
			t.Fatalf("wall=%+v err=%v", wall, err)
		}
		ids := make([]int64, 0, 8)
		for _, m := range wall.Members {
			ids = append(ids, m.UserID)
		}
		orders[fmt.Sprint(ids)] = true
		slices.Sort(ids)
		if fmt.Sprint(ids) != "[1 2 3 4 5 6 7 8]" {
			t.Fatalf("the same eight people every time, got %v", ids)
		}
	}
	if len(orders) < 2 {
		t.Fatalf("25 requests all came in one order: %v", orders)
	}
}

// 372: each member may optionally choose 0..3 signature Overwatch heroes;
// slugs and Chinese names normalize to canonical Chinese names, >3 or unknown
// entries are rejected without clobbering the saved list, and public squad
// cards inherit a real member's heroes when the squad entry has none.
func TestUserHeroesSelectionValidationAndSquadInheritance(t *testing.T) {
	e := newEnv(t)
	u, _, cookie := e.createVerifiedUser("heroes@sjtu.edu.cn", "源氏玩家", "PlayerPass123!", true, false)

	prof := e.call("GET", "/api/me/profile", nil, cookie)
	if prof.Code != http.StatusOK || !strings.Contains(prof.Body.String(), `"heroes":[]`) {
		t.Fatalf("expected initial empty heroes array: %d %s", prof.Code, prof.Body.String())
	}

	// Select 3 heroes mixing slug, canonical Chinese name, alias, and duplicate
	ok := e.call("PATCH", "/api/me/profile", map[string]any{
		"base_version": 1,
		"changes":      map[string]any{"heroes": []string{"genji", "安娜", "genji", "士兵76"}},
	}, cookie)
	if ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), `"saved":["heroes"]`) || !strings.Contains(ok.Body.String(), `"heroes":["源氏","安娜","士兵：76"]`) {
		t.Fatalf("expected normalized 3 heroes saved: %d %s", ok.Code, ok.Body.String())
	}

	// Reject >3 distinct heroes and keep previous saved selection
	tooMany := e.call("PATCH", "/api/me/profile", map[string]any{
		"base_version": 2,
		"changes":      map[string]any{"heroes": []string{"源氏", "安娜", "温斯顿", "猎空"}},
	}, cookie)
	if !strings.Contains(tooMany.Body.String(), `"heroes":["常用英雄最多选择 3 位。"]`) || !strings.Contains(tooMany.Body.String(), `"heroes":["源氏","安娜","士兵：76"]`) {
		t.Fatalf("expected >3 heroes rejected cleanly: %d %s", tooMany.Code, tooMany.Body.String())
	}

	// Reject unknown hero name
	unknown := e.call("PATCH", "/api/me/profile", map[string]any{
		"base_version": 2,
		"changes":      map[string]any{"heroes": []string{"亚索"}},
	}, cookie)
	if !strings.Contains(unknown.Body.String(), `"heroes":["请选择列表中的守望先锋英雄。"]`) {
		t.Fatalf("expected unknown hero rejected: %d %s", unknown.Code, unknown.Body.String())
	}

	// Verify MemberDetail and ShowcaseMembers expose the chosen heroes
	page, err := e.svc.MemberDetail(&app.Ctx{Context: context.Background(), Clock: e.clk}, u.ID)
	if err != nil || !slices.Equal(page.Card.Heroes, []string{"源氏", "安娜", "士兵：76"}) {
		t.Fatalf("member detail heroes mismatch: %+v err=%v", page, err)
	}
	wall, err := e.svc.ShowcaseMembers(context.Background(), ShowcaseInput{}, e.clk.Now().Add(2*time.Minute))
	if err != nil || len(wall.Members) != 1 || !slices.Equal(wall.Members[0].Heroes, []string{"源氏", "安娜", "士兵：76"}) {
		t.Fatalf("showcase members heroes mismatch: %+v err=%v", wall, err)
	}

	// Verify PublicTeams inherits user's heroes when squad_members.heroes_json is empty
	now := db.FormatUTC(e.clk.Now())
	if err := e.d.ExecTx(context.Background(), `INSERT INTO squads (id, slug, name, kind, badge, tagline, honors_json, is_visible, sort_order, version, created_at, updated_at) VALUES (1, 'team-a', '交大一队', 'team', '', '', '[]', 1, 0, 1, ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if err := e.d.ExecTx(context.Background(), `INSERT INTO squad_members (squad_id, user_id, name, game_id, role, captain, heroes_json, note, sort_order, created_at, updated_at) VALUES (1, ?, '', '', 'damage', 0, '[]', '', 0, ?, ?)`, u.ID, now, now); err != nil {
		t.Fatal(err)
	}
	teams, err := PublicTeams(context.Background(), e.d.ReadPool())
	if err != nil || len(teams) != 1 || len(teams[0].Roster) != 1 || !slices.Equal(teams[0].Roster[0].Heroes, []string{"源氏", "安娜", "士兵：76"}) {
		t.Fatalf("expected squad member to inherit user heroes, got teams=%+v err=%v", teams, err)
	}

	// Clearing back to 0 optional heroes works cleanly
	cleared := e.call("PATCH", "/api/me/profile", map[string]any{
		"base_version": 2,
		"changes":      map[string]any{"heroes": []string{}},
	}, cookie)
	if cleared.Code != http.StatusOK || !strings.Contains(cleared.Body.String(), `"heroes":[]`) {
		t.Fatalf("expected clearing optional heroes to succeed: %d %s", cleared.Code, cleared.Body.String())
	}
	if len(UserHeroCatalog) != 55 {
		t.Fatalf("expected all 55 official heroes in catalog, got %d", len(UserHeroCatalog))
	}
}
