package tournaments

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
)

type GameAccountChoice struct {
	ID          int64  `json:"id"`
	Battletag   string `json:"battletag"`
	RankTank    *int   `json:"rank_tank"`
	RankDamage  *int   `json:"rank_damage"`
	RankSupport *int   `json:"rank_support"`
}

type IndividualForm struct {
	Tournament   *Tournament         `json:"tournament"`
	GameAccounts []GameAccountChoice `json:"game_accounts"`
	MySignup     *SignupView         `json:"my_signup"`
	Problems     []string            `json:"problems"`
	CanSubmit    bool                `json:"can_submit"`
	CanCancel    bool                `json:"can_cancel"`
}

type CalendarAddress struct {
	URL    string `json:"url"`
	Webcal string `json:"webcal"`
}

type PersonalIndividualSignup struct {
	ID               int64      `json:"id"`
	TournamentID     int64      `json:"tournament_id"`
	Title            string     `json:"title"`
	StartsAt         *time.Time `json:"starts_at"`
	StartsLabel      string     `json:"starts_label"`
	Battletag        *string    `json:"battletag"`
	RoleTank         bool       `json:"role_tank"`
	RoleDamage       bool       `json:"role_damage"`
	RoleSupport      bool       `json:"role_support"`
	TournamentStatus string     `json:"tournament_status"`
	RegistrationOpen bool       `json:"registration_open"`
	CanCancel        bool       `json:"can_cancel"`
	CanEdit          bool       `json:"can_edit"`
	GameAccountID    *int64     `json:"game_account_id"`
	CreatedAt        time.Time  `json:"created_at"`
}

type SignupInput struct {
	TournamentID  int64
	GameAccountID int64
	Roles         []string
}

func rolesOf(tank, damage, support bool) []string {
	out := []string{}
	if tank {
		out = append(out, "tank")
	}
	if damage {
		out = append(out, "damage")
	}
	if support {
		out = append(out, "support")
	}
	return out
}

