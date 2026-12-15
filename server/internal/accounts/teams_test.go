package accounts

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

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
		st := tx.Step(ctx)
		st.Exec(`UPDATE users SET main_role='tank', avatar_image_id=? WHERE id=?`, realAvatarID, realUser.ID)
		st.Exec(`INSERT INTO game_accounts (user_id, battletag, battletag_norm, ranks_updated_at, created_at, updated_at, version) VALUES (?, 'RealTank#1234', 'realtank#1234', '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', 1)`, realUser.ID)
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
	r = e.call("POST", fmt.Sprintf("/api/admin/teams/%d/members", squad.ID), map[string]any{
		"name":            "未注册枪男",
		"game_id":         "GuestDPS#7777",
		"role":            "damage",
		"heroes":          []string{"猎空", "索杰恩"},
		"avatar_image_id": customAvatarID,
		"note":            "线下邀请",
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

	// 6. Verify public projection: only visible squad, real user hydrated + linked, fictional member with custom avatar.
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
	if len(gotRoster) != 2 {
		t.Fatalf("expected 2 public members, got %+v", gotRoster)
	}
	m0, m1 := gotRoster[0], gotRoster[1]
	if m0.UserID == nil || *m0.UserID != realUser.ID || m0.Name != "真实选手" || m0.GameID != "RealTank#1234" || m0.Role != "tank" || !m0.Captain || m0.AvatarImageID == nil || *m0.AvatarImageID != realAvatarID {
		t.Fatalf("real user hydration mismatch: %+v", m0)
	}
	if m1.UserID != nil || m1.Name != "未注册枪男" || m1.GameID != "GuestDPS#7777" || m1.Role != "damage" || m1.AvatarImageID == nil || *m1.AvatarImageID != customAvatarID {
		t.Fatalf("fictional member projection mismatch: %+v", m1)
	}

	// 7. Update fictional member (clear avatar, rename) & optimistic lock check on squad patch.
	if stale := e.call("PATCH", fmt.Sprintf("/api/admin/teams/%d", squad.ID), map[string]any{"base_version": 99, "changes": map[string]any{"badge": "新标签"}}, adminKey); stale.Code != http.StatusConflict {
		t.Fatalf("stale patch expected 409, got %d", stale.Code)
	}
	if ok := e.call("PATCH", fmt.Sprintf("/api/admin/team-members/%d", squad.Roster[1].ID), map[string]any{"name": "改名枪男", "clear_avatar": true}, adminKey); ok.Code != http.StatusOK {
		t.Fatalf("patch member failed: %d %s", ok.Code, ok.Body.String())
	}
	if del := e.call("DELETE", fmt.Sprintf("/api/admin/team-members/%d", squad.Roster[1].ID), nil, adminKey); del.Code != http.StatusOK {
		t.Fatalf("delete member failed: %d %s", del.Code, del.Body.String())
	}
	if delSquad := e.call("DELETE", fmt.Sprintf("/api/admin/teams/%d", squad.ID), nil, adminKey); delSquad.Code != http.StatusOK {
		t.Fatalf("delete squad failed: %d %s", delSquad.Code, delSquad.Body.String())
	}
}
