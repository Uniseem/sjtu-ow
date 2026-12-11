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

	NotifyNoteMax = 500
	ReminderGrace = 10 * time.Minute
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
	switch t.Status {
	case StatusFinished:
		return "finished"
	case StatusCancelled:
		return "cancelled"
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

func nullTime(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	t, err := db.ParseUTC(ns.String)
	if err != nil {
		return nil
	}
	return &t
}

func parseTime(s string) time.Time { t, _ := db.ParseUTC(s); return t }

func timeArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return db.FormatUTC(*t)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func idArg(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

const tournamentCols = `id, title, summary, description, cover_image_id, starts_at, registration_opens_at,
	registration_closes_at, sjtu_only, status, created_by, published_at, reminder_sent_at, moved_from,
	participant_contact, version, created_at, updated_at`

func scanTournament(row interface{ Scan(...any) error }) (*Tournament, error) {
	var t Tournament
	var cover, by sql.NullInt64
	var starts, opens, closes, published, reminded, moved sql.NullString
	var sjtu int
	var created, updated string
	if err := row.Scan(&t.ID, &t.Title, &t.Summary, &t.Description, &cover, &starts, &opens, &closes,
		&sjtu, &t.Status, &by, &published, &reminded, &moved, &t.ParticipantContact, &t.Version, &created, &updated); err != nil {
		return nil, err
	}
	if cover.Valid {
		v := cover.Int64
		t.CoverImageID = &v
	}
	if by.Valid {
		v := by.Int64
		t.CreatedBy = &v
	}
	t.StartsAt, t.RegistrationOpensAt, t.RegistrationClosesAt = nullTime(starts), nullTime(opens), nullTime(closes)
	t.PublishedAt, t.ReminderSentAt, t.MovedFrom = nullTime(published), nullTime(reminded), nullTime(moved)
	t.SjtuOnly = sjtu == 1
	t.CreatedAt, t.UpdatedAt = parseTime(created), parseTime(updated)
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
	rows, err := q.QueryContext(ctx, `SELECT `+tournamentCols+` FROM tournaments WHERE status IN ('published','finished')
 ORDER BY CASE status WHEN 'published' THEN 0 ELSE 1 END,
 CASE WHEN status='finished' THEN starts_at ELSE registration_opens_at END DESC,
 registration_opens_at DESC,CASE WHEN status='published' THEN id END DESC,id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Tournament{}
	finished := false
	for rows.Next() {
		t, err := scanTournament(rows)
		if err != nil {
			return nil, err
		}
		if t.Status == StatusFinished {
			if finished {
				continue
			}
			finished = true
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
