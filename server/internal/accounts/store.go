package accounts

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type Store struct{ d *db.DB }

func NewStore(d *db.DB) *Store { return &Store{d: d} }

const (
	userColumns = `id, email, email_norm, password_hash, nickname, is_sjtu,
		agreed_terms_at, agreed_cross_border_at, email_verified_at, password_changed_at,
		version, is_active, is_superuser, deactivation_note, motto, main_role, flex_roles, show_rank, show_contacts,
		avatar_image_id, created_at, updated_at`
	gameAccountCols = `id, user_id, battletag, battletag_norm, rank_tank, rank_damage, rank_support, ranks_updated_at, created_at, updated_at, version`
	contactCols     = `id, user_id, type, value, created_at, updated_at, version`
)

func scanUser(row db.Scanner) (*User, error) {
	var u User
	var isSJTU, isActive, isSuperuser, showRank, showContacts int
	var agreedTerms, agreedCB, created, updated string
	var emailVerified, passwordChanged sql.NullString
	var avatarID sql.NullInt64
	err := row.Scan(
		&u.ID, &u.Email, &u.EmailNorm, &u.PasswordHash, &u.Nickname, &isSJTU,
		&agreedTerms, &agreedCB, &emailVerified, &passwordChanged,
		&u.Version, &isActive, &isSuperuser, &u.DeactivationNote, &u.Motto, &u.MainRole, &u.FlexRoles, &showRank, &showContacts,
		&avatarID, &created, &updated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.IsSJTU, u.IsActive, u.IsSuperuser, u.ShowRank, u.ShowContacts = isSJTU == 1, isActive == 1, isSuperuser == 1, showRank == 1, showContacts == 1
	u.AvatarImageID = db.NullInt64(avatarID)
	u.AgreedTermsAt, u.AgreedCrossBorderAt = db.MustTime(agreedTerms), db.MustTime(agreedCB)
	u.CreatedAt, u.UpdatedAt = db.MustTime(created), db.MustTime(updated)
	u.EmailVerifiedAt, u.PasswordChangedAt = db.NullTime(emailVerified), db.NullTime(passwordChanged)
	return &u, nil
}

func queryUser(ctx context.Context, q db.DBTX, col string, val any) (*User, error) {
	return scanUser(q.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE `+col+` = ?`, val))
}

func (s *Store) GetByID(ctx context.Context, id int64) (*User, error) {
	return queryUser(ctx, s.d.ReadPool(), "id", id)
}
func (s *Store) GetByIDTx(ctx context.Context, tx *db.Tx, id int64) (*User, error) {
	return queryUser(ctx, tx, "id", id)
}
func (s *Store) GetByEmailNorm(ctx context.Context, e string) (*User, error) {
	return queryUser(ctx, s.d.ReadPool(), "email_norm", e)
}
func (s *Store) GetByEmailNormTx(ctx context.Context, tx *db.Tx, e string) (*User, error) {
	return queryUser(ctx, tx, "email_norm", e)
}

func (s *Store) InsertUser(ctx context.Context, tx *db.Tx, u *User) (int64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO users (
		email, email_norm, password_hash, nickname, is_sjtu,
		agreed_terms_at, agreed_cross_border_at, email_verified_at, password_changed_at,
		version, is_active, is_superuser, deactivation_note, motto, main_role, flex_roles, show_rank,
		created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Email, u.EmailNorm, u.PasswordHash, u.Nickname, db.BoolInt(u.IsSJTU),
		db.FormatUTC(u.AgreedTermsAt), db.FormatUTC(u.AgreedCrossBorderAt), db.TimeArg(u.EmailVerifiedAt), db.TimeArg(u.PasswordChangedAt),
		max(u.Version, 1), db.BoolInt(u.IsActive), db.BoolInt(u.IsSuperuser), u.DeactivationNote, u.Motto, u.MainRole, u.FlexRoles, db.BoolInt(u.ShowRank),
		db.FormatUTC(u.CreatedAt), db.FormatUTC(u.UpdatedAt))
	if err != nil {
		return 0, err
	}
	u.ID, err = res.LastInsertId()
	return u.ID, err
}

func (s *Store) GetUserRoles(ctx context.Context, userID int64) ([]string, error) {
	return db.QueryAll(ctx, s.d.ReadPool(), func(r db.Scanner) (string, error) {
		var role string
		return role, r.Scan(&role)
	}, `SELECT role FROM user_roles WHERE user_id = ? ORDER BY role`, userID)
}

func (s *Store) GetFeatureUserRules(ctx context.Context, userID int64) (map[app.Feature]bool, error) {
	rows, err := s.d.ReadPool().QueryContext(ctx, `SELECT feature, denied FROM feature_user_rules WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := map[app.Feature]bool{}
	for rows.Next() {
		var feat string
		var denied int
		if err := rows.Scan(&feat, &denied); err != nil {
			return nil, err
		}
		rules[app.Feature(feat)] = denied == 0
	}
	return rules, rows.Err()
}

func (s *Store) GetFeatureRoleRestrictions(ctx context.Context) (map[string]map[app.Feature]bool, error) {
	rows, err := s.d.ReadPool().QueryContext(ctx, `SELECT role, feature FROM feature_role_restrictions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[app.Feature]bool{}
	for rows.Next() {
		var role, feat string
		if err := rows.Scan(&role, &feat); err != nil {
			return nil, err
		}
		if out[role] == nil {
			out[role] = map[app.Feature]bool{}
		}
		out[role][app.Feature(feat)] = true
	}
	return out, rows.Err()
}

func getLatestEmailCode(ctx context.Context, q db.DBTX, purpose, emailNorm string) (*EmailCode, error) {
	return db.QueryOpt(ctx, q, func(r db.Scanner) (EmailCode, error) {
		var c EmailCode
		var created, expires string
		err := r.Scan(&c.ID, &c.Purpose, &c.EmailNorm, &c.CodeHash, &c.Attempts, &created, &expires)
		c.CreatedAt, c.ExpiresAt = db.MustTime(created), db.MustTime(expires)
		return c, err
	}, `SELECT id, purpose, email_norm, code_hash, attempts, created_at, expires_at FROM email_codes WHERE purpose = ? AND email_norm = ? ORDER BY id DESC LIMIT 1`, purpose, emailNorm)
}

func scanGameAccount(row db.Scanner) (*GameAccount, error) {
	var ga GameAccount
	var tank, damage, support sql.NullInt64
	var stamped, created, updated string
	err := row.Scan(&ga.ID, &ga.UserID, &ga.Battletag, &ga.BattletagNorm, &tank, &damage, &support, &stamped, &created, &updated, &ga.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ga.RankTank, ga.RankDamage, ga.RankSupport = db.NullInt(tank), db.NullInt(damage), db.NullInt(support)
	ga.RanksUpdatedAt, ga.CreatedAt, ga.UpdatedAt = db.MustTime(stamped), db.MustTime(created), db.MustTime(updated)
	return &ga, nil
}

func LoadGameAccounts(ctx context.Context, q db.DBTX, userIDs []int64) (map[int64][]GameAccount, error) {
	out := map[int64][]GameAccount{}
	ph, args := db.InClause(userIDs)
	if ph == "" {
		return out, nil
	}
	list, err := db.QueryAll(ctx, q, scanGameAccount, `SELECT `+gameAccountCols+` FROM game_accounts WHERE user_id IN (`+ph+`) ORDER BY id`, args...)
	for _, ga := range list {
		if ga != nil {
			out[ga.UserID] = append(out[ga.UserID], *ga)
		}
	}
	return out, err
}

func (s *Store) GetGameAccountsByUserID(ctx context.Context, userID int64) ([]GameAccount, error) {
	m, err := LoadGameAccounts(ctx, s.d.ReadPool(), []int64{userID})
	return m[userID], err
}

func scanContact(row db.Scanner) (*Contact, error) {
	var c Contact
	var created, updated string
	err := row.Scan(&c.ID, &c.UserID, &c.Type, &c.Value, &created, &updated, &c.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.CreatedAt, c.UpdatedAt = db.MustTime(created), db.MustTime(updated)
	return &c, nil
}

func (s *Store) GetContactsByUserID(ctx context.Context, userID int64) ([]Contact, error) {
	return db.QueryAll(ctx, s.d.ReadPool(), func(r db.Scanner) (Contact, error) {
		c, err := scanContact(r)
		if c == nil {
			return Contact{}, err
		}
		return *c, err
	}, `SELECT `+contactCols+` FROM contacts WHERE user_id = ? ORDER BY id ASC`, userID)
}

func scanEmailChange(row db.Scanner) (*EmailChange, error) {
	var ec EmailChange
	var created, expires string
	err := row.Scan(&ec.UserID, &ec.NewEmail, &ec.NewEmailNorm, &ec.CodeHash, &ec.Attempts, &created, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ec.CreatedAt, ec.ExpiresAt = db.MustTime(created), db.MustTime(expires)
	return &ec, nil
}

func (s *Store) UserUploadedFaceIDs(ctx context.Context, userID int64) (map[int64]struct{}, error) {
	ids, err := db.QueryAll(ctx, s.d.ReadPool(), func(r db.Scanner) (int64, error) {
		var id int64
		return id, r.Scan(&id)
	}, `SELECT DISTINCT image_id FROM avatar_submissions WHERE user_id = ? AND image_id IS NOT NULL`, userID)
	out := map[int64]struct{}{}
	for _, id := range ids {
		if id > 0 {
			out[id] = struct{}{}
		}
	}
	return out, err
}

func (s *Store) AvatarReviewCounts(ctx context.Context) (map[string]int, error) {
	out := map[string]int{"approved": 0, "taken_down": 0, "rejected": 0}
	rows, err := s.d.ReadPool().QueryContext(ctx, `SELECT status,COUNT(*) FROM avatar_submissions WHERE status IN ('approved','taken_down','rejected') GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var cnt int
		if err := rows.Scan(&st, &cnt); err != nil {
			return nil, err
		}
		out[st] = cnt
	}
	return out, rows.Err()
}

func (s *Store) ListAvatarSubmissions(ctx context.Context, status string, page, pageSize int) ([]AvatarSubmission, int, error) {
	page, pageSize = max(page, 1), min(max(pageSize, 1), 100)
	where, args := "", []any(nil)
	if status != "" {
		where, args = "WHERE s.status = ?", []any{status}
	}
	var total int
	if err := s.d.ReadPool().QueryRowContext(ctx, "SELECT COUNT(*) FROM avatar_submissions s "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := db.QueryAll(ctx, s.d.ReadPool(), func(r db.Scanner) (AvatarSubmission, error) {
		var sub AvatarSubmission
		var imgID sql.NullInt64
		var revStr sql.NullString
		var atStr string
		err := r.Scan(&sub.ID, &sub.UserID, &sub.UserNickname, &imgID, &sub.Status, &sub.HandlingNote, &revStr, &atStr, &sub.Note, &sub.Reason, &sub.ReviewedBy, &sub.ReviewerNickname, &sub.UserActive, &sub.IsCurrent, &sub.TurnedDown)
		sub.ImageID, sub.ReviewedAt, sub.CreatedAt = db.NullInt64(imgID), db.NullTime(revStr), db.MustTime(atStr)
		sub.ReasonDisplay = avatarReasonLabel(sub.Reason)
		return sub, err
	}, `SELECT s.id, s.user_id, COALESCE(u.nickname, ''), s.image_id, s.status, s.handling_note, s.reviewed_at, s.created_at, s.note, s.reason, s.reviewed_by, COALESCE(reviewer.nickname,''), u.is_active, COALESCE((s.image_id IS NOT NULL AND u.avatar_image_id=s.image_id),0),
		(SELECT COUNT(*) FROM avatar_submissions past WHERE past.user_id=s.user_id AND past.status IN ('rejected','taken_down'))
		FROM avatar_submissions s LEFT JOIN users u ON u.id = s.user_id LEFT JOIN users reviewer ON reviewer.id = s.reviewed_by `+where+` ORDER BY s.created_at DESC, s.id DESC LIMIT ? OFFSET ?`,
		append(args, pageSize, (page-1)*pageSize)...)
	return items, total, err
}
