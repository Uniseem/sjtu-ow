package accounts

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/outbox"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
)

var avatarReasons = map[string]string{
	"illegal": "违法违规", "porn": "色情低俗", "attack": "人身攻击",
	"politics": "政治敏感", "scam": "广告与诈骗", "game_trade": "游戏违规交易",
	"privacy": "泄露他人隐私", "impersonation": "冒充官方", "other": "其他可疑",
}

func avatarReasonLabel(reason string) string { return avatarReasons[reason] }

func (s *Service) requireActiveViewer(ctx *app.Ctx) (*User, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	u, err := s.store.GetByID(ctx.Context, ctx.Viewer.ID)
	if err != nil {
		return nil, err
	}
	if u == nil || !u.IsActive {
		return nil, api.Unauthorized("账号不存在或已停用")
	}
	return u, nil
}

func (s *Service) patchActor(ctx *app.Ctx, txCtx context.Context, tx *db.Tx) error {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return api.Unauthorized("要先登录")
	}
	u, err := s.store.GetByIDTx(txCtx, tx, ctx.Viewer.ID)
	if err != nil {
		return err
	}
	if u == nil || !u.IsActive {
		return api.Unauthorized("账号不存在或已停用")
	}
	return nil
}

type ProfileGap struct {
	Label string `json:"label"`
	Href  string `json:"href"`
	Hint  string `json:"hint"`
}

type AvatarTurnedDown struct {
	Status        string `json:"status"`
	ReasonDisplay string `json:"reason_display"`
	Note          string `json:"note"`
}

type PersonalContext struct {
	AvatarImageID        *int64            `json:"avatar_image_id"`
	DefaultAvatarImageID *int64            `json:"default_avatar_image_id"`
	AvatarCanUpload      bool              `json:"avatar_can_upload"`
	AvatarDenied         string            `json:"avatar_denied"`
	AvatarTurnedDown     *AvatarTurnedDown `json:"avatar_turned_down"`
	MaxGameAccounts      int               `json:"max_game_accounts"`
	ProfileGaps          []ProfileGap      `json:"profile_gaps"`
	WaitingLetters       int               `json:"waiting_letters"`
	DeletionBlockers     []string          `json:"deletion_blockers"`
}

func (s *Service) personalContext(ctx *app.Ctx, user *User) (PersonalContext, error) {
	out := PersonalContext{AvatarImageID: user.AvatarImageID, MaxGameAccounts: 5, ProfileGaps: []ProfileGap{}, DeletionBlockers: []string{}}
	rd := s.d.ReadPool()
	if err := rd.QueryRowContext(ctx.Context, `SELECT CASE WHEN max_game_accounts=0 THEN 5 ELSE max_game_accounts END FROM site_settings WHERE id=1`).Scan(&out.MaxGameAccounts); err != nil {
		return out, err
	}
	pool, err := media.LoadPool(ctx.Context, rd, "default_avatar")
	if err != nil {
		return out, err
	}
	main := user.MainRole
	if main == "" {
		if roles := ParseRoles(user.FlexRoles); len(roles) > 0 {
			main = roles[0]
		}
	}
	out.DefaultAvatarImageID = media.PickAvatar(pool, user.ID, main)
	if out.AvatarCanUpload = ctx.Viewer != nil && ctx.Viewer.CanUse(FeatureAvatarUpload); !out.AvatarCanUpload {
		out.AvatarDenied = FeatureDeniedMessage
	}
	var games, contacts int
	if err := rd.QueryRowContext(ctx.Context, `SELECT (SELECT COUNT(*) FROM game_accounts WHERE user_id=?),(SELECT COUNT(*) FROM contacts WHERE user_id=?)`, user.ID, user.ID).Scan(&games, &contacts); err != nil {
		return out, err
	}
	if games == 0 {
		out.ProfileGaps = append(out.ProfileGaps, ProfileGap{Label: "游戏 ID", Href: "/me/game-accounts/", Hint: "至少绑定 1 个游戏 ID"})
	}
	if contacts == 0 {
		out.ProfileGaps = append(out.ProfileGaps, ProfileGap{Label: "联系方式", Href: "/me/contacts/", Hint: "至少填写 1 种联系方式"})
	}
	var state, reason, note string
	if err := rd.QueryRowContext(ctx.Context, `SELECT status,reason,note FROM avatar_submissions WHERE user_id=? AND status<>'withdrawn' ORDER BY created_at DESC,id DESC LIMIT 1`, user.ID).Scan(&state, &reason, &note); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	} else if err == nil && (state == "rejected" || state == "taken_down") {
		out.AvatarTurnedDown = &AvatarTurnedDown{Status: state, ReasonDisplay: avatarReasonLabel(reason), Note: note}
	}
	cutoff := db.FormatUTC(s.clock.Now().UTC().Add(-7 * 24 * time.Hour))
	err = rd.QueryRowContext(ctx.Context, `SELECT COUNT(DISTINCT batch) FROM held_letters WHERE actor_id=? AND state='waiting' AND created_at>=?`, user.ID, cutoff).Scan(&out.WaitingLetters)
	return out, err
}

type ProfileChanges struct {
	Nickname     *string `json:"nickname,omitempty"`
	IsSJTU       *bool   `json:"is_sjtu,omitempty"`
	Motto        *string `json:"motto,omitempty"`
	MainRole     *string `json:"main_role,omitempty"`
	FlexRoles    *string `json:"flex_roles,omitempty"`
	ShowRank     *bool   `json:"show_rank,omitempty"`
	ShowContacts *bool   `json:"show_contacts,omitempty"`
}

type ProfileValues struct {
	Nickname     string `json:"nickname"`
	IsSJTU       bool   `json:"is_sjtu"`
	Motto        string `json:"motto"`
	MainRole     string `json:"main_role"`
	FlexRoles    string `json:"flex_roles"`
	ShowRank     bool   `json:"show_rank"`
	ShowContacts bool   `json:"show_contacts"`
}

type ProfileCurrent struct {
	Version int64         `json:"version"`
	Values  ProfileValues `json:"values"`
}

type ProfileResult struct {
	PersonalContext
	ID           int64               `json:"id"`
	Nickname     string              `json:"nickname"`
	Email        string              `json:"email"`
	IsSJTU       bool                `json:"is_sjtu"`
	Motto        string              `json:"motto"`
	MainRole     string              `json:"main_role"`
	FlexRoles    string              `json:"flex_roles"`
	ShowRank     bool                `json:"show_rank"`
	ShowContacts bool                `json:"show_contacts"`
	Version      int64               `json:"version"`
	IsComplete   bool                `json:"is_complete"`
	PublicRanks  PublicRanksResult   `json:"public_ranks"`
	GameAccounts []GameAccountResult `json:"game_accounts"`
	Contacts     []ContactResult     `json:"contacts"`
}

type UpdateProfileInput struct {
	BaseVersion  *int64          `json:"base_version,omitempty"`
	Changes      *ProfileChanges `json:"changes,omitempty"`
	Nickname     string          `json:"nickname,omitempty"`
	Motto        string          `json:"motto,omitempty"`
	MainRole     string          `json:"main_role,omitempty"`
	FlexRoles    string          `json:"flex_roles,omitempty"`
	ShowRank     bool            `json:"show_rank,omitempty"`
	ShowContacts *bool           `json:"show_contacts,omitempty"`
	IsSJTU       *bool           `json:"is_sjtu,omitempty"`
}

