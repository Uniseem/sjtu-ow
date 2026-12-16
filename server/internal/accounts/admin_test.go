package accounts

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestRolesPermissionsRanksAndValidators(t *testing.T) {
	if len(CapsForRole(RoleContentEditor)) == 0 || CapsForRole("unknown") != nil {
		t.Fatal("CapsForRole mismatch")
	}
	if got := DerivedRoles(true, true, true, true); len(got) != 2 || got[0] != RoleSJTU || got[1] != RoleContributor {
		t.Fatalf("DerivedRoles mismatch: %v", got)
	}
	u := &User{ID: 1, IsActive: true, IsSJTU: false}
	if ok, err := CanUse(u, FeatureArticleComment, nil, map[string]map[app.Feature]bool{RoleExternal: {FeatureArticleComment: true}}, nil); err != nil || ok {
		t.Fatalf("expected role restriction to block external user: ok=%v err=%v", ok, err)
	}
	if ok, err := CanUse(u, FeatureArticleComment, map[app.Feature]bool{FeatureArticleComment: true}, map[string]map[app.Feature]bool{RoleExternal: {FeatureArticleComment: true}}, nil); err != nil || !ok {
		t.Fatalf("expected per-user allow rule to override role restriction: ok=%v err=%v", ok, err)
	}
	if _, err := CanUse(u, "nonexistent", nil, nil, nil); err == nil {
		t.Fatal("expected error on unknown feature")
	}

	// Rank decode/format/strength ordering: Platinum (19) < Emerald (41..45) < Diamond (20) < Top500 (40)
	em, top := 45, Top500Score
	if FormatRank(&em) != "翡翠 1" || FormatRank(&top) != Top500Label || !ValidRankScore(45) || ValidRankScore(46) {
		t.Fatalf("emerald/top500 format failed: %v %v", FormatRank(&em), FormatRank(&top))
	}
	if !(RankStrength(19) < RankStrength(41) && RankStrength(45) < RankStrength(20) && RankStrength(39) < RankStrength(Top500Score)) {
		t.Fatal("RankStrength competitive ordering broken")
	}
	if ValidateBattletag("Mercy") != nil || ValidateBattletag("Mercy#12345") != nil || ValidateBattletag("Mercy#abc") == nil {
		t.Fatal("ValidateBattletag regression")
	}
	if ValidateMotto("正常宣言") != nil || ValidateMotto("带链接 https://evil.com") == nil {
		t.Fatal("ValidateMotto regression")
	}
	if got := PublicPositions("support", "tank,support,damage"); strings.Join(got, ",") != "support,tank,damage" {
		t.Fatalf("PublicPositions order mismatch: %v", got)
	}
}

func TestAdminUserManagementRolesRulesAndPrivacy(t *testing.T) {
	e := newEnv(t)
	_, _, superCookie := e.createVerifiedUser("root@sjtu.edu.cn", "超管", "RootPass1234!", true, true)
	member, memTok, memCookie := e.createVerifiedUser("mem@sjtu.edu.cn", "普通成员", "MemPass12345!", false, false)

	// Non-superuser blocked from admin user endpoints
	if r := e.call("GET", "/api/admin/users/2", nil, memCookie); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member on admin users, got %d", r.Code)
	}
	// 335: no administrators — a former superuser's session is refused too;
	// management goes through the admin key.
	if r := e.call("GET", "/api/admin/users/2", nil, superCookie); r.Code != http.StatusForbidden {
		t.Fatalf("a former superuser's session must not manage, got %d", r.Code)
	}
	superCookie = adminKey

	// Assign roles & verify single-user feature rules + role restrictions in BuildViewer
	if r := e.call("PATCH", "/api/admin/users/2/roles", UpdateUserRolesInput{Roles: []string{RoleTournamentAdmin}}, superCookie); r.Code != http.StatusOK {
		t.Fatalf("assign stored role failed: %d %s", r.Code, r.Body.String())
	}
	if badRole := e.call("PATCH", "/api/admin/users/2/roles", UpdateUserRolesInput{Roles: []string{RoleSJTU}}, superCookie); badRole.Code != http.StatusBadRequest {
		t.Fatalf("derived role must not be assignable, got %d", badRole.Code)
	}
	if err := e.d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		st := tx.Step(ctx)
		st.Exec(`INSERT INTO feature_user_rules (user_id,feature,denied,created_at) VALUES (?,?,1,'2026-06-01T00:00:00Z')`, member.ID, string(FeatureArticleComment))
		st.Exec(`INSERT INTO feature_role_restrictions (role,feature,created_at) VALUES (?,?, '2026-06-01T00:00:00Z')`, RoleExternal, string(FeatureArticleSubmit))
		return st.Err
	}); err != nil {
		t.Fatal(err)
	}

	// BuildViewer: a stored role grants nothing any more (335); denied
	// features still apply.
	v, err := e.svc.BuildViewer(context.Background(), member.ID)
	if err != nil || v.HasCap(CapTournamentsManage) || v.Superuser || v.CanUse(FeatureArticleComment) || v.CanUse(FeatureArticleSubmit) {
		t.Fatalf("BuildViewer did not reflect no-admin/rules/restrictions: %+v err=%v", v, err)
	}
	root, err := queryUser(context.Background(), e.d.ReadPool(), "email_norm", "root@sjtu.edu.cn")
	if err != nil || root == nil || !root.IsSuperuser {
		t.Fatalf("the old superuser flag stays in the database: %+v %v", root, err)
	}
	if rv, err := e.svc.BuildViewer(context.Background(), root.ID); err != nil || rv.Superuser || rv.HasCap(CapMemberGroups) || !rv.HasCap(CapArticlesPublishOwn) {
		t.Fatalf("a former superuser is a contributor like everyone: %+v err=%v", rv, err)
	}

	// User detail JSON never leaks PasswordHash or registration email
	det := e.call("GET", "/api/admin/users/2", nil, superCookie)
	if det.Code != http.StatusOK || strings.Contains(det.Body.String(), "PasswordHash") || strings.Contains(det.Body.String(), "argon2") || strings.Contains(det.Body.String(), "mem@sjtu.edu.cn") {
		t.Fatalf("user detail leaked password hash or email: %d %s", det.Code, det.Body.String())
	}

	// Deactivate revokes sessions; reactivate restores access
	if deact := e.call("POST", "/api/admin/users/2/deactivate", DeactivateUserInput{Reason: "违规停用"}, superCookie); deact.Code != http.StatusOK {
		t.Fatalf("deactivate failed: %d %s", deact.Code, deact.Body.String())
	}
	if s, _ := e.sess.Lookup(context.Background(), memTok); s != nil {
		t.Fatal("deactivation did not revoke user sessions")
	}
	if react := e.call("POST", "/api/admin/users/2/activate", struct{}{}, superCookie); react.Code != http.StatusOK {
		t.Fatalf("reactivate failed: %d %s", react.Code, react.Body.String())
	}
}
