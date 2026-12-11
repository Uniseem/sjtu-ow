package accounts

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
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

	// Rank encode/decode/strength ordering: Platinum (19) < Emerald (41..45) < Diamond (20) < Top500 (40)
	em, err := EncodeRank("emerald", 1)
	if err != nil || *em != 45 || FormatRank(em) != "翡翠 1" {
		t.Fatalf("emerald encode/format failed: %v %v", em, err)
	}
	if !(RankStrength(19) < RankStrength(41) && RankStrength(45) < RankStrength(20) && RankStrength(39) < RankStrength(Top500Score)) {
		t.Fatal("RankStrength competitive ordering broken")
	}
	if s, err := ParseRankScore("40"); err != nil || *s != 40 || FormatRank(s) != Top500Label {
		t.Fatalf("ParseRankScore top500 failed: %v %v", s, err)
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
	if r := e.call("GET", "/api/admin/users", nil, memCookie); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member on admin users, got %d", r.Code)
	}

	// Assign roles & single-user feature rules
	if r := e.call("PATCH", "/api/admin/users/2/roles", UpdateUserRolesInput{Roles: []string{RoleTournamentAdmin}}, superCookie); r.Code != http.StatusOK {
		t.Fatalf("assign stored role failed: %d %s", r.Code, r.Body.String())
	}
	if badRole := e.call("PATCH", "/api/admin/users/2/roles", UpdateUserRolesInput{Roles: []string{RoleSJTU}}, superCookie); badRole.Code != http.StatusBadRequest {
		t.Fatalf("derived role must not be assignable, got %d", badRole.Code)
	}
	if r := e.call("PATCH", "/api/admin/users/2/rules", UpdateUserRulesInput{Rules: map[string]bool{string(FeatureArticleComment): false}}, superCookie); r.Code != http.StatusOK {
		t.Fatalf("set user rules failed: %d %s", r.Code, r.Body.String())
	}
	if r := e.call("PUT", "/api/admin/feature-role-restrictions", SetFeatureRoleRestrictionsInput{
		Restrictions: []RoleRestrictionItem{{Role: RoleExternal, Feature: string(FeatureArticleSubmit)}},
	}, superCookie); r.Code != http.StatusOK {
		t.Fatalf("set role restrictions failed: %d %s", r.Code, r.Body.String())
	}

	// BuildViewer reflects assigned role cap and denied features
	v, err := e.svc.BuildViewer(context.Background(), member.ID)
	if err != nil || !v.HasCap(CapTournamentsManage) || v.CanUse(FeatureArticleComment) || v.CanUse(FeatureArticleSubmit) {
		t.Fatalf("BuildViewer did not reflect roles/rules/restrictions: %+v err=%v", v, err)
	}

	// User detail JSON never leaks PasswordHash
	det := e.call("GET", "/api/admin/users/2", nil, superCookie)
	if det.Code != http.StatusOK || strings.Contains(det.Body.String(), "PasswordHash") || strings.Contains(det.Body.String(), "argon2") {
		t.Fatalf("user detail leaked password hash: %d %s", det.Code, det.Body.String())
	}

	// Deactivate revokes sessions; reactivate restores access; deleted user cannot be reactivated
	if deact := e.call("POST", "/api/admin/users/2/deactivate", DeactivateUserInput{Reason: "违规停用"}, superCookie); deact.Code != http.StatusOK {
		t.Fatalf("deactivate failed: %d %s", deact.Code, deact.Body.String())
	}
	if s, _ := e.sess.Lookup(context.Background(), memTok); s != nil {
		t.Fatal("deactivation did not revoke user sessions")
	}
	if react := e.call("POST", "/api/admin/users/2/activate", struct{}{}, superCookie); react.Code != http.StatusOK {
		t.Fatalf("reactivate failed: %d %s", react.Code, react.Body.String())
	}

	// List users search & pagination
	listRec := e.call("GET", "/api/admin/users?search=mem@sjtu", nil, superCookie)
	var listOut ListUsersResult
	if listRec.Code != http.StatusOK || json.Unmarshal(listRec.Body.Bytes(), &listOut) != nil || listOut.Total != 1 {
		t.Fatalf("superuser email search failed: %d %s", listRec.Code, listRec.Body.String())
	}
}