func getSignup(ctx context.Context, q db.DBTX, tournamentID, userID int64) (*IndividualSignup, error) {
	var s IndividualSignup
	var ga sql.NullInt64
	var tank, damage, support int
	var created, updated string
	err := q.QueryRowContext(ctx, `SELECT id, tournament_id, user_id, game_account_id, role_tank, role_damage,
		role_support, created_at, updated_at FROM individual_signups WHERE tournament_id = ? AND user_id = ?`,
		tournamentID, userID).Scan(&s.ID, &s.TournamentID, &s.UserID, &ga, &tank, &damage, &support, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ga.Valid {
		x := ga.Int64
		s.GameAccountID = &x
	}
	s.RoleTank, s.RoleDamage, s.RoleSupport = tank == 1, damage == 1, support == 1
	s.CreatedAt, s.UpdatedAt = parseTime(created), parseTime(updated)
	return &s, nil
}

func viewOf(s *IndividualSignup) *SignupView {
	return &SignupView{
		ID: s.ID, GameAccountID: s.GameAccountID, Roles: rolesOf(s.RoleTank, s.RoleDamage, s.RoleSupport),
		CreatedAt: s.CreatedAt,
	}
}

func (s *Service) individualProblems(ctx context.Context, q db.DBTX, t *Tournament, userID int64, now time.Time) ([]string, error) {
	var out []string
	if !t.RegistrationOpen(now) {
		out = append(out, "当前不在报名时间内")
	}
	var active, sjtu, verified, contacts, gas int
	err := q.QueryRowContext(ctx, `SELECT u.is_active, u.is_sjtu, u.email_verified_at IS NOT NULL,
		(SELECT COUNT(*) FROM contacts c WHERE c.user_id = u.id),
		(SELECT COUNT(*) FROM game_accounts g WHERE g.user_id = u.id)
		FROM users u WHERE u.id = ?`, userID).Scan(&active, &sjtu, &verified, &contacts, &gas)
	if err != nil {
		return nil, err
	}
	if active != 1 {
		out = append(out, "你的账号已停用")
		return out, nil
	}
	if verified == 0 {
		out = append(out, "需要先验证邮箱")
	}
	if s.viewers != nil {
		v, err := s.viewers(ctx, userID)
		if err != nil {
			return nil, err
		}
		if v == nil || !v.CanUse(accounts.FeatureTournamentRegister) {
			out = append(out, accounts.FeatureDeniedMessage)
		}
	}
	if t.SjtuOnly && sjtu != 1 {
		out = append(out, "本活动仅限交大成员报名")
	}
	if gas == 0 {
		out = append(out, "需要先添加至少一个游戏 ID")
	}
	if contacts == 0 {
		out = append(out, "需要先填写至少一种联系方式")
	}
	return out, nil
}

func (s *Service) GetIndividualForm(ctx *app.Ctx, tournamentID int64) (*IndividualForm, error) {
	v, err := requireLogin(ctx)
	if err != nil {
		return nil, err
	}
	rd := s.d.ReadPool()
	t, err := GetTournament(ctx.Context, rd, tournamentID)
	if err != nil {
		return nil, err
	}
	if t == nil || (!t.IsPublic() && !v.HasCap(accounts.CapTournamentsManage)) {
		return nil, api.NotFound("活动不存在")
	}
	tCopy := *t
	tCopy.ParticipantContact = ""
	now := ctx.Now().UTC()
	form := &IndividualForm{Tournament: &tCopy, GameAccounts: []GameAccountChoice{}, Problems: []string{}}

	rows, err := rd.QueryContext(ctx.Context, `SELECT id, battletag, rank_tank, rank_damage, rank_support FROM game_accounts WHERE user_id = ? ORDER BY id`, v.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c GameAccountChoice
		var rt, rd2, rs sql.NullInt64
		if err := rows.Scan(&c.ID, &c.Battletag, &rt, &rd2, &rs); err != nil {
			rows.Close()
			return nil, err
		}
		for _, p := range []struct {
			n   sql.NullInt64
			dst **int
		}{{rt, &c.RankTank}, {rd2, &c.RankDamage}, {rs, &c.RankSupport}} {
			if p.n.Valid {
				x := int(p.n.Int64)
				*p.dst = &x
			}
		}
		form.GameAccounts = append(form.GameAccounts, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sg, err := getSignup(ctx.Context, rd, tournamentID, v.ID)
	if err != nil {
		return nil, err
	}
	if sg != nil {
		form.MySignup = viewOf(sg)
	}
	probs, err := s.individualProblems(ctx.Context, rd, t, v.ID, now)
	if err != nil {
		return nil, err
	}
	if probs != nil {
		form.Problems = probs
	}
	form.CanSubmit = len(form.Problems) == 0
	form.CanCancel = sg != nil && (t.RegistrationClosesAt == nil || !now.After(*t.RegistrationClosesAt))
	return form, nil
}

func (s *Service) SignUpIndividual(ctx *app.Ctx, in SignupInput) (*SignupView, error) {
	v, err := requireLogin(ctx)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	var out *SignupView
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		t, err := GetTournament(txCtx, tx, in.TournamentID)
		if err != nil {
			return err
		}
		if t == nil || !t.IsPublic() {
			return api.NotFound("活动不存在")
		}
		probs, err := s.individualProblems(txCtx, tx, t, v.ID, now)
		if err != nil {
			return err
		}
		var owned int
		if in.GameAccountID > 0 {
			if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM game_accounts WHERE id = ? AND user_id = ?`, in.GameAccountID, v.ID).Scan(&owned); err != nil {
				return err
			}
		}
		if owned == 0 {
			probs = append(probs, "请选择你自己的游戏 ID")
		}
		var tank, damage, support int
		for _, r := range in.Roles {
			switch r {
			case "tank":
				tank = 1
			case "damage":
				damage = 1
			case "support":
				support = 1
			}
		}
		if tank+damage+support == 0 {
			probs = append(probs, "至少要勾选一个能打的位置")
		}
		if len(probs) > 0 {
			return api.InvalidFields(map[string][]string{"__all__": probs})
		}
		existing, err := getSignup(txCtx, tx, t.ID, v.ID)
		if err != nil {
			return err
		}
		if existing == nil {
			if _, err := tx.ExecContext(txCtx, `INSERT INTO individual_signups
				(tournament_id, user_id, game_account_id, role_tank, role_damage, role_support, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				t.ID, v.ID, in.GameAccountID, tank, damage, support, db.FormatUTC(now), db.FormatUTC(now)); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(txCtx, `UPDATE individual_signups SET game_account_id = ?, role_tank = ?, role_damage = ?,
			role_support = ?, updated_at = ? WHERE id = ?`, in.GameAccountID, tank, damage, support, db.FormatUTC(now), existing.ID); err != nil {
			return err
		}
		sg, err := getSignup(txCtx, tx, t.ID, v.ID)
		if err != nil {
			return err
		}
		out = viewOf(sg)
		return nil
	})
	return out, err
}

func (s *Service) CancelIndividual(ctx *app.Ctx, tournamentID int64) error {
	v, err := requireLogin(ctx)
	if err != nil {
		return err
	}
	now := ctx.Now().UTC()
	return s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		t, err := GetTournament(txCtx, tx, tournamentID)
		if err != nil {
			return err
		}
		if t == nil || !t.IsPublic() {
			return api.NotFound("活动不存在")
		}
		sg, err := getSignup(txCtx, tx, tournamentID, v.ID)
		if err != nil {
			return err
		}
		if sg == nil {
			return refuse("你还没有报名这项活动")
		}
		if t.RegistrationClosesAt != nil && now.After(*t.RegistrationClosesAt) {
			return refuse("报名已截止，不能再取消")
		}
		_, err = tx.ExecContext(txCtx, `DELETE FROM individual_signups WHERE id = ?`, sg.ID)
		return err
	})
}