type UpdateProfileResult struct {
	Result  string              `json:"result"`
	Message string              `json:"message"`
	Version int64               `json:"version"`
	Saved   []string            `json:"saved"`
	Fields  map[string][]string `json:"fields,omitempty"`
	Values  *ProfileValues      `json:"values,omitempty"`
	SavedAt time.Time           `json:"saved_at"`
}

func validRole(role string) bool { _, ok := RoleLabels[role]; return ok }

func cleanFlexRoles(value, main string) (string, bool) {
	wanted := map[string]bool{}
	for _, part := range strings.Split(value, ",") {
		if role := strings.TrimSpace(part); role != "" {
			if !validRole(role) {
				return "", false
			}
			if role != main {
				wanted[role] = true
			}
		}
	}
	var out []string
	for _, role := range RoleOrder {
		if wanted[role] {
			out = append(out, role)
		}
	}
	return strings.Join(out, ","), true
}

func updateUserProfileTx(ctx context.Context, tx *db.Tx, uid int64, v ProfileValues, now time.Time) error {
	_, err := tx.ExecContext(ctx, `UPDATE users SET nickname=?, motto=?, main_role=?, flex_roles=?, show_rank=?, show_contacts=?, is_sjtu=?, version=version+1, updated_at=? WHERE id=?`,
		v.Nickname, v.Motto, v.MainRole, v.FlexRoles, db.BoolInt(v.ShowRank), db.BoolInt(v.ShowContacts), db.BoolInt(v.IsSJTU), db.FormatUTC(now), uid)
	return err
}

func (s *Service) submitProfileModeration(ctx context.Context, userID int64, oldNick, newNick, oldMotto, newMotto string) {
	if s.mod == nil {
		return
	}
	if newNick != oldNick {
		if err := s.mod.Submit(ctx, "nickname", userID, "nickname", newNick, "", userID); err != nil {
			slog.Warn("昵称送审失败", "user", userID, "err", err.Error())
		}
	}
	if newMotto != "" && newMotto != oldMotto {
		if err := s.mod.Submit(ctx, "motto", userID, "motto", newMotto, "/members/", userID); err != nil {
			slog.Warn("宣言送审失败", "user", userID, "err", err.Error())
		}
	}
}

func (s *Service) GetProfile(ctx *app.Ctx) (*ProfileResult, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	gas, err := s.store.GetGameAccountsByUserID(ctx.Context, u.ID)
	if err != nil {
		return nil, err
	}
	contacts, err := s.store.GetContactsByUserID(ctx.Context, u.ID)
	if err != nil {
		return nil, err
	}
	personal, err := s.personalContext(ctx, u)
	if err != nil {
		return nil, err
	}
	return &ProfileResult{
		PersonalContext: personal, ID: u.ID, Nickname: u.Nickname, Email: visibleAccountEmail(u.Email),
		IsSJTU: u.IsSJTU, Motto: u.Motto, MainRole: u.MainRole, FlexRoles: u.FlexRoles,
		ShowRank: u.ShowRank, ShowContacts: u.ShowContacts, Version: u.Version,
		IsComplete: IsProfileComplete(len(gas), len(contacts)), PublicRanks: CalculatePublicRanks(gas, u.ShowRank, s.clock.Now().UTC()),
		GameAccounts: mapGameResults(gas), Contacts: mapContactResults(contacts),
	}, nil
}

func (s *Service) UpdateProfile(ctx *app.Ctx, in UpdateProfileInput) (*UpdateProfileResult, error) {
	if in.Changes != nil {
		return s.patchProfile(ctx, in)
	}
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	errs := map[string][]string{}
	nick, motto, main := strings.TrimSpace(in.Nickname), strings.TrimSpace(in.Motto), strings.TrimSpace(in.MainRole)
	if err := ValidateNickname(nick); err != nil {
		errs["nickname"] = []string{err.Error()}
	}
	if err := ValidateMotto(motto); err != nil {
		errs["motto"] = []string{err.Error()}
	}
	if main != "" && !validRole(main) {
		errs["main_role"] = []string{"主位置必须是 tank、damage、support 之一。"}
	}
	if len(errs) > 0 {
		return nil, api.InvalidFields(errs)
	}
	vals := ProfileValues{Nickname: nick, Motto: motto, MainRole: main, FlexRoles: in.FlexRoles, ShowRank: in.ShowRank, ShowContacts: u.ShowContacts, IsSJTU: u.IsSJTU}
	if in.IsSJTU != nil {
		vals.IsSJTU = *in.IsSJTU
	}
	if in.ShowContacts != nil {
		vals.ShowContacts = *in.ShowContacts
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		return updateUserProfileTx(txCtx, tx, u.ID, vals, s.clock.Now().UTC())
	}); err != nil {
		return nil, err
	}
	s.submitProfileModeration(ctx.Context, u.ID, u.Nickname, nick, u.Motto, motto)
	return &UpdateProfileResult{Result: "ok", Message: "资料已保存。"}, nil
}

func (s *Service) patchProfile(ctx *app.Ctx, in UpdateProfileInput) (*UpdateProfileResult, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	if in.BaseVersion == nil || *in.BaseVersion < 0 {
		return nil, api.Invalid("请提供资料版本。")
	}
	now := s.clock.Now().UTC()
	out := &UpdateProfileResult{Result: "ok", Message: "资料已保存。", Saved: []string{}, Fields: map[string][]string{}, SavedAt: now}
	var before, after ProfileValues
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		u, err := s.store.GetByIDTx(txCtx, tx, ctx.Viewer.ID)
		if err != nil {
			return err
		}
		if u == nil || !u.IsActive {
			return api.Unauthorized("账号不存在或已停用")
		}
		before = ProfileValues{Nickname: u.Nickname, IsSJTU: u.IsSJTU, Motto: u.Motto, MainRole: u.MainRole, FlexRoles: u.FlexRoles, ShowRank: u.ShowRank, ShowContacts: u.ShowContacts}
		if u.Version != *in.BaseVersion {
			return api.Stale(ProfileCurrent{Version: u.Version, Values: before})
		}
		after = before
		ch := in.Changes
		if ch.Nickname != nil {
			if v := strings.TrimSpace(*ch.Nickname); ValidateNickname(v) != nil {
				out.Fields["nickname"] = []string{ValidateNickname(v).Error()}
			} else {
				after.Nickname, out.Saved = v, append(out.Saved, "nickname")
			}
		}
		if ch.Motto != nil {
			if v := strings.TrimSpace(*ch.Motto); ValidateMotto(v) != nil {
				out.Fields["motto"] = []string{ValidateMotto(v).Error()}
			} else {
				after.Motto, out.Saved = v, append(out.Saved, "motto")
			}
		}
		if ch.IsSJTU != nil {
			after.IsSJTU, out.Saved = *ch.IsSJTU, append(out.Saved, "is_sjtu")
		}
		if ch.ShowRank != nil {
			after.ShowRank, out.Saved = *ch.ShowRank, append(out.Saved, "show_rank")
		}
		if ch.ShowContacts != nil {
			after.ShowContacts, out.Saved = *ch.ShowContacts, append(out.Saved, "show_contacts")
		}
		if ch.MainRole != nil || ch.FlexRoles != nil {
			main, flex := before.MainRole, before.FlexRoles
			if ch.MainRole != nil {
				main = strings.TrimSpace(*ch.MainRole)
			}
			if ch.FlexRoles != nil {
				flex = *ch.FlexRoles
			}
			mainOK := main == "" || validRole(main)
			cleaned, flexOK := cleanFlexRoles(flex, main)
			if !mainOK {
				out.Fields["main_role"] = []string{"请选择有效的主位置。"}
			}
			if !flexOK {
				out.Fields["flex_roles"] = []string{"请选择有效的位置。"}
			}
			if mainOK && flexOK {
				after.MainRole, after.FlexRoles = main, cleaned
				if ch.MainRole != nil {
					out.Saved = append(out.Saved, "main_role")
				}
				if ch.FlexRoles != nil {
					out.Saved = append(out.Saved, "flex_roles")
				}
			}
		}
		out.Version = u.Version
		if len(out.Saved) > 0 {
			if err := updateUserProfileTx(txCtx, tx, u.ID, after, now); err != nil {
				return err
			}
			out.Version++
		}
		out.Values = &after
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out.Fields) > 0 {
		out.Message = "部分已保存，请检查标出的字段。"
	}
	s.submitProfileModeration(ctx.Context, ctx.Viewer.ID, before.Nickname, after.Nickname, before.Motto, after.Motto)
	return out, nil
}

