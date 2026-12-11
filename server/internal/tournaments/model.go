package tournaments

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusFinished  = "finished"
	StatusCancelled = "cancelled"
	NotifyNoteMax   = 500
	ReminderGrace   = 10 * time.Minute
	tournamentCols  = `id, title, summary, description, cover_image_id, starts_at, registration_opens_at,
		registration_closes_at, sjtu_only, status, created_by, published_at, reminder_sent_at, moved_from,
		participant_contact, version, created_at, updated_at`
)

var (
	shanghai    = time.FixedZone("Asia/Shanghai", 8*3600)
	phaseLabels = map[string]string{"open": "报名中", "upcoming": "即将开始报名", "closed": "已截止", "finished": "已结束", "cancelled": "已取消"}
)

type ViewerBuilder func(ctx context.Context, userID int64) (*app.Viewer, error)
type CalendarAddressReader func(*app.Ctx) (url, webcal string, err error)

type ModerationSink interface {
	Submit(ctx context.Context, targetType string, targetID int64, field, text, url string, authorID int64) error
}

type Tournament struct {
	ID                   int64      `json:"id"`
	Title                string     `json:"title"`
	Summary              string     `json:"summary"`
	Description          string     `json:"description"`
	CoverImageID         *int64     `json:"cover_image_id"`
	DefaultCoverImageID  *int64     `json:"default_cover_image_id"`
	StartsAt             *time.Time `json:"starts_at"`
	RegistrationOpensAt  *time.Time `json:"registration_opens_at"`
	RegistrationClosesAt *time.Time `json:"registration_closes_at"`
	SjtuOnly             bool       `json:"sjtu_only"`
	Status               string     `json:"status"`
	CreatedBy            *int64     `json:"created_by,omitempty"`
	PublishedAt          *time.Time `json:"published_at,omitempty"`
	ReminderSentAt       *time.Time `json:"reminder_sent_at,omitempty"`
	MovedFrom            *time.Time `json:"moved_from,omitempty"`
	ParticipantContact   string     `json:"participant_contact,omitempty"`
	Version              int64      `json:"version"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

func (t *Tournament) Phase(now time.Time) string {
	if t.Status == StatusFinished || t.Status == StatusCancelled {
		return t.Status
	}
	if t.RegistrationOpensAt == nil || t.RegistrationClosesAt == nil || now.Before(*t.RegistrationOpensAt) {
		return "upcoming"
	}
	if !now.After(*t.RegistrationClosesAt) {
		return "open"
	}
	return "closed"
}

func (t *Tournament) RegistrationOpen(now time.Time) bool {
	return t.Status == StatusPublished && t.Phase(now) == "open"
}

func (t *Tournament) IsPublic() bool { return t.Status != StatusDraft }

type IndividualSignup struct {
	ID            int64     `json:"id"`
	TournamentID  int64     `json:"tournament_id"`
	UserID        int64     `json:"user_id"`
	GameAccountID *int64    `json:"game_account_id"`
	RoleTank      bool      `json:"role_tank"`
	RoleDamage    bool      `json:"role_damage"`
	RoleSupport   bool      `json:"role_support"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type SignupView struct {
	ID            int64     `json:"id"`
	GameAccountID *int64    `json:"game_account_id"`
	Roles         []string  `json:"roles"`
	CreatedAt     time.Time `json:"created_at"`
}

type Card struct {
	ID                   int64      `json:"id"`
	Title                string     `json:"title"`
	Summary              string     `json:"summary"`
	CoverImageID         *int64     `json:"cover_image_id"`
	DefaultCoverImageID  *int64     `json:"default_cover_image_id"`
	StartsAt             *time.Time `json:"starts_at"`
	RegistrationOpensAt  *time.Time `json:"registration_opens_at"`
	RegistrationClosesAt *time.Time `json:"registration_closes_at"`
	SjtuOnly             bool       `json:"sjtu_only"`
	Status               string     `json:"status"`
	Phase                string     `json:"phase"`
	SignupCount          int        `json:"signup_count"`
}

type Group struct {
	Phase       string `json:"phase"`
	Label       string `json:"label"`
	Tournaments []Card `json:"tournaments"`
}

type ViewerState struct {
	ParticipantContact string      `json:"participant_contact,omitempty"`
	RegistrationOpen   bool        `json:"registration_open"`
	MySignup           *SignupView `json:"my_signup"`
	IndividualProblems []string    `json:"individual_problems"`
	IsManager          bool        `json:"is_manager"`
}

type RelatedArticle struct {
	ID               int64      `json:"id"`
	Title            string     `json:"title"`
	Slug             string     `json:"slug"`
	URL              string     `json:"url"`
	FirstPublishedAt *time.Time `json:"first_published_at"`
}

type PoolEntry struct {
	AvatarImageID *int64   `json:"avatar_image_id"`
	SignupID      int64    `json:"signup_id"`
	UserID        int64    `json:"user_id"`
	Nickname      string   `json:"nickname"`
	Roles         []string `json:"roles"`
}

type PoolView struct {
	Total   int         `json:"total"`
	Tank    int         `json:"tank"`
	Damage  int         `json:"damage"`
	Support int         `json:"support"`
	Entries []PoolEntry `json:"entries"`
}

type Page struct {
	Tournament          *Tournament      `json:"tournament"`
	Phase               string           `json:"phase"`
	PhaseLabel          string           `json:"phase_label"`
	Pool                *PoolView        `json:"pool,omitempty"`
	Viewer              ViewerState      `json:"viewer"`
	Card                Card             `json:"card"`
	BodyHTML            string           `json:"body_html"`
	DefaultCoverImageID *int64           `json:"default_cover_image_id"`
	Articles            []RelatedArticle `json:"articles"`
}

type AdminRow struct {
	Card
	Missing            []string `json:"missing"`
	CanDelete          bool     `json:"can_delete"`
	EveryoneNotices    int      `json:"everyone_notices"`
	ParticipantNotices int      `json:"participant_notices"`
}

type AdminDetail struct {
	CreatorNickname   string      `json:"creator_nickname"`
	RegistrationCount int         `json:"registration_count"`
	Tournament        *Tournament `json:"tournament"`
	Missing           []string    `json:"missing"`
	HasEntries        bool        `json:"has_entries"`
	CanDelete         bool        `json:"can_delete"`
}

type Changes struct {
	Title                *string `json:"title,omitempty"`
	Summary              *string `json:"summary,omitempty"`
	Description          *string `json:"description,omitempty"`
	CoverImageID         *int64  `json:"cover_image_id,omitempty"`
	RemoveCover          *bool   `json:"remove_cover,omitempty"`
	StartsAt             *string `json:"starts_at,omitempty"`
	RegistrationOpensAt  *string `json:"registration_opens_at,omitempty"`
	RegistrationClosesAt *string `json:"registration_closes_at,omitempty"`
	SjtuOnly             *bool   `json:"sjtu_only,omitempty"`
	ParticipantContact   *string `json:"participant_contact,omitempty"`
}

type EditValues struct {
	Title                string     `json:"title"`
	Summary              string     `json:"summary"`
	Description          string     `json:"description"`
	CoverImageID         *int64     `json:"cover_image_id"`
	StartsAt             *time.Time `json:"starts_at"`
	RegistrationOpensAt  *time.Time `json:"registration_opens_at"`
	RegistrationClosesAt *time.Time `json:"registration_closes_at"`
	SjtuOnly             bool       `json:"sjtu_only"`
	ParticipantContact   string     `json:"participant_contact"`
}

type SaveResult struct {
	Version int64               `json:"version"`
	Saved   []string            `json:"saved"`
	Fields  map[string][]string `json:"fields,omitempty"`
	SavedAt time.Time           `json:"saved_at"`
	Values  EditValues          `json:"values"`
}

type BoardEntry struct {
	SignupID    int64    `json:"signup_id"`
	UserID      int64    `json:"user_id"`
	Nickname    string   `json:"nickname"`
	Battletag   string   `json:"battletag"`
	Roles       []string `json:"roles"`
	RankTank    *int     `json:"rank_tank"`
	RankDamage  *int     `json:"rank_damage"`
	RankSupport *int     `json:"rank_support"`
	IsActive    bool     `json:"is_active"`
	IsSJTU      bool     `json:"is_sjtu"`
}

type Board struct {
	Tournament *Card        `json:"tournament"`
	Entries    []BoardEntry `json:"entries"`
}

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
	TournamentID, GameAccountID int64
	Roles                       []string
}

