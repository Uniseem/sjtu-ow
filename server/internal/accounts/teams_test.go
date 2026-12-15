package accounts

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestTeamsPublicAndAdminAPI(t *testing.T) {
	e := newEnv(t)
	realUser, _, memberCookie := e.createVerifiedUser("player@sjtu.edu.cn", "真实选手", "Pass12345678!", false, true)

	// Give the real user an avatar, a main role, and a game account.
	var realAvatarID, customAvatarID int64
	if err := e.d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		var err error
		realAvatarID, err = db.InsertID(ctx, tx, `INSERT INTO images (collection_id, title, file_name, width, height, file_size, created_at, version) VALUES (1, 'real-av', 'real.png', 256, 256, 100, '2026-06-01T00:00:00Z', 1)`)
		if err != nil {
			return err
		}
		customAvatarID, err = db.InsertID(ctx, tx, `INSERT INTO images (collection_id, title, file_name, width, height, file_size, created_at, version) VALUES (5, 'fake-av', 'fake.png', 256, 256, 100, '2026-06-01T00:00:00Z', 1)`)
		if err != nil {
			return err
		}
		nowUTC := db.FormatUTC(time.Now().UTC())
		st := tx.Step(ctx)
		st.Exec(`UPDATE users SET main_role='tank', motto='举盾向前，寸步不让。', show_rank=1, avatar_image_id=? WHERE id=?`, realAvatarID, realUser.ID)
		st.Exec(`INSERT INTO game_accounts (user_id, battletag, battletag_norm, rank_tank, ranks_updated_at, created_at, updated_at, version) VALUES (?, 'RealTank#1234', 'realtank#1234', 22, ?, ?, ?, 1)`, realUser.ID, nowUTC, nowUTC, nowUTC)
		return st.Err
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Empty database has no placeholder squads.
	res := e.call("GET", "/api/teams", nil, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("GET /api/teams status=%d body=%s", res.Code, res.Body.String())
	}
	var pub PublicTeamsOut
	if err := json.Unmarshal(res.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if len(pub.Teams) != 0 {
		t.Fatalf("expected empty public teams on fresh db, got %+v", pub.Teams)
	}

	// 2. Visitors and regular members cannot call admin team endpoints.
	if r := e.call("GET", "/api/admin/teams", nil, nil); r.Code != http.StatusUnauthorized {
		t.Fatalf("visitor GET /api/admin/teams expected 401, got %d", r.Code)
	}
	if r := e.call("POST", "/api/admin/teams", CreateSquadIn{Name: "非法建队"}, memberCookie); r.Code != http.StatusForbidden {
		t.Fatalf("member POST /api/admin/teams expected 403, got %d", r.Code)
	}

	// 3. Admin API key creates a visible squad and a hidden squad.
	r := e.call("POST", "/api/admin/teams", CreateSquadIn{
		Name:   "SJTU 校队一队",
		Badge:  "校队主力",
		Honors: []string{"高校赛四强"},
	}, adminKey)
	if r.Code != http.StatusOK {
		t.Fatalf("create squad failed: %d %s", r.Code, r.Body.String())
	}
	var squad AdminSquad
	if err := json.Unmarshal(r.Body.Bytes(), &squad); err != nil {
		t.Fatal(err)
	}
	if squad.Slug == "" || squad.Version != 1 || !squad.IsVisible {
		t.Fatalf("unexpected created squad: %+v", squad)
	}

	hidden := false
	if r := e.call("POST", "/api/admin/teams", CreateSquadIn{Name: "内部试训队", IsVisible: &hidden}, adminKey); r.Code != http.StatusOK {
		t.Fatalf("create hidden squad failed: %d %s", r.Code, r.Body.String())
	}

	// 4. Add a real user without overriding name/avatar/game_id/role -> inherits from user profile.
	r = e.call("POST", fmt.Sprintf("/api/admin/teams/%d/members", squad.ID), map[string]any{
		"user_id": realUser.ID,
		"captain": true,
		"heroes":  []string{"温斯顿", "D.Va"},
	}, adminKey)
	if r.Code != http.StatusOK {
		t.Fatalf("add real user failed: %d %s", r.Code, r.Body.String())
	}
	// Duplicate real user in the same squad is rejected.
	if dup := e.call("POST", fmt.Sprintf("/api/admin/teams/%d/members", squad.ID), map[string]any{"user_id": realUser.ID}, adminKey); dup.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on duplicate real user, got %d %s", dup.Code, dup.Body.String())
	}

	// 5. Add a custom/fictional member (no user_id) with custom avatar, name, game_id, heroes.
	if bad := e.call("POST", fmt.Sprintf("/api/admin/teams/%d/members", squad.ID), map[string]any{"role": "damage"}, adminKey); bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("fictional member without name must be 422, got %d", bad.Code)
	}
	missingImg := int64(999999)
	if badImg := e.call("POST", fmt.Sprintf("/api/admin/teams/%d/members", squad.ID), map[string]any{"name": "幽灵输出", "avatar_image_id": missingImg}, adminKey); badImg.Code != http.StatusUnprocessableEntity {
		t.Fatalf("non-existent avatar_image_id must be 422, got %d", badImg.Code)
	}
	if badRank := e.call("POST", fmt.Sprintf("/api/admin/teams/%d/members", squad.ID), map[string]any{"name": "非法段位", "rank_damage": 99}, adminKey); badRank.Code != http.StatusUnprocessableEntity {
		t.Fatalf("out-of-range rank_damage must be 422, got %d", badRank.Code)
	}
	r = e.call("POST", fmt.Sprintf("/api/admin/teams/%d/members", squad.ID), map[string]any{
		"name":            "未注册枪男",
		"game_id":         "GuestDPS#7777",
		"role":            "damage",
		"heroes":          []string{"猎空", "索杰恩"},
		"avatar_image_id": customAvatarID,
		"note":            "线下邀请",
		"rank_damage":     33,
	}, adminKey)
	if r.Code != http.StatusOK {
		t.Fatalf("add fictional member failed: %d %s", r.Code, r.Body.String())
	}
	if err := json.Unmarshal(r.Body.Bytes(), &squad); err != nil {
		t.Fatal(err)
	}
	if len(squad.Roster) != 2 {
		t.Fatalf("expected 2 members in roster, got %d", len(squad.Roster))
	}
	// Add two more members with empty declaration so public projection assigns distinct fallback/Hitokoto quotes.
	for _, gm := range []string{"Zen#3333", "Ana#4444"} {
		if add := e.call("POST", fmt.Sprintf("/api/admin/teams/%d/members", squad.ID), map[string]any{
			"name":    gm,
			"game_id": gm,
			"role":    "support",
		}, adminKey); add.Code != http.StatusOK {
			t.Fatalf("add empty-motto member failed: %d %s", add.Code, add.Body.String())
		}
	}

	// 6. Verify public projection: only visible squad, real user hydrated + linked + motto, fictional member with custom avatar, empty-motto members get distinct random quotes.
	res = e.call("GET", "/api/teams", nil, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("GET /api/teams status=%d", res.Code)
	}
	if err := json.Unmarshal(res.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if len(pub.Teams) != 1 {
		t.Fatalf("expected 1 visible squad, got %d", len(pub.Teams))
	}
	gotRoster := pub.Teams[0].Roster
	if len(gotRoster) != 4 {
		t.Fatalf("expected 4 public members, got %+v", gotRoster)
	}
	m0, m1, m2, m3 := gotRoster[0], gotRoster[1], gotRoster[2], gotRoster[3]
	if m0.UserID == nil || *m0.UserID != realUser.ID || m0.Name != "真实选手" || m0.GameID != "RealTank#1234" || m0.Role != "tank" || !m0.Captain || m0.AvatarImageID == nil || *m0.AvatarImageID != realAvatarID || m0.Motto != "举盾向前，寸步不让。" || m0.Quote != "" || m0.Ranks.Tank.Label != "钻石 3" || m0.Ranks.Damage.Label != "未定级" || m0.Ranks.Support.Label != "未定级" {
		t.Fatalf("real user hydration mismatch: %+v", m0)
	}
	if m1.UserID != nil || m1.Name != "未注册枪男" || m1.GameID != "GuestDPS#7777" || m1.Role != "damage" || m1.AvatarImageID == nil || *m1.AvatarImageID != customAvatarID || m1.Motto != "线下邀请" || m1.Quote != "" || m1.Ranks.Damage.Label != "宗师 2" || m1.Ranks.Tank.Label != "未定级" || m1.Ranks.Support.Label != "未定级" {
		t.Fatalf("fictional member projection mismatch: %+v", m1)
	}
	if m2.Motto != "" || m2.Quote == "" || m3.Motto != "" || m3.Quote == "" || m2.Quote == m3.Quote {
		t.Fatalf("expected distinct non-empty quotes for empty-motto members, got m2=%+v m3=%+v", m2, m3)
	}

	// Turning off show_rank on the real user hides inherited ranks on public teams.
	if err := e.d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		return db.Exec(ctx, tx, `UPDATE users SET show_rank=0 WHERE id=?`, realUser.ID)
	}); err != nil {
		t.Fatal(err)
	}
	resHidden := e.call("GET", "/api/teams", nil, nil)
	var pubHidden PublicTeamsOut
	if err := json.Unmarshal(resHidden.Body.Bytes(), &pubHidden); err != nil {
		t.Fatal(err)
	}
	if pubHidden.Teams[0].Roster[0].Ranks.Tank.Label != "未定级" {
		t.Fatalf("expected show_rank=0 to hide user tank rank, got %+v", pubHidden.Teams[0].Roster[0].Ranks)
	}

	// 7. Update fictional member (clear avatar, rename) & optimistic lock check on squad patch.
	if stale := e.call("PATCH", fmt.Sprintf("/api/admin/teams/%d", squad.ID), map[string]any{"base_version": 99, "changes": map[string]any{"badge": "新标签"}}, adminKey); stale.Code != http.StatusConflict {
		t.Fatalf("stale patch expected 409, got %d", stale.Code)
	}
	if ok := e.call("PATCH", fmt.Sprintf("/api/admin/team-members/%d", squad.Roster[1].ID), map[string]any{"name": "改名枪男", "clear_avatar": true, "clear_rank_damage": true}, adminKey); ok.Code != http.StatusOK {
		t.Fatalf("patch member failed: %d %s", ok.Code, ok.Body.String())
	}
	if del := e.call("DELETE", fmt.Sprintf("/api/admin/team-members/%d", squad.Roster[1].ID), nil, adminKey); del.Code != http.StatusOK {
		t.Fatalf("delete member failed: %d %s", del.Code, del.Body.String())
	}
	if delSquad := e.call("DELETE", fmt.Sprintf("/api/admin/teams/%d", squad.ID), nil, adminKey); delSquad.Code != http.StatusOK {
		t.Fatalf("delete squad failed: %d %s", delSquad.Code, delSquad.Body.String())
	}

	// 8. Standalone coaching group (kind="coach") defaults new members to role="coach" and rejects invalid kind.
	if badKind := e.call("POST", "/api/admin/teams", map[string]any{"name": "非法组别", "kind": "academy"}, adminKey); badKind.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on invalid kind, got %d", badKind.Code)
	}
	resCoach := e.call("POST", "/api/admin/teams", map[string]any{
		"name":    "SJTU 教练组",
		"slug":    "sjtu-coaches",
		"kind":    "coach",
		"badge":   "战术指导",
		"tagline": "赛训复盘与BP指导",
	}, adminKey)
	if resCoach.Code != http.StatusOK {
		t.Fatalf("create coach squad failed: %d %s", resCoach.Code, resCoach.Body.String())
	}
	var coachSquad AdminSquad
	if err := json.Unmarshal(resCoach.Body.Bytes(), &coachSquad); err != nil {
		t.Fatal(err)
	}
	if coachSquad.Kind != "coach" {
		t.Fatalf("expected kind=coach, got %q", coachSquad.Kind)
	}
	resAddCoach := e.call("POST", fmt.Sprintf("/api/admin/teams/%d/members", coachSquad.ID), map[string]any{
		"name":   "总教练",
		"heroes": []string{"安娜"},
	}, adminKey)
	if resAddCoach.Code != http.StatusOK {
		t.Fatalf("add coach member failed: %d %s", resAddCoach.Code, resAddCoach.Body.String())
	}
	if err := json.Unmarshal(resAddCoach.Body.Bytes(), &coachSquad); err != nil {
		t.Fatal(err)
	}
	if len(coachSquad.Roster) != 1 || coachSquad.Roster[0].Role != "coach" {
		t.Fatalf("expected default role=coach in coach squad, got %+v", coachSquad.Roster)
	}
}