type GameChanges struct {
	Battletag   *string `json:"battletag,omitempty"`
	RankTank    *int    `json:"rank_tank,omitempty"`
	RankDamage  *int    `json:"rank_damage,omitempty"`
	RankSupport *int    `json:"rank_support,omitempty"`
	present     map[string]bool
}

func (ch *GameChanges) UnmarshalJSON(raw []byte) error {
	type plain GameChanges
	var v plain
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	v.present = map[string]bool{}
	for field := range fields {
		switch field {
		case "battletag", "rank_tank", "rank_damage", "rank_support":
			v.present[field] = true
		default:
			return fmt.Errorf("不支持修改字段 %s", field)
		}
	}
	*ch = GameChanges(v)
	return nil
}

type GameValues struct {
	Battletag   string `json:"battletag"`
	RankTank    *int   `json:"rank_tank"`
	RankDamage  *int   `json:"rank_damage"`
	RankSupport *int   `json:"rank_support"`
}

type GameCurrent struct {
	Version int64      `json:"version"`
	Values  GameValues `json:"values"`
}

type AddGameAccountInput struct {
	Battletag   string `json:"battletag"`
	RankTank    *int   `json:"rank_tank"`
	RankDamage  *int   `json:"rank_damage"`
	RankSupport *int   `json:"rank_support"`
}

type UpdateGameAccountInput struct {
	ID          api.ID       `path:"id"`
	BaseVersion *int64       `json:"base_version,omitempty"`
	Changes     *GameChanges `json:"changes,omitempty"`
	RankTank    *int         `json:"rank_tank,omitempty"`
	RankDamage  *int         `json:"rank_damage,omitempty"`
	RankSupport *int         `json:"rank_support,omitempty"`
}

type GameAccountResult struct {
	ID             int64               `json:"id"`
	Version        int64               `json:"version"`
	Saved          []string            `json:"saved"`
	Fields         map[string][]string `json:"fields,omitempty"`
	Values         *GameValues         `json:"values,omitempty"`
	SavedAt        time.Time           `json:"saved_at"`
	Battletag      string              `json:"battletag"`
	RankTank       *int                `json:"rank_tank"`
	RankDamage     *int                `json:"rank_damage"`
	RankSupport    *int                `json:"rank_support"`
	TankLabel      string              `json:"tank_label"`
	DamageLabel    string              `json:"damage_label"`
	SupportLabel   string              `json:"support_label"`
	RanksUpdatedAt time.Time           `json:"ranks_updated_at"`
}

func toGameAccountResult(ga GameAccount) GameAccountResult {
	return GameAccountResult{
		ID: ga.ID, Version: ga.Version, Saved: []string{}, Battletag: ga.Battletag,
		RankTank: ga.RankTank, RankDamage: ga.RankDamage, RankSupport: ga.RankSupport,
		TankLabel: FormatRank(ga.RankTank), DamageLabel: FormatRank(ga.RankDamage), SupportLabel: FormatRank(ga.RankSupport),
		RanksUpdatedAt: ga.RanksUpdatedAt,
	}
}

func mapGameResults(gas []GameAccount) []GameAccountResult {
	out := make([]GameAccountResult, 0, len(gas))
	for _, ga := range gas {
		out = append(out, toGameAccountResult(ga))
	}
	return out
}

func sameRank(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func validateRanks(tank, damage, support *int) error {
	for field, s := range map[string]*int{"rank_tank": tank, "rank_damage": damage, "rank_support": support} {
		if s != nil && !ValidRankScore(*s) {
			return api.InvalidFields(map[string][]string{field: {"非法段位分数"}})
		}
	}
	return nil
}

func (s *Service) AddGameAccount(ctx *app.Ctx, in AddGameAccountInput) (*GameAccountResult, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	tag := strings.TrimSpace(in.Battletag)
	if err := ValidateBattletag(tag); err != nil {
		return nil, api.InvalidFields(map[string][]string{"battletag": {err.Error()}})
	}
	norm := NormalizeBattletag(tag)
	existing, err := scanGameAccount(s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT `+gameAccountCols+` FROM game_accounts WHERE battletag_norm = ?`, norm))
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, api.InvalidFields(map[string][]string{"battletag": {"该游戏 ID 已被其他账号绑定，如有疑问请联系管理员"}})
	}
	if err := validateRanks(in.RankTank, in.RankDamage, in.RankSupport); err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	ga := GameAccount{UserID: ctx.Viewer.ID, Version: 1, Battletag: tag, BattletagNorm: norm, RankTank: in.RankTank, RankDamage: in.RankDamage, RankSupport: in.RankSupport, RanksUpdatedAt: now, CreatedAt: now, UpdatedAt: now}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var count, limit int
		if err := tx.QueryRowContext(txCtx, `SELECT (SELECT COUNT(*) FROM game_accounts WHERE user_id=?),CASE WHEN max_game_accounts=0 THEN 5 ELSE max_game_accounts END FROM site_settings WHERE id=1`, ctx.Viewer.ID).Scan(&count, &limit); err != nil {
			return err
		}
		if count >= limit {
			return api.Invalid(fmt.Sprintf("每人最多绑定 %d 个游戏 ID。", limit))
		}
		res, err := tx.ExecContext(txCtx, `INSERT INTO game_accounts (user_id, battletag, battletag_norm, rank_tank, rank_damage, rank_support, ranks_updated_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ga.UserID, ga.Battletag, ga.BattletagNorm, ga.RankTank, ga.RankDamage, ga.RankSupport, db.FormatUTC(now), db.FormatUTC(now), db.FormatUTC(now))
		if err != nil {
			return err
		}
		ga.ID, err = res.LastInsertId()
		return err
	}); err != nil {
		return nil, err
	}
	res := toGameAccountResult(ga)
	return &res, nil
}

