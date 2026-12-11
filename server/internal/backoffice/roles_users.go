package backoffice

import (
	"context"
	"hash/fnv"
	"slices"
	"sort"
	"strings"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type (
	RoleGroup struct {
		ID           int64         `json:"id"`
		Name         string        `json:"name"`
		Label        string        `json:"label"`
		Summary      string        `json:"summary"`
		People       int           `json:"people"`
		Assignable   bool          `json:"assignable"`
		Restrictions []FeatureRule `json:"restrictions"`
	}
	RolesOut struct {
		Groups   []RoleGroup     `json:"groups"`
		Features []FeatureChoice `json:"features"`
	}
	AddRestrictionIn struct {
		ID      api.ID `path:"id"`
		Feature string `json:"feature"`
		Note    string `json:"note"`
	}
	UserSearchIn struct {
		Sort   string `query:"sort"`
		Query  string `query:"q"`
		Role   string `query:"role"`
		Active string `query:"active"`
		SJTU   string `query:"sjtu"`
		Page   int    `query:"page"`
	}
	UserRow struct {
		ID            int64    `json:"id"`
		Email         string   `json:"email"`
		Nickname      string   `json:"nickname"`
		IsSJTU        bool     `json:"is_sjtu"`
		IsActive      bool     `json:"is_active"`
		IsSuperuser   bool     `json:"is_superuser"`
		EmailVerified bool     `json:"email_verified"`
		CreatedAt     string   `json:"created_at"`
		Roles         []string `json:"roles"`
	}
	UserSearchOut struct {
		Users    []UserRow   `json:"users"`
		Total    int         `json:"total"`
		Page     int         `json:"page"`
		PageSize int         `json:"page_size"`
		Roles    []RoleGroup `json:"roles"`
	}
)

var standardRoles = []RoleGroup{
	{ID: 1, Name: accounts.RoleContentEditor, Label: "内容编辑", Summary: "改和发布所有文章、撤下别人的文章，改网站页面、文章分类、成员分组，查看和处理内容审核记录、撤下头像、隐藏评论。", Assignable: true},
	{ID: 2, Name: accounts.RoleCertifiedAuthor, Label: "认证作者", Summary: "写文章直接发布，能设文章网址、搜索描述和定时上线下线。", Assignable: true},
	{ID: 3, Name: accounts.RoleTournamentAdmin, Label: "活动管理员", Summary: "创建和管理活动、查看报名名单，能看报名者的联系方式。", Assignable: true},
	{ID: 5, Name: accounts.RoleContributor, Label: "投稿者", Summary: "验证过邮箱的成员都在这一组，由系统维护：能进后台写文章、发布和撤下自己的文章、上传投稿图片。", Assignable: false},
	{ID: 6, Name: accounts.RoleSJTU, Label: "交大用户", Summary: "按「是否来自交大」自动分组，本身没有后台权限，用来按组关功能。", Assignable: false},
	{ID: 7, Name: accounts.RoleExternal, Label: "校外用户", Summary: "按「是否来自交大」自动分组，本身没有后台权限，用来按组关功能。", Assignable: false},
}

func roleID(name string) int64 {
	for _, r := range standardRoles {
		if r.Name == name {
			return r.ID
		}
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return int64(h.Sum64()&((1<<52)-1)) + 100
}

func knownRoles(ctx context.Context, q db.DBTX) ([]RoleGroup, error) {
	out := append([]RoleGroup{}, standardRoles...)
	ids := map[int64]string{}
	for _, r := range out {
		ids[r.ID] = r.Name
	}
	names, err := db.QueryAll(ctx, q, func(r db.Scanner) (string, error) {
		var n string
		return n, r.Scan(&n)
	}, `SELECT role FROM user_roles UNION SELECT role FROM feature_role_restrictions ORDER BY role`)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if slices.ContainsFunc(standardRoles, func(r RoleGroup) bool { return r.Name == name }) {
			continue
		}
		id := roleID(name)
		if prev, ok := ids[id]; ok && prev != name {
			return nil, api.Invalid("角色编号冲突，请联系管理员。")
		}
		ids[id] = name
		out = append(out, RoleGroup{ID: id, Name: name, Label: name, Summary: "自己建的分组，用来按组关功能。", Assignable: true})
	}
	return out, nil
}

func roleByID(ctx context.Context, q db.DBTX, id int64) (RoleGroup, error) {
	roles, err := knownRoles(ctx, q)
	if err != nil {
		return RoleGroup{}, err
	}
	for _, r := range roles {
		if r.ID == id {
			return r, nil
		}
	}
	return RoleGroup{}, api.NotFound("角色不存在")
}

func readRoles(ctx context.Context, q db.DBTX) (RolesOut, error) {
	out := RolesOut{Groups: []RoleGroup{}, Features: append([]FeatureChoice{}, features...)}
	groups, err := knownRoles(ctx, q)
	if err != nil {
		return out, err
	}
	restrictions := map[string][]FeatureRule{}
	if _, err := db.QueryAll(ctx, q, func(r db.Scanner) (string, error) {
		var role string
		var rule FeatureRule
		err := r.Scan(&role, &rule.Feature, &rule.Note)
		if rule.ID = featureID(rule.Feature); err == nil && rule.ID > 0 {
			restrictions[role] = append(restrictions[role], rule)
		}
		return role, err
	}, `SELECT role, feature, note FROM feature_role_restrictions ORDER BY role, feature`); err != nil {
		return out, err
	}
	type person struct {
		id                              int64
		sjtu, active, verified, isSuper bool
	}
	people, err := db.QueryAll(ctx, q, func(r db.Scanner) (person, error) {
		var p person
		return p, r.Scan(&p.id, &p.sjtu, &p.active, &p.verified, &p.isSuper)
	}, `SELECT id, is_sjtu, is_active, email_verified_at IS NOT NULL, is_superuser FROM users`)
	if err != nil {
		return out, err
	}
	userRoles := map[int64][]string{}
	if _, err := db.QueryAll(ctx, q, func(r db.Scanner) (int64, error) {
		var id int64
		var role string
		err := r.Scan(&id, &role)
		userRoles[id] = append(userRoles[id], role)
		return id, err
	}, `SELECT user_id, role FROM user_roles`); err != nil {
		return out, err
	}
	subRules := map[int64]bool{}
	if _, err := db.QueryAll(ctx, q, func(r db.Scanner) (int64, error) {
		var id int64
		var denied bool
		err := r.Scan(&id, &denied)
		subRules[id] = !denied
		return id, err
	}, `SELECT user_id, denied FROM feature_user_rules WHERE feature=?`, string(accounts.FeatureArticleSubmit)); err != nil {
		return out, err
	}
	roleRestr := map[string]map[app.Feature]bool{}
	for role, rules := range restrictions {
		roleRestr[role] = map[app.Feature]bool{}
		for _, rule := range rules {
			roleRestr[role][app.Feature(rule.Feature)] = true
		}
	}
	counts := map[string]int{}
	for _, p := range people {
		if !p.active {
			continue
		}
		stored := userRoles[p.id]
		for _, role := range stored {
			counts[role]++
		}
		rules := map[app.Feature]bool{}
		if allowed, ok := subRules[p.id]; ok {
			rules[accounts.FeatureArticleSubmit] = allowed
		}
		canSubmit, err := accounts.CanUse(&accounts.User{ID: p.id, IsActive: p.active, IsSJTU: p.sjtu, IsSuperuser: p.isSuper}, accounts.FeatureArticleSubmit, rules, roleRestr, stored)
		if err != nil {
			return out, err
		}
		for _, role := range accounts.DerivedRoles(p.sjtu, p.active, p.verified, canSubmit) {
			counts[role]++
		}
	}
	for _, g := range groups {
		g.People, g.Restrictions = counts[g.Name], append([]FeatureRule{}, restrictions[g.Name]...)
		out.Groups = append(out.Groups, g)
	}
	return out, nil
}

func (s *Service) roles(ctx *app.Ctx, _ struct{}) (RolesOut, error) {
	if err := require(ctx, "", true); err != nil {
		return RolesOut{}, err
	}
	return readRoles(ctx.Context, s.d.ReadPool())
}

func (s *Service) addRestriction(ctx *app.Ctx, in AddRestrictionIn) (RolesOut, error) {
	if err := require(ctx, "", true); err != nil {
		return RolesOut{}, err
	}
	note, err := validateFeatureNote(in.Feature, in.Note)
	if err != nil {
		return RolesOut{}, err
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		role, err := roleByID(txCtx, tx, int64(in.ID))
		if err != nil {
			return err
		}
		var cnt int
		if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM feature_role_restrictions WHERE role=? AND feature=?`, role.Name, in.Feature).Scan(&cnt); err != nil {
			return err
		}
		if cnt > 0 {
			return api.InvalidFields(map[string][]string{"feature": {"这项功能已经关闭。"}})
		}
		if _, err := tx.ExecContext(txCtx, `INSERT INTO feature_role_restrictions (role, feature, note, created_at) VALUES (?, ?, ?, ?)`, role.Name, in.Feature, note, db.FormatUTC(ctx.Now().UTC())); err != nil {
			return err
		}
		return audit.Record(txCtx, tx, ctx.Viewer.ID, "role.restriction_add", "role", role.ID, map[string]any{"role": role.Name, "feature": in.Feature, "note": note}, ctx.Now().UTC())
	}); err != nil {
		return RolesOut{}, err
	}
	return readRoles(ctx.Context, s.d.ReadPool())
}

func (s *Service) deleteRestriction(ctx *app.Ctx, in RuleIDIn) (RolesOut, error) {
	if err := require(ctx, "", true); err != nil {
		return RolesOut{}, err
	}
	feature := featureName(int64(in.Rule))
	if feature == "" {
		return RolesOut{}, api.NotFound("功能限制不存在")
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		role, err := roleByID(txCtx, tx, int64(in.ID))
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(txCtx, `DELETE FROM feature_role_restrictions WHERE role=? AND feature=?`, role.Name, feature)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return api.NotFound("功能限制不存在")
		}
		return audit.Record(txCtx, tx, ctx.Viewer.ID, "role.restriction_delete", "role", role.ID, map[string]any{"role": role.Name, "feature": feature}, ctx.Now().UTC())
	}); err != nil {
		return RolesOut{}, err
	}
	return readRoles(ctx.Context, s.d.ReadPool())
}

func RoleNames() map[string]string {
	out := map[string]string{}
	for _, r := range standardRoles {
		out[r.Name] = r.Label
	}
	return out
}

func sortedRoles(viewer *app.Viewer) []string {
	if viewer.Superuser {
		return []string{"超级管理员"}
	}
	names, keys := RoleNames(), make([]string, 0, len(viewer.Roles))
	for k := range viewer.Roles {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, len(keys))
	for i, k := range keys {
		if lbl, ok := names[k]; ok {
			out[i] = lbl
		} else {
			out[i] = k
		}
	}
	return out
}

const contributorWhere = `u.is_active=1 AND u.email_verified_at IS NOT NULL AND (
 u.is_superuser=1 OR EXISTS (SELECT 1 FROM feature_user_rules ur WHERE ur.user_id=u.id AND ur.feature='article_submit' AND ur.denied=0) OR (
  NOT EXISTS (SELECT 1 FROM feature_user_rules ur WHERE ur.user_id=u.id AND ur.feature='article_submit') AND
  NOT EXISTS (SELECT 1 FROM feature_role_restrictions rr WHERE rr.feature='article_submit' AND (
   rr.role='contributor' OR rr.role=CASE WHEN u.is_sjtu=1 THEN 'sjtu_user' ELSE 'external_user' END OR
   EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id=u.id AND ur.role=rr.role)
  ))
 )
)`

func (s *Service) searchUsers(ctx *app.Ctx, in UserSearchIn) (UserSearchOut, error) {
	if err := require(ctx, "", true); err != nil {
		return UserSearchOut{}, err
	}
	q := s.d.ReadPool()
	out := UserSearchOut{Users: []UserRow{}, Roles: []RoleGroup{}, Page: max(in.Page, 1), PageSize: 50}
	if out.Page > 1000000 {
		return out, api.Invalid("页码超出范围。")
	}
	roles, err := knownRoles(ctx.Context, q)
	if err != nil {
		return out, err
	}
	out.Roles = roles
	if in.Role != "" && !slices.ContainsFunc(roles, func(r RoleGroup) bool { return r.Name == in.Role }) {
		return out, api.InvalidFields(map[string][]string{"role": {"请选择有效角色。"}})
	}
	clauses, args := []string{"1=1"}, []any{}
	if kw := strings.TrimSpace(in.Query); kw != "" {
		esc := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(kw) + "%"
		clauses, args = append(clauses, `(u.nickname LIKE ? ESCAPE '\' OR u.email LIKE ? ESCAPE '\')`), append(args, esc, esc)
	}
	for _, f := range []struct{ k, col, v string }{{"active", "u.is_active", in.Active}, {"sjtu", "u.is_sjtu", in.SJTU}} {
		if f.v == "" {
			continue
		}
		if f.v != "yes" && f.v != "no" {
			return out, api.InvalidFields(map[string][]string{f.k: {"请选择有效条件。"}})
		}
		clauses, args = append(clauses, f.col+"=?"), append(args, db.BoolInt(f.v == "yes"))
	}
	switch in.Role {
	case "":
	case accounts.RoleSJTU:
		clauses = append(clauses, "u.is_sjtu=1")
	case accounts.RoleExternal:
		clauses = append(clauses, "u.is_sjtu=0")
	case accounts.RoleContributor:
		clauses = append(clauses, "("+contributorWhere+")")
	default:
		clauses, args = append(clauses, "EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id=u.id AND ur.role=?)"), append(args, in.Role)
	}
	where := strings.Join(clauses, " AND ")
	if err := q.QueryRowContext(ctx.Context, `SELECT COUNT(*) FROM users u WHERE `+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	order := "u.created_at DESC, u.id DESC"
	if in.Sort == "nickname" {
		order = "u.nickname, u.id"
	} else if in.Sort != "" {
		return out, api.InvalidFields(map[string][]string{"sort": {"请选择有效排序。"}})
	}
	var ids []int64
	out.Users, err = db.QueryAll(ctx.Context, q, func(r db.Scanner) (UserRow, error) {
		var row UserRow
		row.Roles = []string{}
		err := r.Scan(&row.ID, &row.Email, &row.Nickname, &row.IsSJTU, &row.IsActive, &row.IsSuperuser, &row.EmailVerified, &row.CreatedAt)
		ids = append(ids, row.ID)
		return row, err
	}, `SELECT u.id, u.email, u.nickname, u.is_sjtu, u.is_active, u.is_superuser, u.email_verified_at IS NOT NULL, u.created_at FROM users u WHERE `+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`,
		append(append([]any{}, args...), out.PageSize, (out.Page-1)*out.PageSize)...)
	if err != nil || len(ids) == 0 {
		return out, err
	}
	ph, idArgs := db.InClause(ids)
	byUser := map[int64][]string{}
	if _, err := db.QueryAll(ctx.Context, q, func(r db.Scanner) (int64, error) {
		var uid int64
		var role string
		err := r.Scan(&uid, &role)
		byUser[uid] = append(byUser[uid], role)
		return uid, err
	}, `SELECT user_id, role FROM user_roles WHERE user_id IN (`+ph+`) ORDER BY role`, idArgs...); err != nil {
		return out, err
	}
	submitters := map[int64]bool{}
	if _, err := db.QueryAll(ctx.Context, q, func(r db.Scanner) (int64, error) {
		var uid int64
		err := r.Scan(&uid)
		submitters[uid] = true
		return uid, err
	}, `SELECT u.id FROM users u WHERE u.id IN (`+ph+`) AND (`+contributorWhere+`)`, idArgs...); err != nil {
		return out, err
	}
	for i := range out.Users {
		u := &out.Users[i]
		u.Roles = append(append(u.Roles, byUser[u.ID]...), accounts.DerivedRoles(u.IsSJTU, u.IsActive, u.EmailVerified, submitters[u.ID])...)
	}
	return out, nil
}