func TestHitokotoQuotePoolFetchAndImmutability(t *testing.T) {
	step := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		step++
		switch step {
		case 1:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"hitokoto":"  体验宁静，化入瞳仁。 ","from":"守望先锋"}`))
		case 2:
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"hitokoto":"太短"}`))
		}
	}))
	defer srv.Close()

	pool := newSquadQuotePool([]string{"兜底名言甲"}, srv.URL)
	q1, err := fetchHitokotoQuote(context.Background(), pool.client, pool.endpoint)
	if err != nil || q1 != "体验宁静，化入瞳仁。" {
		t.Fatalf("expected trimmed hitokoto quote, got q=%q err=%v", q1, err)
	}
	pool.addQuote(q1)

	if _, err := fetchHitokotoQuote(context.Background(), pool.client, pool.endpoint); err == nil {
		t.Fatalf("expected error on HTTP 429")
	}
	if _, err := fetchHitokotoQuote(context.Background(), pool.client, pool.endpoint); err == nil {
		t.Fatalf("expected error on too-short quote")
	}

	orig := []PublicSquad{{
		ID:   1,
		Name: "测试队",
		Roster: []PublicSquadMember{
			{ID: 1, Name: "有宣言", Motto: "只打冲锋"},
			{ID: 2, Name: "无宣言A", Motto: ""},
			{ID: 3, Name: "无宣言B", Motto: ""},
		},
	}}
	filled := fillEmptySquadQuotesFrom(orig, pool)
	if orig[0].Roster[1].Quote != "" {
		t.Fatalf("fillEmptySquadQuotesFrom mutated cached input slice in place")
	}
	if filled[0].Roster[0].Quote != "" || filled[0].Roster[0].Motto != "只打冲锋" {
		t.Fatalf("member with motto should not get random quote: %+v", filled[0].Roster[0])
	}
	qa, qb := filled[0].Roster[1].Quote, filled[0].Roster[2].Quote
	if qa == "" || qb == "" || qa == qb {
		t.Fatalf("expected distinct quotes from seeded+fetched pool, got %q and %q", qa, qb)
	}
}