func (s *Service) UpdateGameAccount(ctx *app.Ctx, in UpdateGameAccountInput) (*GameAccountResult, error) {
	if in.Changes != nil {
		return s.patchGame(ctx, in)
	}
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	ga, err := scanGameAccount(s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT `+gameAccountCols+` FROM game_accounts WHERE id = ?`, int64(in.ID)))
	if err != nil {
		return nil, err
	}
	if ga == nil || ga.UserID != ctx.Viewer.ID {
		return nil, api.NotFound("游戏 ID 不存在")
	}
	if err := validateRanks(in.RankTank, in.RankDamage, in.RankSupport); err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	if (ga.RankTank != in.RankTank) || (ga.RankDamage != in.RankDamage) || (ga.RankSupport != in.RankSupport) {
		ga.RanksUpdatedAt = now
	}
	ga.RankTank, ga.RankDamage, ga.RankSupport, ga.UpdatedAt = in.RankTank, in.RankDamage, in.RankSupport, now
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(txCtx, `UPDATE game_accounts SET rank_tank=?, rank_damage=?, rank_support=?, ranks_updated_at=?, updated_at=?, version=version+1 WHERE id=? AND user_id=?`,
			ga.RankTank, ga.RankDamage, ga.RankSupport, db.FormatUTC(ga.RanksUpdatedAt), db.FormatUTC(ga.UpdatedAt), ga.ID, ga.UserID)
		return err
	}); err != nil {
		return nil, err
	}
	ga.Version++
	res := toGameAccountResult(*ga)
	return &res, nil
}

func (s *Service) patchGame(ctx *app.Ctx, in UpdateGameAccountInput) (*GameAccountResult, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	if in.BaseVersion == nil || *in.BaseVersion < 0 {
		return nil, api.Invalid("请提供游戏 ID 版本。")
	}
	var out *GameAccountResult
	now := s.clock.Now().UTC()
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := s.patchActor(ctx, txCtx, tx); err != nil {
			return err
		}
		ga, err := scanGameAccount(tx.QueryRowContext(txCtx, `SELECT `+gameAccountCols+` FROM game_accounts WHERE id=? AND user_id=?`, int64(in.ID), ctx.Viewer.ID))
		if err != nil {
			return err
		}
		if ga == nil {
			return api.NotFound("游戏 ID 不存在")
		}
		gvals := func(g *GameAccount) GameValues {
			return GameValues{Battletag: g.Battletag, RankTank: g.RankTank, RankDamage: g.RankDamage, RankSupport: g.RankSupport}
		}
		if ga.Version != *in.BaseVersion {
			return api.Stale(GameCurrent{Version: ga.Version, Values: gvals(ga)})
		}
		result := toGameAccountResult(*ga)
		out = &result
		out.Fields, out.SavedAt = map[string][]string{}, now
		ch := in.Changes
		if ch.Battletag != nil {
			tag := strings.TrimSpace(*ch.Battletag)
			if err := ValidateBattletag(tag); err != nil {
				out.Fields["battletag"] = []string{err.Error()}
			} else {
				var used int
				if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM game_accounts WHERE battletag_norm=? AND id<>?`, NormalizeBattletag(tag), ga.ID).Scan(&used); err != nil {
					return err
				}
				if used > 0 {
					out.Fields["battletag"] = []string{"该游戏 ID 已被其他账号绑定，如有疑问请联系管理员"}
				} else {
					ga.Battletag, ga.BattletagNorm, out.Saved = tag, NormalizeBattletag(tag), append(out.Saved, "battletag")
				}
			}
		}
		changedRanks := false
		for _, r := range []struct {
			name string
			val  *int
			cur  **int
		}{{"rank_tank", ch.RankTank, &ga.RankTank}, {"rank_damage", ch.RankDamage, &ga.RankDamage}, {"rank_support", ch.RankSupport, &ga.RankSupport}} {
			if !ch.present[r.name] && r.val == nil {
				continue
			}
			if r.val != nil && !ValidRankScore(*r.val) {
				out.Fields[r.name] = []string{"非法段位分数"}
				continue
			}
			changedRanks = changedRanks || !sameRank(*r.cur, r.val)
			*r.cur, out.Saved = r.val, append(out.Saved, r.name)
		}
		if changedRanks {
			ga.RanksUpdatedAt = now
		}
		if len(out.Saved) > 0 {
			if _, err := tx.ExecContext(txCtx, `UPDATE game_accounts SET battletag=?,battletag_norm=?,rank_tank=?,rank_damage=?,rank_support=?,ranks_updated_at=?,updated_at=?,version=version+1 WHERE id=? AND user_id=? AND version=?`,
				ga.Battletag, ga.BattletagNorm, ga.RankTank, ga.RankDamage, ga.RankSupport, db.FormatUTC(ga.RanksUpdatedAt), db.FormatUTC(now), ga.ID, ga.UserID, ga.Version); err != nil {
				return err
			}
			ga.Version++
		}
		vals := gvals(ga)
		out.Version, out.Values, out.Battletag = ga.Version, &vals, ga.Battletag
		out.RankTank, out.RankDamage, out.RankSupport = ga.RankTank, ga.RankDamage, ga.RankSupport
		out.TankLabel, out.DamageLabel, out.SupportLabel = FormatRank(ga.RankTank), FormatRank(ga.RankDamage), FormatRank(ga.RankSupport)
		out.RanksUpdatedAt = ga.RanksUpdatedAt
		return nil
	})
	return out, err
}

func (s *Service) DeleteGameAccount(ctx *app.Ctx, id int64) (*ActionOut, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	ga, err := scanGameAccount(s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT `+gameAccountCols+` FROM game_accounts WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	if ga == nil || ga.UserID != ctx.Viewer.ID {
		return nil, api.NotFound("游戏 ID 不存在")
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := s.patchActor(ctx, txCtx, tx); err != nil {
			return err
		}
		var owner int64
		if err := tx.QueryRowContext(txCtx, `SELECT user_id FROM game_accounts WHERE id=?`, id).Scan(&owner); errors.Is(err, sql.ErrNoRows) || (err == nil && owner != ctx.Viewer.ID) {
			return api.NotFound("游戏 ID 不存在")
		} else if err != nil {
			return err
		}
		var title string
		if err := tx.QueryRowContext(txCtx, `SELECT t.title FROM individual_signups x JOIN tournaments t ON t.id=x.tournament_id WHERE x.game_account_id=? AND t.status IN ('draft','published') LIMIT 1`, id).Scan(&title); err == nil {
			return api.Invalid(fmt.Sprintf("这个游戏 ID 正用于活动「%s」的报名，请先取消报名再删除。", title))
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err := tx.ExecContext(txCtx, `DELETE FROM game_accounts WHERE id = ? AND user_id = ?`, id, ctx.Viewer.ID)
		return err
	}); err != nil {
		return nil, err
	}
	return &ActionOut{Result: "ok", Message: "游戏 ID 已删除。"}, nil
}

type ContactChanges struct {
	Type  *string `json:"type,omitempty"`
	Value *string `json:"value,omitempty"`
}

type ContactValues struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type ContactCurrent struct {
	Version int64         `json:"version"`
	Values  ContactValues `json:"values"`
}

type AddContactInput struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type UpdateContactInput struct {
	ID          api.ID         `path:"id"`
	BaseVersion int64          `json:"base_version"`
	Changes     ContactChanges `json:"changes"`
}

type ContactResult struct {
	ID        int64               `json:"id"`
	Version   int64               `json:"version"`
	Saved     []string            `json:"saved"`
	Fields    map[string][]string `json:"fields,omitempty"`
	Values    *ContactValues      `json:"values,omitempty"`
	SavedAt   time.Time           `json:"saved_at"`
	Type      string              `json:"type"`
	TypeLabel string              `json:"type_label"`
	Value     string              `json:"value"`
	CreatedAt time.Time           `json:"created_at"`
}

func toContactResult(c Contact) ContactResult {
	label := AllContactTypes[c.Type]
	if label == "" {
		label = c.Type
	}
	return ContactResult{ID: c.ID, Version: c.Version, Saved: []string{}, Type: c.Type, TypeLabel: label, Value: c.Value, CreatedAt: c.CreatedAt}
}

func mapContactResults(cs []Contact) []ContactResult {
	out := make([]ContactResult, 0, len(cs))
	for _, c := range cs {
		out = append(out, toContactResult(c))
	}
	return out
}

func (s *Service) AddContact(ctx *app.Ctx, in AddContactInput) (*ContactResult, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	cType, val := strings.TrimSpace(in.Type), strings.TrimSpace(in.Value)
	if !IsValidContactType(cType) {
		return nil, api.InvalidFields(map[string][]string{"type": {"未知的联系方式类型。"}})
	}
	if err := ValidateContact(cType, val); err != nil {
		return nil, api.InvalidFields(map[string][]string{"value": {err.Error()}})
	}
	now := s.clock.Now().UTC()
	c := Contact{UserID: ctx.Viewer.ID, Version: 1, Type: cType, Value: val, CreatedAt: now, UpdatedAt: now}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := s.patchActor(ctx, txCtx, tx); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM contacts WHERE user_id=? AND type=?`, ctx.Viewer.ID, cType).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return api.InvalidFields(map[string][]string{"type": {"每种联系方式只能填写一次。"}})
		}
		res, err := tx.ExecContext(txCtx, `INSERT INTO contacts (user_id, type, value, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, c.UserID, c.Type, c.Value, db.FormatUTC(now), db.FormatUTC(now))
		if err != nil {
			return err
		}
		c.ID, err = res.LastInsertId()
		return err
	}); err != nil {
		return nil, err
	}
	res := toContactResult(c)
	return &res, nil
}