func (s *Service) pool(ctx context.Context, q db.DBTX, tournamentID int64) (*PoolView, error) {
	rows, err := q.QueryContext(ctx, `SELECT g.id, g.user_id, u.nickname, g.role_tank, g.role_damage, g.role_support
		FROM individual_signups g JOIN users u ON u.id = g.user_id
		WHERE g.tournament_id = ? ORDER BY g.created_at, g.id`, tournamentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	avatars, err := media.LoadPool(ctx, q, "default_avatar")
	if err != nil {
		return nil, err
	}
	pv := &PoolView{Entries: []PoolEntry{}}
	users := []int64{}
	for rows.Next() {
		var e PoolEntry
		var tank, damage, support int
		if err := rows.Scan(&e.SignupID, &e.UserID, &e.Nickname, &tank, &damage, &support); err != nil {
			return nil, err
		}
		e.Roles = rolesOf(tank == 1, damage == 1, support == 1)
		pv.Total++
		pv.Tank += tank
		pv.Damage += damage
		pv.Support += support
		pv.Entries = append(pv.Entries, e)
		users = append(users, e.UserID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	images, err := publicAvatars(ctx, q, avatars, users)
	if err != nil {
		return nil, err
	}
	for i := range pv.Entries {
		pv.Entries[i].AvatarImageID = images[pv.Entries[i].UserID]
	}
	return pv, nil
}

func publicAvatars(ctx context.Context, q db.DBTX, pool []media.PoolImage, users []int64) (map[int64]*int64, error) {
	out := map[int64]*int64{}
	args, marks, seen := []any{}, []string{}, map[int64]bool{}
	for _, id := range users {
		if id > 0 && !seen[id] {
			seen[id] = true
			args = append(args, id)
			marks = append(marks, "?")
		}
	}
	if len(args) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT id,is_active,main_role,avatar_image_id FROM users WHERE id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var active int
		var role string
		var image sql.NullInt64
		if err := rows.Scan(&id, &active, &role, &image); err != nil {
			return nil, err
		}
		if active != 1 {
			out[id] = nil
		} else if image.Valid {
			v := image.Int64
			out[id] = &v
		} else {
			out[id] = media.PickAvatar(pool, id, role)
		}
	}
	return out, rows.Err()
}

func startsLabel(value *time.Time) string {
	if value == nil {
		return "待定"
	}
	return value.In(shanghai).Format("2006.01.02 15:04")
}

func (s *Service) PersonalIndividualSignups(ctx *app.Ctx) ([]PersonalIndividualSignup, error) {
	viewer, err := requireLogin(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.d.ReadPool().QueryContext(ctx.Context, `SELECT signup.id,signup.tournament_id,t.title,t.starts_at,
		account.battletag,signup.role_tank,signup.role_damage,signup.role_support,t.status,
		t.registration_opens_at,t.registration_closes_at,signup.game_account_id,signup.created_at
		FROM individual_signups signup JOIN tournaments t ON t.id=signup.tournament_id
		LEFT JOIN game_accounts account ON account.id=signup.game_account_id
		WHERE signup.user_id=? ORDER BY signup.created_at DESC,signup.id DESC`, viewer.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PersonalIndividualSignup{}
	for rows.Next() {
		var item PersonalIndividualSignup
		var starts, battletag, opens, closes sql.NullString
		var account sql.NullInt64
		var tank, damage, support int
		var created string
		if err := rows.Scan(&item.ID, &item.TournamentID, &item.Title, &starts, &battletag, &tank, &damage, &support,
			&item.TournamentStatus, &opens, &closes, &account, &created); err != nil {
			return nil, err
		}
		item.StartsAt = nullTime(starts)
		item.StartsLabel = startsLabel(item.StartsAt)
		item.RoleTank, item.RoleDamage, item.RoleSupport = tank == 1, damage == 1, support == 1
		item.CreatedAt = parseTime(created)
		if battletag.Valid {
			tag := battletag.String
			item.Battletag = &tag
		}
		if account.Valid {
			id := account.Int64
			item.GameAccountID = &id
		}
		tournament := &Tournament{Status: item.TournamentStatus, RegistrationOpensAt: nullTime(opens), RegistrationClosesAt: nullTime(closes)}
		item.RegistrationOpen = tournament.RegistrationOpen(ctx.Now().UTC())
		item.CanCancel = item.RegistrationOpen
		item.CanEdit = item.RegistrationOpen
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) PersonalRegistrations(ctx *app.Ctx) (*MineOut, error) {
	if _, err := requireLogin(ctx); err != nil {
		return nil, err
	}
	individuals, err := s.PersonalIndividualSignups(ctx)
	if err != nil {
		return nil, err
	}
	out := &MineOut{IndividualSignups: individuals}
	if s.calendar != nil {
		url, webcal, err := s.calendar(ctx)
		if err != nil {
			return nil, err
		}
		out.Calendar = &CalendarAddress{URL: url, Webcal: webcal}
	}
	return out, nil
}