func scanTournament(row db.Scanner) (*Tournament, error) {
	var t Tournament
	var cover, by sql.NullInt64
	var starts, opens, closes, published, reminded, moved sql.NullString
	var sjtu int
	var created, updated string
	if err := row.Scan(&t.ID, &t.Title, &t.Summary, &t.Description, &cover, &starts, &opens, &closes,
		&sjtu, &t.Status, &by, &published, &reminded, &moved, &t.ParticipantContact, &t.Version, &created, &updated); err != nil {
		return nil, err
	}
	t.CoverImageID, t.CreatedBy = db.NullInt64(cover), db.NullInt64(by)
	t.StartsAt, t.RegistrationOpensAt, t.RegistrationClosesAt = db.NullTime(starts), db.NullTime(opens), db.NullTime(closes)
	t.PublishedAt, t.ReminderSentAt, t.MovedFrom = db.NullTime(published), db.NullTime(reminded), db.NullTime(moved)
	t.SjtuOnly = sjtu == 1
	t.CreatedAt, t.UpdatedAt = db.MustTime(created), db.MustTime(updated)
	return &t, nil
}

func GetTournament(ctx context.Context, q db.DBTX, id int64) (*Tournament, error) {
	t, err := scanTournament(q.QueryRowContext(ctx, `SELECT `+tournamentCols+` FROM tournaments WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

func HomeCandidates(ctx context.Context, q db.DBTX) ([]*Tournament, error) {
	all, err := db.QueryAll(ctx, q, scanTournament, `SELECT `+tournamentCols+` FROM tournaments WHERE status IN ('published','finished')
		ORDER BY CASE status WHEN 'published' THEN 0 ELSE 1 END,
		CASE WHEN status='finished' THEN starts_at ELSE registration_opens_at END DESC,
		registration_opens_at DESC,CASE WHEN status='published' THEN id END DESC,id ASC`)
	if err != nil {
		return nil, err
	}
	out, finished := make([]*Tournament, 0, len(all)), false
	for _, t := range all {
		if t.Status == StatusFinished {
			if finished {
				continue
			}
			finished = true
		}
		out = append(out, t)
	}
	return out, nil
}