func (s *Service) UpdateContact(ctx *app.Ctx, in UpdateContactInput) (*ContactResult, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	if in.BaseVersion < 0 {
		return nil, api.Invalid("请提供联系方式版本。")
	}
	now := s.clock.Now().UTC()
	var out *ContactResult
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := s.patchActor(ctx, txCtx, tx); err != nil {
			return err
		}
		contact, err := scanContact(tx.QueryRowContext(txCtx, `SELECT `+contactCols+` FROM contacts WHERE id=? AND user_id=?`, int64(in.ID), ctx.Viewer.ID))
		if err != nil {
			return err
		}
		if contact == nil {
			return api.NotFound("联系方式不存在")
		}
		old := ContactValues{Type: contact.Type, Value: contact.Value}
		if contact.Version != in.BaseVersion {
			return api.Stale(ContactCurrent{Version: contact.Version, Values: old})
		}
		result := toContactResult(*contact)
		out = &result
		out.Fields, out.SavedAt = map[string][]string{}, now
		vals := old
		if in.Changes.Type != nil {
			vals.Type = strings.TrimSpace(*in.Changes.Type)
		}
		if in.Changes.Value != nil {
			vals.Value = strings.TrimSpace(*in.Changes.Value)
		}
		if err := ValidateContact(vals.Type, vals.Value); err != nil {
			out.Fields["value"] = []string{err.Error()}
		} else {
			var dups int
			if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM contacts WHERE user_id=? AND type=? AND id<>?`, contact.UserID, vals.Type, contact.ID).Scan(&dups); err != nil {
				return err
			}
			if dups > 0 {
				out.Fields["type"] = []string{"每种联系方式只能填写一次。"}
			}
		}
		if len(out.Fields) == 0 && (in.Changes.Type != nil || in.Changes.Value != nil) {
			if _, err := tx.ExecContext(txCtx, `UPDATE contacts SET type=?,value=?,updated_at=?,version=version+1 WHERE id=? AND user_id=? AND version=?`,
				vals.Type, vals.Value, db.FormatUTC(now), contact.ID, contact.UserID, contact.Version); err != nil {
				return err
			}
			contact.Type, contact.Value, contact.Version = vals.Type, vals.Value, contact.Version+1
			if in.Changes.Type != nil {
				out.Saved = append(out.Saved, "type")
			}
			if in.Changes.Value != nil {
				out.Saved = append(out.Saved, "value")
			}
		} else {
			vals = old
		}
		out.Version, out.Type, out.Value, out.TypeLabel, out.Values = contact.Version, contact.Type, contact.Value, AllContactTypes[contact.Type], &vals
		return nil
	})
	return out, err
}

func (s *Service) DeleteContact(ctx *app.Ctx, id int64) (*ActionOut, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	c, err := scanContact(s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT `+contactCols+` FROM contacts WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	if c == nil || c.UserID != ctx.Viewer.ID {
		return nil, api.NotFound("联系方式不存在")
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(txCtx, `DELETE FROM contacts WHERE id = ? AND user_id = ?`, id, ctx.Viewer.ID)
		return err
	}); err != nil {
		return nil, err
	}
	return &ActionOut{Result: "ok", Message: "联系方式已删除。"}, nil
}

type DeleteAccountInput struct {
	Password string `json:"password"`
}

func (s *Service) DeleteAccount(ctx *app.Ctx, in DeleteAccountInput) (*ActionOut, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	if s.oidcLogin != nil {
		sess, err := s.sessions.Lookup(ctx.Context, ctx.SessionToken)
		if err != nil || sess == nil || sess.UserID != u.ID || !sess.RecentlyReauthed(s.clock.Now()) {
			return nil, api.NewErr(400, "reauth_required", "请先重新确认身份。")
		}
	} else if match, _, err := auth.Verify(ctx.Context, u.PasswordHash, in.Password); err != nil || !match {
		return nil, api.InvalidFields(map[string][]string{"password": {"当前密码不正确。"}})
	}
	now := s.clock.Now().UTC()
	var retiredImages []int64
	keepBatch := ""
	if ctx.Letters != nil {
		keepBatch = ctx.Letters.Key
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if s.oidcLogin != nil {
			if _, err := tx.ExecContext(txCtx, "DELETE FROM oidc_identities WHERE user_id = ?", u.ID); err != nil {
				return err
			}
		}
		var active int
		if err := tx.QueryRowContext(txCtx, `SELECT is_active FROM users WHERE id = ?`, u.ID).Scan(&active); err != nil {
			return err
		}
		if active != 1 {
			return api.Unauthorized("账号不存在或已停用")
		}
		rows, err := tx.QueryContext(txCtx, `SELECT DISTINCT image_id FROM avatar_submissions WHERE user_id=? AND image_id IS NOT NULL`, u.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			retiredImages = append(retiredImages, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(retiredImages) > 0 && s.media == nil {
			return api.NewErr(503, "unavailable", "头像处理暂时不可用。")
		}
		del := fmt.Sprintf("deleted-%d@deleted.invalid", u.ID)
		for _, st := range []struct {
			q    string
			args []any
		}{
			{`DELETE FROM email_codes WHERE email_norm=?`, []any{u.EmailNorm}},
			{`DELETE FROM account_code_flows WHERE email_norm=?`, []any{NormalizeEmail(u.EmailNorm)}},
			{`UPDATE users SET email=?, email_norm=?, password_hash='!', nickname='已注销用户', is_sjtu=0, is_active=0, is_superuser=0, deactivation_note='用户自行注销', last_login_at=NULL, motto='', main_role='', flex_roles='', show_rank=0, show_contacts=0, avatar_image_id=NULL, version=version+1, updated_at=? WHERE id=?`, []any{del, del, db.FormatUTC(now), u.ID}},
			{`DELETE FROM held_letters WHERE actor_id=? AND batch<>?`, []any{u.ID, keepBatch}},
			{`DELETE FROM moderation_items WHERE target_type IN('nickname','motto') AND target_id=?`, []any{u.ID}},
			{`DELETE FROM images WHERE id IN(SELECT image_id FROM avatar_submissions WHERE user_id=? AND image_id IS NOT NULL)`, []any{u.ID}},
			{`DELETE FROM avatar_submissions WHERE user_id=?`, []any{u.ID}},
			{`DELETE FROM game_accounts WHERE user_id=?`, []any{u.ID}},
			{`DELETE FROM contacts WHERE user_id=?`, []any{u.ID}},
			{`DELETE FROM user_roles WHERE user_id=?`, []any{u.ID}},
			{`DELETE FROM feature_user_rules WHERE user_id=?`, []any{u.ID}},
			{`DELETE FROM email_changes WHERE user_id=?`, []any{u.ID}},
			{`DELETE FROM member_group_memberships WHERE user_id=?`, []any{u.ID}},
			{`DELETE FROM individual_signups WHERE user_id=?`, []any{u.ID}},
		} {
			if _, err := tx.ExecContext(txCtx, st.q, st.args...); err != nil {
				return err
			}
		}
		if s.sessions != nil {
			return s.sessions.DeleteAllTx(txCtx, tx, u.ID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	for _, id := range retiredImages {
		s.media.DeleteImageFiles(id)
	}
	ctx.ClearSessionCookie()
	return &ActionOut{Result: "ok", Message: "账号已注销。"}, nil
}

type ExportGroup struct {
	GroupID int64  `json:"group_id"`
	Name    string `json:"name"`
	Title   string `json:"title"`
}

type AccountExportData struct {
	User         *User               `json:"user"`
	GameAccounts []GameAccountResult `json:"game_accounts"`
	Contacts     []ContactResult     `json:"contacts"`
	Roles        []string            `json:"roles"`
	MemberGroups []ExportGroup       `json:"member_groups"`
	ExportedAt   time.Time           `json:"exported_at"`
}

func (s *Service) ExportAccount(ctx *app.Ctx) (*AccountExportData, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	gas, err := s.store.GetGameAccountsByUserID(ctx.Context, u.ID)
	if err != nil {
		return nil, err
	}
	contacts, err := s.store.GetContactsByUserID(ctx.Context, u.ID)
	if err != nil {
		return nil, err
	}
	roles, err := s.store.GetUserRoles(ctx.Context, u.ID)
	if err != nil {
		return nil, err
	}
	rows, err := s.d.ReadPool().QueryContext(ctx.Context, `SELECT g.id, g.name, m.title FROM member_group_memberships m JOIN member_groups g ON g.id = m.group_id WHERE m.user_id = ? ORDER BY g.sort_order, g.id`, u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []ExportGroup{}
	for rows.Next() {
		var g ExportGroup
		if err := rows.Scan(&g.GroupID, &g.Name, &g.Title); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &AccountExportData{User: u, GameAccounts: mapGameResults(gas), Contacts: mapContactResults(contacts), Roles: roles, MemberGroups: groups, ExportedAt: s.clock.Now().UTC()}, nil
}

func setUserAvatarTx(ctx context.Context, tx *db.Tx, uid int64, imgID *int64, now time.Time) error {
	var v any
	if imgID != nil && *imgID > 0 {
		v = *imgID
	}
	_, err := tx.ExecContext(ctx, `UPDATE users SET avatar_image_id = ?, version = version + 1, updated_at = ? WHERE id = ?`, v, db.FormatUTC(now), uid)
	return err
}

func (s *Service) SubmitAvatar(ctx *app.Ctx, fileName, dataURL string) (*media.Image, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	v := ctx.Viewer
	if !v.CanUse(FeatureAvatarUpload) {
		return nil, api.NewErr(http.StatusForbidden, "feature_denied", FeatureDeniedMessage)
	}
	if s.media == nil {
		return nil, fmt.Errorf("图片服务尚未连接")
	}
	body := strings.TrimSpace(dataURL)
	if strings.HasPrefix(body, "data:") {
		if _, b, ok := strings.Cut(body, ","); ok {
			body = b
		}
	}
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil || len(raw) == 0 {
		return nil, api.Invalid("头像图片数据解析失败")
	}
	if s.limiter != nil {
		retry, ok, err := s.limiter.Allow(ctx.Context, fmt.Sprintf("avatar:%d", v.ID), ratelimit.AvatarUpload)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, api.TooManyRequests(retry)
		}
	}
	img, err := s.media.Upload(ctx, media.UploadInput{Title: "用户头像", FileName: fileName, CollectionKey: "user_avatar", Reader: bytes.NewReader(raw), FileSize: int64(len(raw))})
	if err != nil {
		return nil, err
	}
	u, err := s.store.GetByID(ctx.Context, v.ID)
	if err != nil {
		return nil, err
	}
	ownedIDs, _ := s.store.UserUploadedFaceIDs(ctx.Context, v.ID)
	oldID, now := u.AvatarImageID, ctx.Now().UTC()
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(txCtx, `INSERT INTO avatar_submissions (user_id, image_id, status, handling_note, reviewed_at, created_at) VALUES (?, ?, 'approved', '', NULL, ?)`, v.ID, img.ID, db.FormatUTC(now)); err != nil {
			return err
		}
		return setUserAvatarTx(txCtx, tx, v.ID, &img.ID, now)
	}); err != nil {
		return nil, err
	}
	if oldID != nil {
		if _, ok := ownedIDs[*oldID]; ok {
			_ = s.media.RetireUnusedUserAvatar(ctx, *oldID)
		}
	}
	return img, nil
}

func (s *Service) RemoveAvatar(ctx *app.Ctx) error {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return api.Unauthorized("要先登录")
	}
	u, err := s.store.GetByID(ctx.Context, ctx.Viewer.ID)
	if err != nil || u.AvatarImageID == nil {
		return err
	}
	oldID := *u.AvatarImageID
	ownedIDs, _ := s.store.UserUploadedFaceIDs(ctx.Context, ctx.Viewer.ID)
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		return setUserAvatarTx(txCtx, tx, ctx.Viewer.ID, nil, ctx.Now().UTC())
	}); err != nil {
		return err
	}
	if _, ok := ownedIDs[oldID]; ok && s.media != nil {
		_ = s.media.RetireUnusedUserAvatar(ctx, oldID)
	}
	return nil
}

func (s *Service) ListAvatars(ctx *app.Ctx, status string, page, pageSize int) ([]AvatarSubmission, int, error) {
	if ctx == nil || ctx.Viewer == nil || !ctx.Viewer.HasCap(CapModerationReview) {
		return nil, 0, api.Forbidden()
	}
	return s.store.ListAvatarSubmissions(ctx.Context, status, page, pageSize)
}

func (s *Service) TakeDownAvatar(ctx *app.Ctx, submissionID int64, note string) error {
	return s.ReviewAvatar(ctx, submissionID, "other", note)
}

func (s *Service) ReviewAvatar(ctx *app.Ctx, submissionID int64, reason, note string) error {
	if ctx == nil || ctx.Viewer == nil || !ctx.Viewer.HasCap(CapModerationReview) {
		return api.Forbidden()
	}
	if avatarReasonLabel(reason) == "" {
		return api.InvalidFields(map[string][]string{"reason": {"请选一个原因。"}})
	}
	if utf8.RuneCountInString(note) > 200 {
		return api.InvalidFields(map[string][]string{"note": {"说明最多200字。"}})
	}
	if s.media == nil {
		return api.NewErr(503, "unavailable", "头像处理暂时不可用。")
	}
	now := ctx.Now().UTC()
	var imageID int64
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var userID int64
		var image, current sql.NullInt64
		var status, email, nick string
		err := tx.QueryRowContext(txCtx, `SELECT a.user_id,a.image_id,a.status,u.avatar_image_id,u.email,u.nickname FROM avatar_submissions a JOIN users u ON u.id=a.user_id WHERE a.id=?`, submissionID).
			Scan(&userID, &image, &status, &current, &email, &nick)
		if errors.Is(err, sql.ErrNoRows) {
			return api.NotFound("头像记录不存在")
		}
		if err != nil {
			return err
		}
		if status != "approved" {
			return api.NewErr(409, "state_changed", "这张头像已经被处理过了，刷新看看。")
		}
		if !image.Valid || !current.Valid || image.Int64 != current.Int64 {
			return api.NewErr(409, "state_changed", "这张头像现在没在用，不用撤下。")
		}
		imageID = image.Int64
		if _, err := tx.ExecContext(txCtx, `UPDATE avatar_submissions SET status='taken_down',reason=?,note=?,handling_note=?,reviewed_by=?,reviewed_at=? WHERE id=?`,
			reason, note, note, ctx.Viewer.ID, db.FormatUTC(now), submissionID); err != nil {
			return err
		}
		if err := setUserAvatarTx(txCtx, tx, userID, nil, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `DELETE FROM images WHERE id=?`, imageID); err != nil {
			return err
		}
		facts := [][2]string{{"原因", avatarReasonLabel(reason)}}
		if note != "" {
			facts = append(facts, [2]string{"说明", note})
		}
		if _, err := outbox.Send(txCtx, tx, ctx.Letters, s.siteURL, mail.Letter{
			Subject: "你的头像已被撤下", Lead: "你正在用的头像被管理员撤下了，现在显示的是默认头像。",
			Facts: facts, Paragraphs: []string{"那张图已经删除。你可以换一张重新上传。"},
			Action: []string{"重新上传", strings.TrimRight(s.siteURL, "/") + "/me/"},
			Reason: "你收到这封邮件，是因为你在社区上传过头像。",
		}, []mail.Person{{Address: email, Name: nick}}, now); err != nil {
			return err
		}
		return audit.Record(txCtx, tx, ctx.Viewer.ID, "avatar.take_down", "avatar_submission", submissionID, map[string]any{"reason": reason, "note": note}, now)
	}); err != nil {
		return err
	}
	s.media.DeleteImageFiles(imageID)
	return nil
}

type DeactivateUserInput struct {
	ID     api.ID `path:"id"`
	Reason string `json:"reason"`
}

type ReactivateUserInput struct {
	ID api.ID `path:"id"`
}

type ListUsersInput struct {
	Page     int    `query:"page"`
	PageSize int    `query:"page_size"`
	Search   string `query:"search"`
}

type AdminUserSummary struct {
	Roles            []string  `json:"roles"`
	ID               int64     `json:"id"`
	Email            string    `json:"email"`
	Nickname         string    `json:"nickname"`
	IsSJTU           bool      `json:"is_sjtu"`
	IsActive         bool      `json:"is_active"`
	IsSuperuser      bool      `json:"is_superuser"`
	EmailVerified    bool      `json:"email_verified"`
	DeactivationNote string    `json:"deactivation_note"`
	CreatedAt        time.Time `json:"created_at"`
}

type ListUsersResult struct {
	Total int                `json:"total"`
	Users []AdminUserSummary `json:"users"`
}

type UserDetailInput struct {
	ID api.ID `path:"id"`
}

type UserDetailResult struct {
	LastLoginAt  *time.Time          `json:"last_login_at"`
	IsDeleted    bool                `json:"is_deleted"`
	OwnAccount   bool                `json:"own_account"`
	User         *User               `json:"user"`
	Roles        []string            `json:"roles"`
	Rules        map[string]bool     `json:"rules"`
	GameAccounts []GameAccountResult `json:"game_accounts"`
	Contacts     []ContactResult     `json:"contacts"`
}

type UpdateUserRolesInput struct {
	ID    api.ID   `path:"id"`
	Roles []string `json:"roles"`
}

type UpdateUserRolesResult struct {
	Result  string   `json:"result"`
	Roles   []string `json:"roles"`
	Message string   `json:"message"`
}

type UpdateUserRulesInput struct {
	ID    api.ID          `path:"id"`
	Rules map[string]bool `json:"rules"`
}

type RoleRestrictionItem struct {
	Role    string `json:"role"`
	Feature string `json:"feature"`
}

type FeatureRoleRestrictionsResult struct {
	Restrictions []RoleRestrictionItem `json:"restrictions"`
}

type SetFeatureRoleRestrictionsInput struct {
	Restrictions []RoleRestrictionItem `json:"restrictions"`
}

func (s *Service) DeactivateUser(ctx *app.Ctx, in DeactivateUserInput) (*ActionOut, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, api.InvalidFields(map[string][]string{"reason": {"停用原因必填。"}})
	}
	if len(reason) > 200 {
		return nil, api.InvalidFields(map[string][]string{"reason": {"停用原因最多 200 字。"}})
	}
	u, err := s.store.GetByID(ctx.Context, int64(in.ID))
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, api.NotFound("用户不存在")
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(txCtx, `UPDATE users SET is_active=0, deactivation_note=?, updated_at=? WHERE id=?`, reason, db.FormatUTC(s.clock.Now().UTC()), int64(in.ID)); err != nil {
			return err
		}
		if s.sessions != nil {
			return s.sessions.DeleteAllTx(txCtx, tx, int64(in.ID))
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return &ActionOut{Result: "ok", Message: "账号已停用。"}, nil
}

func (s *Service) ReactivateUser(ctx *app.Ctx, in ReactivateUserInput) (*ActionOut, error) {
	u, err := s.store.GetByID(ctx.Context, int64(in.ID))
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, api.NotFound("用户不存在")
	}
	if strings.HasSuffix(u.Email, "@deleted.invalid") {
		return nil, api.Invalid("注销账号不能重新启用。")
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(txCtx, `UPDATE users SET is_active=1, deactivation_note='', updated_at=? WHERE id=?`, db.FormatUTC(s.clock.Now().UTC()), int64(in.ID))
		return err
	}); err != nil {
		return nil, err
	}
	return &ActionOut{Result: "ok", Message: "账号已重新启用。"}, nil
}

func (s *Service) ListUsers(ctx *app.Ctx, in ListUsersInput) (*ListUsersResult, error) {
	page, pageSize := max(in.Page, 1), in.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	isSuper := ctx.Viewer != nil && ctx.Viewer.Superuser
	where, args := "", []any(nil)
	if term := strings.TrimSpace(in.Search); term != "" {
		like := "%" + term + "%"
		if isSuper {
			where, args = " WHERE nickname LIKE ? OR email LIKE ?", []any{like, like}
		} else {
			where, args = " WHERE nickname LIKE ?", []any{like}
		}
	}
	var total int
	if err := s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT COUNT(*) FROM users`+where, args...).Scan(&total); err != nil {
		return nil, err
	}
	rows, err := s.d.ReadPool().QueryContext(ctx.Context, `SELECT `+userColumns+` FROM users`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return nil, err
	}
	var users []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		if u != nil {
			users = append(users, u)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rolesByUser := map[int64][]string{}
	if len(users) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(users)), ",")
		rargs := make([]any, len(users))
		for i, u := range users {
			rargs[i] = u.ID
		}
		rrows, err := s.d.ReadPool().QueryContext(ctx.Context, `SELECT user_id, role FROM user_roles WHERE user_id IN (`+ph+`) ORDER BY role`, rargs...)
		if err != nil {
			return nil, err
		}
		for rrows.Next() {
			var uid int64
			var role string
			if err := rrows.Scan(&uid, &role); err != nil {
				rrows.Close()
				return nil, err
			}
			rolesByUser[uid] = append(rolesByUser[uid], role)
		}
		rrows.Close()
		if err := rrows.Err(); err != nil {
			return nil, err
		}
	}
	summaries := make([]AdminUserSummary, 0, len(users))
	for _, u := range users {
		email := u.Email
		if !isSuper {
			email = ""
		}
		summaries = append(summaries, AdminUserSummary{
			ID: u.ID, Roles: rolesByUser[u.ID], Email: email, Nickname: u.Nickname,
			IsSJTU: u.IsSJTU, IsActive: u.IsActive, IsSuperuser: u.IsSuperuser,
			EmailVerified: u.EmailVerified(), DeactivationNote: u.DeactivationNote, CreatedAt: u.CreatedAt,
		})
	}
	return &ListUsersResult{Total: total, Users: summaries}, nil
}

