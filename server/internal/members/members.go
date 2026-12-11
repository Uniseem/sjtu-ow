package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
)

const (
	GroupNameMax   = 20
	GroupDescMax   = 200
	TitleTotalMax  = 20
	TitleEachMax   = 10
	SearchLimit    = 10
	ArticlesOnPage = 10
	joinedWhere    = `u.is_active = 1 AND u.email_verified_at IS NOT NULL`
	groupCols      = `id, name, description, is_visible, sort_order, version, created_at, updated_at`
)

var titleSeparators = regexp.MustCompile(`[、/／,，;；]+`)

func SplitTitles(value string) []string {
	out := []string{}
	for _, p := range titleSeparators.Split(value, -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func ValidateTitle(title string) (string, string) {
	const msg = "每个职务最多 10 字，多个职务用顿号分开，合起来最多 20 字。"
	title = strings.TrimSpace(title)
	if utf8.RuneCountInString(title) > TitleTotalMax {
		return title, msg
	}
	for _, p := range SplitTitles(title) {
		if utf8.RuneCountInString(p) > TitleEachMax {
			return title, msg
		}
	}
	return title, ""
}

type (
	Service struct{ d *db.DB }
	Module  struct{ svc *Service }
	Card    struct {
		AvatarImageID        *int64                     `json:"avatar_image_id"`
		DefaultAvatarImageID *int64                     `json:"default_avatar_image_id"`
		UserID               int64                      `json:"user_id"`
		Number               int                        `json:"number"`
		Nickname             string                     `json:"nickname"`
		Motto                string                     `json:"motto"`
		MainRole             string                     `json:"main_role"`
		Roles                []string                   `json:"roles"`
		Ranks                accounts.PublicRanksResult `json:"ranks"`
		Groups               []string                   `json:"groups"`
		Titles               []string                   `json:"titles"`
	}
	SectionEntry struct {
		Titles []string `json:"titles"`
		Member Card     `json:"member"`
	}
	Section struct {
		ID          int64          `json:"id"`
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Entries     []SectionEntry `json:"entries"`
	}
	ShowcaseInput  struct{ Role string }
	ShowcaseResult struct {
		BannerImageID *int64    `json:"banner_image_id"`
		Sections      []Section `json:"sections"`
		Members       []Card    `json:"members"`
		Total         int       `json:"total"`
		Role          string    `json:"role"`
		Filtering     bool      `json:"filtering"`
	}
	GroupRef struct {
		ID     int64    `json:"id"`
		Name   string   `json:"name"`
		Titles []string `json:"titles"`
	}
	ArticleRef struct {
		ID               int64      `json:"id"`
		Slug             string     `json:"slug"`
		Title            string     `json:"title"`
		FirstPublishedAt *time.Time `json:"first_published_at,omitempty"`
	}
	PublicGameAccount struct {
		Battletag   string `json:"battletag"`
		RankTank    string `json:"rank_tank,omitempty"`
		RankDamage  string `json:"rank_damage,omitempty"`
		RankSupport string `json:"rank_support,omitempty"`
	}
	PublicContact struct {
		Type      string `json:"type"`
		TypeLabel string `json:"type_label"`
		Value     string `json:"value"`
	}
	Page struct {
		Card         Card                `json:"card"`
		Groups       []GroupRef          `json:"groups"`
		Articles     []ArticleRef        `json:"articles"`
		GameAccounts []PublicGameAccount `json:"game_accounts"`
		Contacts     []PublicContact     `json:"contacts"`
		ArticleCount int                 `json:"article_count"`
		IsOwner      bool                `json:"is_owner"`
	}
	Group struct {
		ID          int64     `json:"id"`
		Name        string    `json:"name"`
		Description string    `json:"description"`
		IsVisible   bool      `json:"is_visible"`
		SortOrder   int       `json:"sort_order"`
		Version     int64     `json:"version"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
	}
	GroupMember struct {
		ID                   int64  `json:"id"`
		UserID               int64  `json:"user_id"`
		Nickname             string `json:"nickname"`
		Email                string `json:"email,omitempty"`
		Title                string `json:"title"`
		SortOrder            int    `json:"sort_order"`
		Joined               bool   `json:"joined"`
		AvatarImageID        *int64 `json:"avatar_image_id"`
		DefaultAvatarImageID *int64 `json:"default_avatar_image_id"`
		IsActive             bool   `json:"is_active"`
	}
	GroupDetail struct {
		Group   Group         `json:"group"`
		Members []GroupMember `json:"members"`
	}
	GroupSummary struct {
		Group
		MemberCount int `json:"member_count"`
	}
	GroupChanges struct {
		Name        *string `json:"name,omitempty"`
		Description *string `json:"description,omitempty"`
		IsVisible   *bool   `json:"is_visible,omitempty"`
		SortOrder   *int    `json:"sort_order,omitempty"`
	}
	GroupSaveResult struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		SavedAt time.Time           `json:"saved_at"`
	}
	Person struct {
		UserID   int64  `json:"user_id"`
		Nickname string `json:"nickname"`
		Email    string `json:"email,omitempty"`
	}
	idIn struct {
		ID api.ID `path:"id"`
	}
)

func NewService(d *db.DB) *Service   { return &Service{d: d} }
func NewModule(svc *Service) *Module { return &Module{svc: svc} }
func (c Card) Tags() []string {
	if len(c.Titles) > 0 {
		return c.Titles
	}
	return c.Groups
}

func avatarRole(main string, roles []string) string {
	if main != "" {
		return main
	}
	if len(roles) > 0 {
		return roles[0]
	}
	return ""
}

func requireManager(ctx *app.Ctx) (*app.Viewer, error) {
	v := ctx.Viewer
	if v == nil || v.Disabled || v.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	if !v.HasCap(accounts.CapMemberGroups) {
		return nil, api.Forbidden()
	}
	return v, nil
}

func (s *Service) Showcase(ctx context.Context, in ShowcaseInput, now time.Time) (*ShowcaseResult, error) {
	rd := s.d.ReadPool()
	type flexShow struct {
		flex string
		show bool
	}
	var order []int64
	cards, extra := map[int64]*Card{}, map[int64]flexShow{}
	if _, err := db.QueryAll(ctx, rd, func(r db.Scanner) (int64, error) {
		var c Card
		var flex string
		var show int
		if err := r.Scan(&c.UserID, &c.Nickname, &c.Motto, &c.MainRole, &flex, &show, &c.AvatarImageID); err != nil {
			return 0, err
		}
		if _, ok := accounts.RoleLabels[c.MainRole]; !ok {
			c.MainRole = ""
		}
		c.Number, c.Groups, c.Titles = len(order)+1, []string{}, []string{}
		order, cards[c.UserID], extra[c.UserID] = append(order, c.UserID), &c, flexShow{flex, show == 1}
		return c.UserID, nil
	}, `SELECT u.id, u.nickname, u.motto, u.main_role, u.flex_roles, u.show_rank, u.avatar_image_id FROM users u WHERE `+joinedWhere+` ORDER BY u.created_at, u.id`); err != nil {
		return nil, err
	}
	pool, err := media.LoadPool(ctx, rd, "default_avatar")
	if err != nil {
		return nil, err
	}
	gas, err := accounts.LoadGameAccounts(ctx, rd, order)
	if err != nil {
		return nil, err
	}
	for id, c := range cards {
		c.Roles = accounts.PublicPositions(c.MainRole, extra[id].flex)
		c.Ranks = accounts.CalculatePublicRanks(gas[id], extra[id].show, now)
		c.DefaultAvatarImageID = media.PickAvatar(pool, id, avatarRole(c.MainRole, c.Roles))
	}
	secIdx := map[int64]int{}
	sections, err := db.QueryAll(ctx, rd, func(r db.Scanner) (Section, error) {
		var sec Section
		err := r.Scan(&sec.ID, &sec.Name, &sec.Description)
		sec.Entries = []SectionEntry{}
		secIdx[sec.ID] = len(secIdx)
		return sec, err
	}, `SELECT id, name, description FROM member_groups WHERE is_visible = 1 AND name <> '' ORDER BY sort_order, name, id`)
	if err != nil {
		return nil, err
	}
	if len(sections) > 0 {
		if _, err := db.QueryAll(ctx, rd, func(r db.Scanner) (int64, error) {
			var gid, uid int64
			var title string
			if err := r.Scan(&gid, &uid, &title); err != nil {
				return 0, err
			}
			if i, ok := secIdx[gid]; ok && cards[uid] != nil {
				c, titles := cards[uid], SplitTitles(title)
				c.Groups = append(c.Groups, sections[i].Name)
				for _, t := range titles {
					if !slices.Contains(c.Titles, t) {
						c.Titles = append(c.Titles, t)
					}
				}
				sections[i].Entries = append(sections[i].Entries, SectionEntry{Titles: titles, Member: Card{UserID: uid}})
			}
			return uid, nil
		}, `SELECT g.group_id, g.user_id, g.title FROM member_group_memberships g JOIN member_groups mg ON mg.id=g.group_id JOIN users u ON u.id=g.user_id
			WHERE mg.is_visible=1 AND mg.name<>'' ORDER BY mg.sort_order, mg.name, mg.id, g.sort_order, u.nickname, g.id`); err != nil {
			return nil, err
		}
		for i := range sections {
			for j := range sections[i].Entries {
				sections[i].Entries[j].Member = *cards[sections[i].Entries[j].Member.UserID]
			}
		}
	}
	role := in.Role
	if _, ok := accounts.RoleLabels[role]; !ok && role != "flex" {
		role = ""
	}
	res := &ShowcaseResult{Sections: sections, Members: []Card{}, Total: len(order), Role: role, Filtering: role != ""}
	for _, id := range order {
		c := cards[id]
		if (role == "flex" && len(c.Roles) < 3) || (role != "" && role != "flex" && !slices.Contains(c.Roles, role)) {
			continue
		}
		res.Members = append(res.Members, *c)
	}
	res.BannerImageID, err = media.Banner(ctx, rd, "members")
	return res, err
}

func (s *Service) Detail(ctx *app.Ctx, userID int64) (*Page, error) {
	rd := s.d.ReadPool()
	var c Card
	var flex string
	var show, showContacts int
	err := rd.QueryRowContext(ctx.Context, `SELECT u.id, u.nickname, u.motto, u.main_role, u.flex_roles, u.show_rank, u.show_contacts, u.avatar_image_id FROM users u WHERE u.id=? AND `+joinedWhere, userID).
		Scan(&c.UserID, &c.Nickname, &c.Motto, &c.MainRole, &flex, &show, &showContacts, &c.AvatarImageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, api.NotFound("没有这位成员。")
	}
	if err != nil {
		return nil, err
	}
	if _, ok := accounts.RoleLabels[c.MainRole]; !ok {
		c.MainRole = ""
	}
	gas, err := accounts.LoadGameAccounts(ctx.Context, rd, []int64{userID})
	if err != nil {
		return nil, err
	}
	pool, err := media.LoadPool(ctx.Context, rd, "default_avatar")
	if err != nil {
		return nil, err
	}
	c.Roles = accounts.PublicPositions(c.MainRole, flex)
	c.Ranks = accounts.CalculatePublicRanks(gas[userID], show == 1, ctx.Now().UTC())
	c.DefaultAvatarImageID = media.PickAvatar(pool, userID, avatarRole(c.MainRole, c.Roles))
	c.Groups, c.Titles = []string{}, []string{}
	pubGames := make([]PublicGameAccount, 0, len(gas[userID]))
	for _, ga := range gas[userID] {
		item := PublicGameAccount{Battletag: ga.Battletag}
		if show == 1 {
			if ga.RankTank != nil {
				item.RankTank = accounts.FormatRank(ga.RankTank)
			}
			if ga.RankDamage != nil {
				item.RankDamage = accounts.FormatRank(ga.RankDamage)
			}
			if ga.RankSupport != nil {
				item.RankSupport = accounts.FormatRank(ga.RankSupport)
			}
		}
		pubGames = append(pubGames, item)
	}
	pubContacts := []PublicContact{}
	if showContacts == 1 {
		pubContacts, err = db.QueryAll(ctx.Context, rd, func(r db.Scanner) (PublicContact, error) {
			var ct, val string
			err := r.Scan(&ct, &val)
			lbl := accounts.AllContactTypes[ct]
			if lbl == "" {
				lbl = ct
			}
			return PublicContact{Type: ct, TypeLabel: lbl, Value: val}, err
		}, `SELECT type, value FROM contacts WHERE user_id=? ORDER BY id`, userID)
		if err != nil {
			return nil, err
		}
	}
	groups, err := db.QueryAll(ctx.Context, rd, func(r db.Scanner) (GroupRef, error) {
		var ref GroupRef
		var title string
		err := r.Scan(&ref.ID, &ref.Name, &title)
		ref.Titles = SplitTitles(title)
		return ref, err
	}, `SELECT g.id, g.name, m.title FROM member_group_memberships m JOIN member_groups g ON g.id=m.group_id WHERE m.user_id=? AND g.is_visible=1 ORDER BY g.sort_order, g.name, g.id`, userID)
	if err != nil {
		return nil, err
	}
	var count int
	if err := rd.QueryRowContext(ctx.Context, `SELECT COUNT(*) FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.kind='article' AND p.live=1 AND a.author_id=?`, userID).Scan(&count); err != nil {
		return nil, err
	}
	articles, err := db.QueryAll(ctx.Context, rd, func(r db.Scanner) (ArticleRef, error) {
		var a ArticleRef
		var first sql.NullString
		err := r.Scan(&a.ID, &a.Slug, &a.Title, &first)
		a.FirstPublishedAt = db.NullTime(first)
		return a, err
	}, `SELECT p.id, p.slug, p.title, p.first_published_at FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.kind='article' AND p.live=1 AND a.author_id=? ORDER BY p.first_published_at DESC, p.id DESC LIMIT ?`, userID, ArticlesOnPage)
	return &Page{Card: c, Groups: groups, Articles: articles, GameAccounts: pubGames, Contacts: pubContacts, ArticleCount: count, IsOwner: ctx.Viewer != nil && ctx.Viewer.ID == userID}, err
}

func scanGroup(row db.Scanner, extra ...any) (Group, error) {
	var g Group
	var vis int
	var created, updated string
	dest := append([]any{&g.ID, &g.Name, &g.Description, &vis, &g.SortOrder, &g.Version, &created, &updated}, extra...)
	err := row.Scan(dest...)
	g.IsVisible, g.CreatedAt, g.UpdatedAt = vis == 1, db.MustTime(created), db.MustTime(updated)
	return g, err
}

func (s *Service) getGroup(ctx context.Context, q db.DBTX, id int64) (*Group, error) {
	g, err := scanGroup(q.QueryRowContext(ctx, `SELECT `+groupCols+` FROM member_groups WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, api.NotFound("分组不存在")
	}
	return &g, err
}

func (s *Service) groupDetail(ctx context.Context, q db.DBTX, id int64, withEmail bool) (*GroupDetail, error) {
	g, err := s.getGroup(ctx, q, id)
	if err != nil {
		return nil, err
	}
	pool, err := media.LoadPool(ctx, q, "default_avatar")
	if err != nil {
		return nil, err
	}
	members, err := db.QueryAll(ctx, q, func(r db.Scanner) (GroupMember, error) {
		var m GroupMember
		var joined, active int
		var main, flex string
		err := r.Scan(&m.ID, &m.UserID, &m.Nickname, &m.Email, &m.Title, &m.SortOrder, &joined, &m.AvatarImageID, &main, &flex, &active)
		m.Joined, m.IsActive = joined == 1, active == 1
		if _, ok := accounts.RoleLabels[main]; !ok {
			main = ""
		}
		m.DefaultAvatarImageID = media.PickAvatar(pool, m.UserID, avatarRole(main, accounts.PublicPositions(main, flex)))
		if !withEmail {
			m.Email = ""
		}
		return m, err
	}, `SELECT m.id, m.user_id, u.nickname, u.email, m.title, m.sort_order, CASE WHEN `+joinedWhere+` THEN 1 ELSE 0 END, u.avatar_image_id, u.main_role, u.flex_roles, u.is_active
		FROM member_group_memberships m JOIN users u ON u.id=m.user_id WHERE m.group_id=? ORDER BY m.sort_order, m.id`, id)
	return &GroupDetail{Group: *g, Members: members}, err
}

func (s *Service) ListGroups(ctx *app.Ctx) ([]GroupSummary, error) {
	if _, err := requireManager(ctx); err != nil {
		return nil, err
	}
	return db.QueryAll(ctx.Context, s.d.ReadPool(), func(r db.Scanner) (GroupSummary, error) {
		var n int
		g, err := scanGroup(r, &n)
		return GroupSummary{Group: g, MemberCount: n}, err
	}, `SELECT `+groupCols+`, (SELECT COUNT(*) FROM member_group_memberships m WHERE m.group_id=member_groups.id) FROM member_groups ORDER BY sort_order, name, id`)
}

func (s *Service) GetGroup(ctx *app.Ctx, id int64) (*GroupDetail, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	return s.groupDetail(ctx.Context, s.d.ReadPool(), id, v.Superuser)
}

func (s *Service) CreateGroup(ctx *app.Ctx) (*Group, error) {
	if _, err := requireManager(ctx); err != nil {
		return nil, err
	}
	now := db.FormatUTC(ctx.Now().UTC())
	var g *Group
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(txCtx, `INSERT INTO member_groups (name, description, is_visible, sort_order, version, created_at, updated_at)
			VALUES ('', '', 1, COALESCE((SELECT MAX(sort_order)+1 FROM member_groups), 0), 1, ?, ?)`, now, now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err == nil {
			g, err = s.getGroup(txCtx, tx, id)
		}
		return err
	})
	return g, err
}

func (s *Service) UpdateGroup(ctx *app.Ctx, id, baseVersion int64, ch GroupChanges) (*GroupSaveResult, error) {
	if _, err := requireManager(ctx); err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	res := &GroupSaveResult{Fields: map[string][]string{}, SavedAt: now}
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		g, err := s.getGroup(txCtx, tx, id)
		if err != nil {
			return err
		}
		if baseVersion != g.Version {
			return api.NewErr(409, "stale", "另一个人刚改过，已换成最新内容")
		}
		var sets []string
		var args []any
		set := func(f, col string, val any) {
			sets, args, res.Saved = append(sets, col+"=?"), append(args, val), append(res.Saved, f)
		}
		if ch.Name != nil {
			name := strings.TrimSpace(*ch.Name)
			if utf8.RuneCountInString(name) > GroupNameMax {
				res.Fields["name"] = []string{fmt.Sprintf("名称最多 %d 字。", GroupNameMax)}
			} else if name != "" && name != g.Name {
				var n int
				if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM member_groups WHERE lower(name)=lower(?) AND id<>?`, name, id).Scan(&n); err != nil {
					return err
				}
				if n > 0 {
					res.Fields["name"] = []string{"已经有同名的分组了。"}
				} else {
					set("name", "name", name)
				}
			} else if name != g.Name {
				set("name", "name", name)
			}
		}
		if ch.Description != nil {
			if d := strings.TrimSpace(*ch.Description); utf8.RuneCountInString(d) > GroupDescMax {
				res.Fields["description"] = []string{fmt.Sprintf("简介最多 %d 字。", GroupDescMax)}
			} else if d != g.Description {
				set("description", "description", d)
			}
		}
		if ch.IsVisible != nil && *ch.IsVisible != g.IsVisible {
			set("is_visible", "is_visible", db.BoolInt(*ch.IsVisible))
		}
		if ch.SortOrder != nil {
			if *ch.SortOrder < 0 || *ch.SortOrder > 32767 {
				res.Fields["sort_order"] = []string{"排序要在 0 到 32767 之间。"}
			} else if *ch.SortOrder != g.SortOrder {
				set("sort_order", "sort_order", *ch.SortOrder)
			}
		}
		res.Version = g.Version
		if len(sets) > 0 {
			sets, args = append(sets, "version=version+1", "updated_at=?"), append(args, db.FormatUTC(now), id)
			if _, err := tx.ExecContext(txCtx, `UPDATE member_groups SET `+strings.Join(sets, ", ")+` WHERE id=?`, args...); err != nil {
				return err
			}
			res.Version++
		}
		return nil
	})
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return nil, api.InvalidFields(map[string][]string{"name": {"已经有同名的分组了。"}})
	}
	if len(res.Fields) == 0 {
		res.Fields = nil
	}
	return res, err
}

func (s *Service) DeleteGroup(ctx *app.Ctx, id int64) error {
	if _, err := requireManager(ctx); err != nil {
		return err
	}
	return s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(txCtx, `DELETE FROM member_groups WHERE id=?`, id)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return api.NotFound("分组不存在")
			}
		}
		return err
	})
}

func (s *Service) SearchPeople(ctx *app.Ctx, groupID int64, query string) ([]Person, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return []Person{}, nil
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
	cond, args := `u.nickname LIKE ? ESCAPE '\'`, []any{like}
	if v.Superuser {
		cond, args = `(u.nickname LIKE ? ESCAPE '\' OR u.email LIKE ? ESCAPE '\')`, append(args, like)
	}
	return db.QueryAll(ctx.Context, s.d.ReadPool(), func(r db.Scanner) (Person, error) {
		var p Person
		err := r.Scan(&p.UserID, &p.Nickname, &p.Email)
		if !v.Superuser {
			p.Email = ""
		}
		return p, err
	}, `SELECT u.id, u.nickname, u.email FROM users u WHERE `+joinedWhere+` AND `+cond+` AND u.id NOT IN (SELECT user_id FROM member_group_memberships WHERE group_id=?) ORDER BY u.nickname, u.id LIMIT ?`, append(args, groupID, SearchLimit)...)
}

func (s *Service) AddMember(ctx *app.Ctx, groupID, userID int64) (*GroupDetail, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	var d *GroupDetail
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := s.getGroup(txCtx, tx, groupID); err != nil {
			return err
		}
		var nick string
		if err := tx.QueryRowContext(txCtx, `SELECT nickname FROM users u WHERE u.id=? AND `+joinedWhere, userID).Scan(&nick); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return api.InvalidFields(map[string][]string{"user_id": {"只能加已加入的用户：账号没有停用，并且验证过邮箱。"}})
			}
			return err
		}
		var n int
		if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM member_group_memberships WHERE group_id=? AND user_id=?`, groupID, userID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return api.InvalidFields(map[string][]string{"user_id": {fmt.Sprintf("「%s」已经在这个分组里了。", nick)}})
		}
		if _, err := tx.ExecContext(txCtx, `INSERT INTO member_group_memberships (group_id, user_id, title, sort_order) VALUES (?, ?, '', COALESCE((SELECT MAX(sort_order)+1 FROM member_group_memberships WHERE group_id=?), 0))`, groupID, userID, groupID); err != nil {
			return err
		}
		d, err = s.groupDetail(txCtx, tx, groupID, v.Superuser)
		return err
	})
	return d, err
}

func (s *Service) withMembership(ctx *app.Ctx, membershipID int64, fn func(context.Context, *db.Tx, int64) error) (*GroupDetail, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	var d *GroupDetail
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var gid int64
		if err := tx.QueryRowContext(txCtx, `SELECT group_id FROM member_group_memberships WHERE id=?`, membershipID).Scan(&gid); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return api.NotFound("分组成员不存在")
			}
			return err
		}
		if err := fn(txCtx, tx, gid); err != nil {
			return err
		}
		d, err = s.groupDetail(txCtx, tx, gid, v.Superuser)
		return err
	})
	return d, err
}

func (s *Service) RemoveMember(ctx *app.Ctx, membershipID int64) (*GroupDetail, error) {
	return s.withMembership(ctx, membershipID, func(txCtx context.Context, tx *db.Tx, _ int64) error {
		_, err := tx.ExecContext(txCtx, `DELETE FROM member_group_memberships WHERE id=?`, membershipID)
		return err
	})
}

func (s *Service) MoveMember(ctx *app.Ctx, membershipID int64, step int) (*GroupDetail, error) {
	if _, err := requireManager(ctx); err != nil {
		return nil, err
	}
	if step != -1 && step != 1 {
		return nil, api.InvalidFields(map[string][]string{"step": {"只能上移或下移一位。"}})
	}
	return s.withMembership(ctx, membershipID, func(txCtx context.Context, tx *db.Tx, gid int64) error {
		ids, err := db.QueryAll(txCtx, tx, func(r db.Scanner) (int64, error) {
			var id int64
			return id, r.Scan(&id)
		}, `SELECT id FROM member_group_memberships WHERE group_id=? ORDER BY sort_order, id`, gid)
		if err != nil {
			return err
		}
		idx := slices.Index(ids, membershipID)
		if other := idx + step; idx >= 0 && other >= 0 && other < len(ids) {
			ids[idx], ids[other] = ids[other], ids[idx]
		}
		st := tx.Step(txCtx)
		for n, id := range ids {
			st.Exec(`UPDATE member_group_memberships SET sort_order=? WHERE id=?`, n, id)
		}
		return st.Err
	})
}

func (s *Service) SetTitle(ctx *app.Ctx, membershipID int64, title string) (*GroupDetail, error) {
	if _, err := requireManager(ctx); err != nil {
		return nil, err
	}
	title, msg := ValidateTitle(title)
	if msg != "" {
		return nil, api.InvalidFields(map[string][]string{"title": {msg}})
	}
	return s.withMembership(ctx, membershipID, func(txCtx context.Context, tx *db.Tx, _ int64) error {
		_, err := tx.ExecContext(txCtx, `UPDATE member_group_memberships SET title=? WHERE id=?`, title, membershipID)
		return err
	})
}

func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/members", api.Public, func(ctx *app.Ctx, in struct {
		Role string `query:"role"`
	}) (*ShowcaseResult, error) {
		return m.svc.Showcase(ctx.Context, ShowcaseInput{Role: in.Role}, ctx.Now().UTC())
	})
	api.Get(r, "/api/members/{id}", api.Public, func(ctx *app.Ctx, in idIn) (*Page, error) { return m.svc.Detail(ctx, int64(in.ID)) })
	cap, nav := api.Cap(accounts.CapMemberGroups), api.Nav("members", "groups")
	api.Get(r, "/api/admin/member-groups", cap, func(ctx *app.Ctx, _ struct{}) (struct {
		Groups []GroupSummary `json:"groups"`
	}, error) {
		g, err := m.svc.ListGroups(ctx)
		return struct {
			Groups []GroupSummary `json:"groups"`
		}{Groups: g}, err
	}, nav)
	api.Post(r, "/api/admin/member-groups", cap, func(ctx *app.Ctx, _ struct{}) (struct {
		Group *Group `json:"group"`
	}, error) {
		g, err := m.svc.CreateGroup(ctx)
		return struct {
			Group *Group `json:"group"`
		}{Group: g}, err
	}, nav, api.NoLimit("后台，有能力的门"))
	api.Get(r, "/api/admin/member-groups/{id}", cap, func(ctx *app.Ctx, in idIn) (*GroupDetail, error) { return m.svc.GetGroup(ctx, int64(in.ID)) }, nav)
	api.Patch(r, "/api/admin/member-groups/{id}", cap, func(ctx *app.Ctx, in struct {
		ID          api.ID       `path:"id"`
		BaseVersion int64        `json:"base_version"`
		Changes     GroupChanges `json:"changes"`
	}) (*GroupSaveResult, error) {
		return m.svc.UpdateGroup(ctx, int64(in.ID), in.BaseVersion, in.Changes)
	}, nav, api.NoLimit("后台自动保存"))
	api.Delete(r, "/api/admin/member-groups/{id}", cap, func(ctx *app.Ctx, in idIn) (struct {
		Result string `json:"result"`
	}, error) {
		return struct {
			Result string `json:"result"`
		}{Result: "ok"}, m.svc.DeleteGroup(ctx, int64(in.ID))
	}, nav, api.NoLimit("后台，有能力的门"))
	api.Get(r, "/api/admin/member-groups/{id}/people", cap, func(ctx *app.Ctx, in struct {
		ID api.ID `path:"id"`
		Q  string `query:"q"`
	}) (struct {
		Results []Person `json:"results"`
	}, error) {
		p, err := m.svc.SearchPeople(ctx, int64(in.ID), in.Q)
		return struct {
			Results []Person `json:"results"`
		}{Results: p}, err
	}, nav)
	api.Post(r, "/api/admin/member-groups/{id}/people", cap, func(ctx *app.Ctx, in struct {
		ID     api.ID `path:"id"`
		UserID int64  `json:"user_id"`
	}) (*GroupDetail, error) {
		return m.svc.AddMember(ctx, int64(in.ID), in.UserID)
	}, nav, api.NoLimit("后台，有能力的门"))
	api.Delete(r, "/api/admin/member-group-people/{id}", cap, func(ctx *app.Ctx, in idIn) (*GroupDetail, error) {
		return m.svc.RemoveMember(ctx, int64(in.ID))
	}, nav, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/member-group-people/{id}/move", cap, func(ctx *app.Ctx, in struct {
		ID   api.ID `path:"id"`
		Step int    `json:"step"`
	}) (*GroupDetail, error) {
		return m.svc.MoveMember(ctx, int64(in.ID), in.Step)
	}, nav, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/member-group-people/{id}/title", cap, func(ctx *app.Ctx, in struct {
		ID    api.ID `path:"id"`
		Title string `json:"title"`
	}) (*GroupDetail, error) {
		return m.svc.SetTitle(ctx, int64(in.ID), in.Title)
	}, nav, api.NoLimit("后台，有能力的门"))
}