func (s *Service) GetUserDetail(ctx *app.Ctx, in UserDetailInput) (*UserDetailResult, error) {
	uid := int64(in.ID)
	u, err := s.store.GetByID(ctx.Context, uid)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, api.NotFound("用户不存在")
	}
	roles, err := s.store.GetUserRoles(ctx.Context, uid)
	if err != nil {
		return nil, err
	}
	rulesMap, err := s.store.GetFeatureUserRules(ctx.Context, uid)
	if err != nil {
		return nil, err
	}
	rulesStr := map[string]bool{}
	for f, allowed := range rulesMap {
		rulesStr[string(f)] = allowed
	}
	gas, err := s.store.GetGameAccountsByUserID(ctx.Context, uid)
	if err != nil {
		return nil, err
	}
	var contactResults []ContactResult
	if ctx.Viewer != nil && (ctx.Viewer.Superuser || ctx.Viewer.HasCap(CapContactsView)) {
		contacts, err := s.store.GetContactsByUserID(ctx.Context, uid)
		if err != nil {
			return nil, err
		}
		contactResults = mapContactResults(contacts)
	}
	var loginRaw sql.NullString
	if err := s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT last_login_at FROM users WHERE id=?`, u.ID).Scan(&loginRaw); err != nil {
		return nil, err
	}
	var lastLogin *time.Time
	if loginRaw.Valid {
		parsed, err := db.ParseUTC(loginRaw.String)
		if err != nil {
			return nil, fmt.Errorf("读取最后登录时间失败: %w", err)
		}
		lastLogin = &parsed
	}
	isDeleted := strings.HasSuffix(u.Email, "@deleted.invalid")
	if ctx.Viewer != nil && !ctx.Viewer.Superuser {
		u.Email, u.EmailNorm = "", ""
	}
	return &UserDetailResult{
		LastLoginAt: lastLogin, IsDeleted: isDeleted, OwnAccount: ctx.Viewer != nil && ctx.Viewer.ID == u.ID,
		User: u, Roles: roles, Rules: rulesStr, GameAccounts: mapGameResults(gas), Contacts: contactResults,
	}, nil
}

func (s *Service) UpdateUserRoles(ctx *app.Ctx, in UpdateUserRolesInput) (*UpdateUserRolesResult, error) {
	if ctx.Viewer == nil || !ctx.Viewer.Superuser || ctx.Viewer.Disabled {
		return nil, api.Forbidden()
	}
	validRoles := map[string]bool{}
	for _, r := range AllStoredRoles {
		validRoles[r] = true
	}
	rows, err := s.d.ReadPool().QueryContext(ctx.Context, `SELECT role FROM user_roles UNION SELECT role FROM feature_role_restrictions`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			rows.Close()
			return nil, err
		}
		validRoles[r] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, r := range []string{RoleSJTU, RoleExternal, RoleContributor} {
		delete(validRoles, r)
	}
	unique, seen := []string{}, map[string]bool{}
	for _, r := range in.Roles {
		if !validRoles[r] {
			return nil, api.Invalid("未知或非存库角色: " + r)
		}
		if !seen[r] {
			unique, seen[r] = append(unique, r), true
		}
	}
	u, err := s.store.GetByID(ctx.Context, int64(in.ID))
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, api.NotFound("用户不存在")
	}
	ts := db.FormatUTC(s.clock.Now().UTC())
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(txCtx, `DELETE FROM user_roles WHERE user_id = ?`, int64(in.ID)); err != nil {
			return err
		}
		for _, r := range unique {
			if _, err := tx.ExecContext(txCtx, `INSERT INTO user_roles (user_id, role, created_at) VALUES (?, ?, ?)`, int64(in.ID), r, ts); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return &UpdateUserRolesResult{Result: "ok", Roles: unique, Message: "角色已更新。"}, nil
}

func (s *Service) UpdateUserRules(ctx *app.Ctx, in UpdateUserRulesInput) (*ActionOut, error) {
	rules := map[app.Feature]bool{}
	for fStr, allowed := range in.Rules {
		feat := app.Feature(fStr)
		if !IsValidFeature(feat) {
			return nil, api.Invalid("未知的功能标识: " + fStr)
		}
		rules[feat] = allowed
	}
	u, err := s.store.GetByID(ctx.Context, int64(in.ID))
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, api.NotFound("用户不存在")
	}
	ts := db.FormatUTC(s.clock.Now().UTC())
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(txCtx, `DELETE FROM feature_user_rules WHERE user_id = ?`, int64(in.ID)); err != nil {
			return err
		}
		for feat, allowed := range rules {
			if _, err := tx.ExecContext(txCtx, `INSERT INTO feature_user_rules (user_id, feature, denied, created_at) VALUES (?, ?, ?, ?)`, int64(in.ID), string(feat), db.BoolInt(!allowed), ts); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return &ActionOut{Result: "ok", Message: "规则已更新。"}, nil
}

func (s *Service) GetFeatureRoleRestrictions(ctx *app.Ctx) (*FeatureRoleRestrictionsResult, error) {
	restrs, err := s.store.GetFeatureRoleRestrictions(ctx.Context)
	if err != nil {
		return nil, err
	}
	var list []RoleRestrictionItem
	for role, feats := range restrs {
		for feat, restricted := range feats {
			if restricted {
				list = append(list, RoleRestrictionItem{Role: role, Feature: string(feat)})
			}
		}
	}
	return &FeatureRoleRestrictionsResult{Restrictions: list}, nil
}

func (s *Service) SetFeatureRoleRestrictions(ctx *app.Ctx, in SetFeatureRoleRestrictionsInput) (*ActionOut, error) {
	restrs := map[string]map[app.Feature]bool{}
	for _, item := range in.Restrictions {
		feat := app.Feature(item.Feature)
		if !IsValidFeature(feat) {
			return nil, api.Invalid("未知的功能标识: " + item.Feature)
		}
		if restrs[item.Role] == nil {
			restrs[item.Role] = map[app.Feature]bool{}
		}
		restrs[item.Role][feat] = true
	}
	ts := db.FormatUTC(s.clock.Now().UTC())
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(txCtx, `DELETE FROM feature_role_restrictions`); err != nil {
			return err
		}
		for role, feats := range restrs {
			for feat, restricted := range feats {
				if restricted {
					if _, err := tx.ExecContext(txCtx, `INSERT INTO feature_role_restrictions (role, feature, created_at) VALUES (?, ?, ?)`, role, string(feat), ts); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return &ActionOut{Result: "ok", Message: "角色限制已更新。"}, nil
}
