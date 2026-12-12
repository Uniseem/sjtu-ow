package tournaments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/notify"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/crypto"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/markdown"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
)

const (
	StatusDraft, StatusPublished, StatusFinished, StatusCancelled = "draft", "published", "finished", "cancelled"
	NotifyNoteMax, AgendaMaxItems                                 = 500, 4
	CalendarSalt                                                  = "sjtu-ow.calendar"
	ReminderGrace                                                 = 10 * time.Minute
	tournamentCols                                                = `id,title,summary,description,cover_image_id,starts_at,registration_opens_at,registration_closes_at,sjtu_only,status,created_by,published_at,reminder_sent_at,moved_from,participant_contact,version,created_at,updated_at`
)

var (
	shanghai    = time.FixedZone("Asia/Shanghai", 8*3600)
	phaseLabels = map[string]string{"open": "报名中", "upcoming": "即将开始报名", "closed": "已截止", "finished": "已结束", "cancelled": "已取消"}
	eventLength = map[string]time.Duration{"活动": 3 * time.Hour, "赛事": 4 * time.Hour}
	icsEscape   = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`)
)

type (
	ViewerBuilder  func(ctx context.Context, userID int64) (*app.Viewer, error)
	ModerationSink interface {
		Submit(ctx context.Context, targetType string, targetID int64, field, text, url string, authorID int64) error
	}
	Module  struct{ svc *Service }
	Service struct {
		notifier            *notify.Service
		d                   *db.DB
		siteURL, signingKey string
		clock               clock.Clock
		mod                 ModerationSink
		viewers             ViewerBuilder
	}
	AgendaItem struct {
		Kind  string     `json:"kind"`
		Title string     `json:"title"`
		URL   string     `json:"url"`
		When  *time.Time `json:"when"`
		Note  string     `json:"note"`
	}
	AgendaOut struct {
		Items []AgendaItem `json:"items"`
	}
	TournamentBase struct {
		Title                string     `json:"title"`
		Summary              string     `json:"summary"`
		CoverImageID         *int64     `json:"cover_image_id"`
		StartsAt             *time.Time `json:"starts_at"`
		RegistrationOpensAt  *time.Time `json:"registration_opens_at"`
		RegistrationClosesAt *time.Time `json:"registration_closes_at"`
		SjtuOnly             bool       `json:"sjtu_only"`
	}
	Tournament struct {
		ID int64 `json:"id"`
		TournamentBase
		Description         string     `json:"description"`
		DefaultCoverImageID *int64     `json:"default_cover_image_id"`
		Status              string     `json:"status"`
		CreatedBy           *int64     `json:"created_by,omitempty"`
		PublishedAt         *time.Time `json:"published_at,omitempty"`
		ReminderSentAt      *time.Time `json:"reminder_sent_at,omitempty"`
		MovedFrom           *time.Time `json:"moved_from,omitempty"`
		ParticipantContact  string     `json:"participant_contact,omitempty"`
		Version             int64      `json:"version"`
		CreatedAt           time.Time  `json:"created_at"`
		UpdatedAt           time.Time  `json:"updated_at"`
	}
	IndividualSignup struct {
		ID, TournamentID, UserID          int64
		GameAccountID                     *int64
		RoleTank, RoleDamage, RoleSupport bool
		CreatedAt, UpdatedAt              time.Time
	}
	SignupView struct {
		ID            int64     `json:"id"`
		GameAccountID *int64    `json:"game_account_id"`
		Roles         []string  `json:"roles"`
		CreatedAt     time.Time `json:"created_at"`
	}
	Card struct {
		ID int64 `json:"id"`
		TournamentBase
		DefaultCoverImageID *int64 `json:"default_cover_image_id"`
		Status              string `json:"status"`
		Phase               string `json:"phase"`
		SignupCount         int    `json:"signup_count"`
	}
	Group struct {
		Phase       string `json:"phase"`
		Label       string `json:"label"`
		Tournaments []Card `json:"tournaments"`
	}
	ViewerState struct {
		ParticipantContact string      `json:"participant_contact,omitempty"`
		RegistrationOpen   bool        `json:"registration_open"`
		MySignup           *SignupView `json:"my_signup"`
		IndividualProblems []string    `json:"individual_problems"`
		IsManager          bool        `json:"is_manager"`
	}
	RelatedArticle struct {
		ID               int64      `json:"id"`
		Title            string     `json:"title"`
		Slug             string     `json:"slug"`
		URL              string     `json:"url"`
		FirstPublishedAt *time.Time `json:"first_published_at"`
	}
	PoolEntry struct {
		AvatarImageID *int64   `json:"avatar_image_id"`
		SignupID      int64    `json:"signup_id"`
		UserID        int64    `json:"user_id"`
		Nickname      string   `json:"nickname"`
		Roles         []string `json:"roles"`
	}
	PoolView struct {
		Total   int         `json:"total"`
		Tank    int         `json:"tank"`
		Damage  int         `json:"damage"`
		Support int         `json:"support"`
		Entries []PoolEntry `json:"entries"`
	}
	Page struct {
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
	AdminRow struct {
		Card
		Missing            []string `json:"missing"`
		CanDelete          bool     `json:"can_delete"`
		EveryoneNotices    int      `json:"everyone_notices"`
		ParticipantNotices int      `json:"participant_notices"`
	}
	AdminDetail struct {
		CreatorNickname   string      `json:"creator_nickname"`
		RegistrationCount int         `json:"registration_count"`
		Tournament        *Tournament `json:"tournament"`
		Missing           []string    `json:"missing"`
		HasEntries        bool        `json:"has_entries"`
		CanDelete         bool        `json:"can_delete"`
	}
	Changes struct {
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
	EditValues struct {
		TournamentBase
		Description        string `json:"description"`
		ParticipantContact string `json:"participant_contact"`
	}
	SaveResult = api.PatchOut[EditValues]
	RankScores struct {
		RankTank    *int `json:"rank_tank"`
		RankDamage  *int `json:"rank_damage"`
		RankSupport *int `json:"rank_support"`
	}
	BoardEntry struct {
		SignupID  int64    `json:"signup_id"`
		UserID    int64    `json:"user_id"`
		Nickname  string   `json:"nickname"`
		Battletag string   `json:"battletag"`
		Roles     []string `json:"roles"`
		RankScores
		IsActive bool `json:"is_active"`
		IsSJTU   bool `json:"is_sjtu"`
	}
	Board struct {
		Tournament *Card        `json:"tournament"`
		Entries    []BoardEntry `json:"entries"`
	}
	GameAccountChoice struct {
		ID        int64  `json:"id"`
		Battletag string `json:"battletag"`
		RankScores
	}
	IndividualForm struct {
		Tournament   *Tournament         `json:"tournament"`
		GameAccounts []GameAccountChoice `json:"game_accounts"`
		MySignup     *SignupView         `json:"my_signup"`
		Problems     []string            `json:"problems"`
		CanSubmit    bool                `json:"can_submit"`
		CanCancel    bool                `json:"can_cancel"`
	}
	CalendarAddress struct {
		URL    string `json:"url"`
		Webcal string `json:"webcal"`
	}
	PersonalIndividualSignup struct {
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
	SignupInput struct {
		TournamentID, GameAccountID int64
		Roles                       []string
	}
	GroupsOut struct {
		BannerImageID *int64  `json:"banner_image_id"`
		Groups        []Group `json:"groups"`
	}
	SignupIn struct {
		api.IDIn
		GameAccountID int64    `json:"game_account_id"`
		Roles         []string `json:"roles"`
	}
	SignupOut struct {
		Signup *SignupView `json:"signup"`
	}
	MineOut struct {
		IndividualSignups []PersonalIndividualSignup `json:"individual_signups"`
		Calendar          *CalendarAddress           `json:"calendar,omitempty"`
	}
	TournamentOut struct {
		Tournament *Tournament `json:"tournament"`
	}
	AdminListOut struct {
		Tournaments []AdminRow `json:"tournaments"`
	}
	ReasonIn struct {
		api.IDIn
		Reason string `json:"reason"`
	}
	EditorDefaults struct {
		Values EditValues `json:"values"`
	}
	PublishNoticeIn struct {
		api.IDIn
		Announce       bool   `json:"announce"`
		PreviewVersion string `json:"preview_version"`
	}
	PublishNoticeOut struct {
		Tournament *Tournament    `json:"tournament"`
		Notice     *notify.Result `json:"notice,omitempty"`
	}
)

func NewModule(svc *Service) *Module { return &Module{svc: svc} }
func NewService(d *db.DB, siteURL string) *Service {
	return &Service{d: d, siteURL: strings.TrimRight(siteURL, "/"), clock: clock.System{}}
}
func (s *Service) WithSigningKey(k string) *Service { s.signingKey = k; return s }
func (s *Service) WithClock(c clock.Clock) *Service { s.clock = c; return s }
func (s *Service) SetModeration(m ModerationSink)   { s.mod = m }
func (s *Service) SetViewerBuilder(b ViewerBuilder) { s.viewers = b }
func (s *Service) SetNotifier(n *notify.Service)    { s.notifier = n }
func (t *Tournament) RegistrationOpen(now time.Time) bool {
	return t.Status == StatusPublished && t.Phase(now) == "open"
}
func (t *Tournament) IsPublic() bool { return t.Status != StatusDraft }
func refuse(msg string) *api.Error   { return api.NewErr(http.StatusConflict, "refused", msg) }
func moment(t time.Time) string      { return t.In(shanghai).Format("2006-01-02 15:04") }
func (s *Service) tournamentURL(id int64) string {
	return fmt.Sprintf("%s/tournaments/%d/", s.siteURL, id)
}
func sameTime(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}
func requireManager(ctx *app.Ctx) (*app.Viewer, error) {
	return api.RequireCap(ctx, accounts.CapTournamentsManage)
}
func requireTournament(ctx context.Context, q db.DBTX, id int64) (*Tournament, error) {
	t, err := GetTournament(ctx, q, id)
	return api.Require(t, err, "活动不存在")
}
func (t *Tournament) Phase(now time.Time) string {
	if t.Status == StatusFinished || t.Status == StatusCancelled {
		return t.Status
	}
	if t.RegistrationOpensAt == nil || t.RegistrationClosesAt == nil || now.Before(*t.RegistrationOpensAt) {
		return "upcoming"
	}
	return api.If(!now.After(*t.RegistrationClosesAt), "open", "closed")
}
func scanTournament(row db.Scanner) (*Tournament, error) {
	var t Tournament
	var cover, by sql.NullInt64
	var starts, opens, closes, published, reminded, moved sql.NullString
	var sjtu int
	var created, updated string
	if err := row.Scan(&t.ID, &t.Title, &t.Summary, &t.Description, &cover, &starts, &opens, &closes, &sjtu, &t.Status, &by, &published, &reminded, &moved, &t.ParticipantContact, &t.Version, &created, &updated); err != nil {
		return nil, err
	}
	t.CoverImageID, t.CreatedBy, t.SjtuOnly = db.NullInt64(cover), db.NullInt64(by), sjtu == 1
	t.StartsAt, t.RegistrationOpensAt, t.RegistrationClosesAt = db.NullTime(starts), db.NullTime(opens), db.NullTime(closes)
	t.PublishedAt, t.ReminderSentAt, t.MovedFrom = db.NullTime(published), db.NullTime(reminded), db.NullTime(moved)
	t.CreatedAt, t.UpdatedAt = db.MustTime(created), db.MustTime(updated)
	return &t, nil
}
func GetTournament(ctx context.Context, q db.DBTX, id int64) (*Tournament, error) {
	t, err := scanTournament(q.QueryRowContext(ctx, "SELECT "+tournamentCols+" FROM tournaments WHERE id=?", id))
	return api.If(errors.Is(err, sql.ErrNoRows), nil, t), api.If(errors.Is(err, sql.ErrNoRows), nil, err)
}
func HomeCandidates(ctx context.Context, q db.DBTX) ([]*Tournament, error) {
	all, err := db.QueryAll(ctx, q, scanTournament, "SELECT "+tournamentCols+" FROM tournaments WHERE status IN ('published','finished') ORDER BY CASE status WHEN 'published' THEN 0 ELSE 1 END,CASE WHEN status='finished' THEN starts_at ELSE registration_opens_at END DESC,registration_opens_at DESC,CASE WHEN status='published' THEN id END DESC,id ASC")
	out, finished := make([]*Tournament, 0, len(all)), false
	for _, t := range all {
		if t.Status != StatusFinished || !finished {
			finished = finished || t.Status == StatusFinished
			out = append(out, t)
		}
	}
	return out, err
}
func (m *Module) Routes(r *api.Registry) {
	s, reg := m.svc, api.Feature(accounts.FeatureTournamentRegister)
	api.Get(r, "/api/tournaments", api.Public, func(ctx *app.Ctx, _ struct{}) (GroupsOut, error) {
		g, err := s.List(ctx.Context, ctx.Now().UTC())
		var banner *int64
		db.Assign(&err, &banner, func() (*int64, error) { return media.Banner(ctx.Context, s.d.ReadPool(), "tournaments") })
		return GroupsOut{Groups: g, BannerImageID: banner}, err
	})
	api.Get(r, "/api/tournaments/{id}", api.Public, func(ctx *app.Ctx, in api.IDIn) (*Page, error) { return s.Detail(ctx, int64(in.ID)) })
	api.Get(r, "/api/tournaments/{id}/signup", api.Member, func(ctx *app.Ctx, in api.IDIn) (*IndividualForm, error) {
		return s.GetIndividualForm(ctx, int64(in.ID))
	})
	api.Post(r, "/api/tournaments/{id}/signup", reg, func(ctx *app.Ctx, in SignupIn) (SignupOut, error) {
		sv, err := s.SignUpIndividual(ctx, SignupInput{TournamentID: int64(in.ID), GameAccountID: in.GameAccountID, Roles: in.Roles})
		return SignupOut{Signup: sv}, err
	}, api.NoLimit("每人每项活动一条，更新同一条"))
	api.Delete(r, "/api/tournaments/{id}/signup", api.Member, func(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) {
		return api.OK(s.CancelIndividual(ctx, int64(in.ID)))
	}, api.NoLimit("只能取消自己的"))
	api.Get(r, "/api/me/registrations", api.Member, func(ctx *app.Ctx, _ struct{}) (*MineOut, error) { return s.PersonalRegistrations(ctx) })
	api.Get(r, "/api/me/agenda", api.Member, func(ctx *app.Ctx, _ struct{}) (AgendaOut, error) {
		items, err := s.MineAgenda(ctx)
		return AgendaOut{Items: items}, err
	})
	api.Get(r, "/api/me/calendar", api.Member, func(ctx *app.Ctx, _ struct{}) (*CalendarAddress, error) { return s.MyCalendarAddress(ctx) })
	api.Post(r, "/api/me/calendar/renew", api.Member, func(ctx *app.Ctx, _ struct{}) (*CalendarAddress, error) { return s.RenewCalendar(ctx) }, api.NoLimit("换一个地址，只改自己一个数"))
	api.Raw(r, http.MethodGet, "/calendar/{file}", []api.LimitDecl{api.RLCalendarFeed}, s.ServeCalendar)
	cap, list, board, nl := api.Cap(accounts.CapTournamentsManage), api.Nav("tournaments", "list"), api.Nav("tournaments", "board"), api.NoLimit("后台，有能力的门")
	wrap := func(fn func(*app.Ctx, int64) (*Tournament, error)) func(*app.Ctx, api.IDIn) (TournamentOut, error) {
		return func(ctx *app.Ctx, in api.IDIn) (TournamentOut, error) {
			t, err := fn(ctx, int64(in.ID))
			return TournamentOut{Tournament: t}, err
		}
	}
	api.Get(r, "/api/admin/tournaments", cap, func(ctx *app.Ctx, _ struct{}) (AdminListOut, error) {
		rows, err := s.AdminList(ctx)
		return AdminListOut{Tournaments: rows}, err
	}, list)
	api.Get(r, "/api/admin/tournaments/editor-defaults", cap, func(ctx *app.Ctx, _ struct{}) (*EditorDefaults, error) {
		_, err := requireManager(ctx)
		return &EditorDefaults{Values: EditValues{}}, err
	}, list)
	api.Post(r, "/api/admin/tournaments", cap, func(ctx *app.Ctx, _ struct{}) (TournamentOut, error) {
		t, err := s.CreateTournament(ctx)
		return TournamentOut{Tournament: t}, err
	}, list, nl)
	api.Get(r, "/api/admin/tournaments/{id}", cap, func(ctx *app.Ctx, in api.IDIn) (*AdminDetail, error) { return s.AdminGet(ctx, int64(in.ID)) }, list)
	api.Get(r, "/api/admin/tournaments/{id}/copy-preview", cap, func(ctx *app.Ctx, in api.IDIn) (*AdminDetail, error) { return s.CopyPreview(ctx, int64(in.ID)) }, list)
	api.Patch(r, "/api/admin/tournaments/{id}", cap, func(ctx *app.Ctx, in api.PatchFor[Changes]) (*SaveResult, error) {
		return s.UpdateTournament(ctx, int64(in.ID), in.BaseVersion, in.Changes)
	}, list, api.NoLimit("后台自动保存"))
	api.Delete(r, "/api/admin/tournaments/{id}", cap, func(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) {
		return api.OK(s.DeleteTournament(ctx, int64(in.ID)))
	}, list, nl)
	api.Post(r, "/api/admin/tournaments/{id}/publish", cap, wrap(s.Publish), list, nl)
	api.Get(r, "/api/admin/tournaments/{id}/publish-preview", cap, s.publishPreview, list)
	api.Post(r, "/api/admin/tournaments/{id}/publish-confirm", cap, s.publishNotice, list, api.NoLimit("确认发布与通知在同一事务"))
	api.Post(r, "/api/admin/tournaments/{id}/finish", cap, wrap(s.Finish), list, nl)
	api.Post(r, "/api/admin/tournaments/{id}/cancel", cap, func(ctx *app.Ctx, in ReasonIn) (TournamentOut, error) {
		t, err := s.Cancel(ctx, int64(in.ID), in.Reason)
		return TournamentOut{Tournament: t}, err
	}, list, nl)
	api.Post(r, "/api/admin/tournaments/{id}/copy", cap, wrap(s.Copy), list, nl)
	api.Get(r, "/api/admin/tournaments/{id}/board", cap, func(ctx *app.Ctx, in api.IDIn) (*Board, error) { return s.GetBoard(ctx, int64(in.ID)) }, board)
}
func (s *Service) submitModeration(ctx context.Context, t *Tournament, authorID int64) {
	if s.mod != nil && t != nil && t.Description != "" {
		if err := s.mod.Submit(ctx, "tournament_description", t.ID, "description", t.Description, fmt.Sprintf("/tournaments/%d/", t.ID), authorID); err != nil {
			slog.Warn("活动说明送审失败", "id", t.ID, "err", err.Error())
		}
	}
}
func Missing(t *Tournament) []string {
	gaps := []string{}
	for _, g := range []struct {
		bad  bool
		name string
	}{{strings.TrimSpace(t.Title) == "", "标题"}, {t.RegistrationOpensAt == nil, "报名开始时间"}, {t.RegistrationClosesAt == nil, "报名截止时间"}, {t.RegistrationOpensAt != nil && t.RegistrationClosesAt != nil && !t.RegistrationOpensAt.Before(*t.RegistrationClosesAt), "晚于报名开始的报名截止时间"}} {
		if g.bad {
			gaps = append(gaps, g.name)
		}
	}
	return gaps
}
func missingProblem(t *Tournament) string {
	if gaps := Missing(t); len(gaps) > 0 {
		return "还没填好：" + strings.Join(gaps, "、") + "。填好再发布。"
	}
	return ""
}
func editValues(t *Tournament) EditValues {
	return EditValues{TournamentBase: t.TournamentBase, Description: t.Description, ParticipantContact: t.ParticipantContact}
}
func parseWhen(raw string) (*time.Time, bool) {
	if raw = strings.TrimSpace(raw); raw == "" {
		return nil, true
	}
	t, err := time.Parse(time.RFC3339, raw)
	u := t.UTC()
	return api.If(err == nil, &u, nil), err == nil
}
func (s *Service) CreateTournament(ctx *app.Ctx) (*Tournament, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	now := db.FormatUTC(ctx.Now().UTC())
	var out *Tournament
	return out, s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		id, err := db.InsertID(c, tx, "INSERT INTO tournaments (created_by,version,created_at,updated_at) VALUES (?,1,?,?)", v.ID, now, now)
		db.Assign(&err, &out, func() (*Tournament, error) { return GetTournament(c, tx, id) })
		return err
	})
}
func (s *Service) UpdateTournament(ctx *app.Ctx, id, baseVersion int64, ch Changes) (*SaveResult, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	res := &SaveResult{Fields: map[string][]string{}, SavedAt: now}
	var after *Tournament
	var descChanged bool
	err = s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		t, err := requireTournament(c, tx, id)
		if err != nil || baseVersion != t.Version {
			return api.ErrOr(err, api.Stale(api.Current[EditValues]{Version: t.Version, Values: editValues(t)}))
		}
		var sets []string
		var args []any
		set := func(col string, val any) { sets, args = append(sets, col+"=?"), append(args, val) }
		bad := func(field, msg string) { res.Fields[field] = append(res.Fields[field], msg) }
		for _, sf := range []struct {
			p             *string
			cur, col, msg string
			limit         int
		}{{ch.Title, t.Title, "title", "标题最多 100 字。", 100}, {ch.Summary, t.Summary, "summary", "简介最多 300 字。", 300}, {ch.ParticipantContact, t.ParticipantContact, "participant_contact", "选手联系方式最多 100 字。", 100}} {
			if sf.p != nil {
				if x := strings.TrimSpace(*sf.p); utf8.RuneCountInString(x) > sf.limit {
					bad(sf.col, sf.msg)
				} else if x != sf.cur {
					set(sf.col, x)
				}
			}
		}
		if ch.Description != nil && *ch.Description != t.Description {
			_, plain, _, _, _, _ := markdown.Facts(*ch.Description, s.siteURL, nil)
			set("description", *ch.Description)
			set("description_plain", plain)
			descChanged = true
		}
		if ch.SjtuOnly != nil && *ch.SjtuOnly != t.SjtuOnly {
			set("sjtu_only", db.BoolInt(*ch.SjtuOnly))
		}
		if ch.RemoveCover != nil && *ch.RemoveCover && t.CoverImageID != nil {
			set("cover_image_id", nil)
		} else if ch.CoverImageID != nil && (t.CoverImageID == nil || *t.CoverImageID != *ch.CoverImageID) {
			if n, err := db.Count(c, tx, "SELECT COUNT(*) FROM images WHERE id=?", *ch.CoverImageID); err != nil {
				return err
			} else if n == 0 {
				bad("cover_image_id", "封面图片不存在。")
			} else {
				set("cover_image_id", *ch.CoverImageID)
			}
		}
		newStarts, startsChanged := t.StartsAt, false
		if ch.StartsAt != nil {
			if p, ok := parseWhen(*ch.StartsAt); !ok {
				bad("starts_at", "时间格式不对。")
			} else if !sameTime(p, t.StartsAt) {
				set("starts_at", db.TimeArg(p))
				newStarts, startsChanged = p, true
			}
		}
		if ch.RegistrationOpensAt != nil || ch.RegistrationClosesAt != nil {
			opens, closes, okAll := t.RegistrationOpensAt, t.RegistrationClosesAt, true
			for _, tf := range []struct {
				raw *string
				dst **time.Time
				col string
			}{{ch.RegistrationOpensAt, &opens, "registration_opens_at"}, {ch.RegistrationClosesAt, &closes, "registration_closes_at"}} {
				if tf.raw != nil {
					if p, ok := parseWhen(*tf.raw); !ok {
						bad(tf.col, "时间格式不对。")
						okAll = false
					} else {
						*tf.dst = p
					}
				}
			}
			if okAll && opens != nil && closes != nil && !opens.Before(*closes) {
				bad("registration_closes_at", "报名截止时间要晚于报名开始时间。")
				okAll = false
			}
			if okAll && ch.RegistrationOpensAt != nil && !sameTime(opens, t.RegistrationOpensAt) {
				set("registration_opens_at", db.TimeArg(opens))
			}
			if okAll && ch.RegistrationClosesAt != nil && !sameTime(closes, t.RegistrationClosesAt) {
				set("registration_closes_at", db.TimeArg(closes))
			}
		}
		if startsChanged && t.Status == StatusPublished && t.StartsAt != nil && newStarts != nil && newStarts.After(now) {
			told := api.If(t.MovedFrom != nil, t.MovedFrom, t.StartsAt)
			sets, args = append(sets, "reminder_sent_at=NULL", "moved_from=?"), append(args, api.If[any](!told.Equal(*newStarts), db.FormatUTC(*told), nil))
		}
		res.Version = t.Version
		if len(sets) > 0 {
			sets, args = append(sets, "version=version+1", "updated_at=?"), append(args, db.FormatUTC(now), id)
			if _, err := tx.ExecContext(c, "UPDATE tournaments SET "+strings.Join(sets, ",")+" WHERE id=?", args...); err != nil {
				return err
			}
			res.Version++
		}
		if after, err = GetTournament(c, tx, id); err != nil {
			return err
		}
		blocked := map[string]bool{}
		for name, msgs := range res.Fields {
			blocked[name] = len(msgs) > 0
		}
		if blocked["registration_opens_at"] || blocked["registration_closes_at"] {
			blocked["registration_opens_at"], blocked["registration_closes_at"] = true, true
		}
		res.Saved = []string{}
		for _, item := range []struct {
			name string
			ok   bool
		}{{"title", ch.Title != nil}, {"summary", ch.Summary != nil}, {"description", ch.Description != nil}, {"cover_image_id", ch.CoverImageID != nil}, {"remove_cover", ch.RemoveCover != nil}, {"starts_at", ch.StartsAt != nil}, {"registration_opens_at", ch.RegistrationOpensAt != nil}, {"registration_closes_at", ch.RegistrationClosesAt != nil}, {"sjtu_only", ch.SjtuOnly != nil}, {"participant_contact", ch.ParticipantContact != nil}} {
			if item.ok && !blocked[item.name] {
				res.Saved = append(res.Saved, item.name)
			}
		}
		res.Values = editValues(after)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(res.Fields) == 0 {
		res.Fields = nil
	}
	if descChanged {
		s.submitModeration(ctx.Context, after, v.ID)
	}
	return res, nil
}
func (s *Service) transition(ctx *app.Ctx, id int64, fn func(t *Tournament, now time.Time, tx *db.Tx, txCtx context.Context) (string, error)) (*Tournament, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	var out *Tournament
	err = s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		t, err := requireTournament(c, tx, id)
		var status string
		db.Assign(&err, &status, func() (string, error) { return fn(t, now, tx, c) })
		if err == nil && status != "" {
			ts := db.FormatUTC(now)
			_, err = tx.ExecContext(c, "UPDATE tournaments SET status=?,published_at=CASE WHEN ?='published' AND published_at IS NULL THEN ? ELSE published_at END,version=version+1,updated_at=? WHERE id=?", status, status, ts, ts, id)
		}
		db.Assign(&err, &out, func() (*Tournament, error) { return GetTournament(c, tx, id) })
		return err
	})
	if err == nil {
		s.submitModeration(ctx.Context, out, v.ID)
	}
	return out, err
}
func (s *Service) publishPreview(ctx *app.Ctx, in api.IDIn) (*notify.NoticePreview, error) {
	detail, err := s.AdminGet(ctx, int64(in.ID))
	if err != nil || s.notifier == nil {
		return nil, api.ErrOr(err, api.NewErr(503, "unavailable", "暂时无法预览通知。"))
	}
	preview, err := s.notifier.PreviewAfterPublish(ctx, notify.KindTournament, int64(in.ID))
	if err == nil {
		if detail.Tournament.Status != StatusDraft {
			preview.Problem = "只有草稿可以在这里发布。"
		}
		if p := missingProblem(detail.Tournament); p != "" {
			preview.Problem = p
		}
	}
	return preview, err
}
func (s *Service) publishNotice(ctx *app.Ctx, in PublishNoticeIn) (*PublishNoticeOut, error) {
	if !in.Announce {
		item, err := s.Publish(ctx, int64(in.ID))
		return &PublishNoticeOut{Tournament: item}, err
	}
	if s.notifier == nil {
		return nil, api.NewErr(503, "unavailable", "暂时无法发送通知。")
	}
	var notice *notify.Result
	item, err := s.transition(ctx, int64(in.ID), func(t *Tournament, _ time.Time, tx *db.Tx, txCtx context.Context) (string, error) {
		if p := api.If(t.Status != StatusDraft, "只有草稿可以在这里发布。", missingProblem(t)); p != "" {
			return "", refuse(p)
		}
		var err error
		notice, err = s.notifier.SendAfterPublish(ctx, txCtx, tx, notify.KindTournament, t.ID, in.PreviewVersion)
		return StatusPublished, err
	})
	return &PublishNoticeOut{Tournament: item, Notice: notice}, err
}
func (s *Service) Publish(ctx *app.Ctx, id int64) (*Tournament, error) {
	return s.transition(ctx, id, func(t *Tournament, _ time.Time, _ *db.Tx, _ context.Context) (string, error) {
		if p := api.If(t.Status == StatusCancelled, "已取消的活动不能再发布。", missingProblem(t)); p != "" {
			return "", refuse(p)
		}
		return StatusPublished, nil
	})
}
func (s *Service) Finish(ctx *app.Ctx, id int64) (*Tournament, error) {
	return s.transition(ctx, id, func(t *Tournament, _ time.Time, _ *db.Tx, _ context.Context) (string, error) {
		return StatusFinished, api.If[error](t.Status != StatusPublished, refuse("只有已发布的活动可以标记为已结束。"), nil)
	})
}
func (s *Service) Cancel(ctx *app.Ctx, id int64, reason string) (*Tournament, error) {
	if reason = strings.TrimSpace(reason); utf8.RuneCountInString(reason) > NotifyNoteMax {
		return nil, api.FieldErr("reason", fmt.Sprintf("说明最多 %d 字。", NotifyNoteMax))
	}
	return s.transition(ctx, id, func(t *Tournament, now time.Time, tx *db.Tx, txCtx context.Context) (string, error) {
		if t.Status == StatusCancelled || (t.Status == StatusDraft && len(Missing(t)) > 0) {
			return "", refuse(api.If(t.Status == StatusCancelled, "活动已经取消了。", "还没填好的草稿不用取消，直接删除。"))
		}
		to, err := s.participants(txCtx, tx, id)
		if err != nil || len(to) == 0 {
			return StatusCancelled, err
		}
		var batch *app.LetterBatch
		if ctx != nil {
			batch = ctx.Letters
		}
		_, err = mail.Send(txCtx, tx, batch, s.siteURL, mail.Letter{Subject: "活动已取消：" + t.Title, Lead: fmt.Sprintf("「%s」已经取消，你的报名不再有效。", t.Title), Facts: api.If(reason != "", [][2]string{{"说明", reason}}, nil), Paragraphs: []string{"给你带来不便，抱歉。之后有新的活动会在网站上公布。"}, Action: []string{"查看活动页面", s.tournamentURL(t.ID)}, Reason: fmt.Sprintf("你收到这封邮件，是因为你报名了「%s」。", t.Title)}, to, now)
		return StatusCancelled, err
	})
}
func (s *Service) DeleteTournament(ctx *app.Ctx, id int64) error {
	if _, err := requireManager(ctx); err != nil {
		return err
	}
	return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		t, err := requireTournament(c, tx, id)
		if err != nil || t.PublishedAt != nil || t.Status != StatusDraft {
			return api.ErrOr(err, refuse("发布过的活动只能取消，不能删除。"))
		}
		return db.Exec(c, tx, "DELETE FROM tournaments WHERE id=?", id)
	})
}
func shiftTournamentTimes(t *Tournament, now time.Time) (*time.Time, *time.Time, *time.Time) {
	const week = 7 * 24 * time.Hour
	var earliest *time.Time
	for _, x := range []*time.Time{t.StartsAt, t.RegistrationOpensAt, t.RegistrationClosesAt} {
		if x != nil && (earliest == nil || x.Before(*earliest)) {
			earliest = x
		}
	}
	shift := week
	if earliest != nil && !earliest.Add(week).After(now) {
		shift = (now.Sub(*earliest)/week + 1) * week
	}
	move := func(v *time.Time) *time.Time {
		if v == nil {
			return nil
		}
		m := v.Add(shift)
		return &m
	}
	return move(t.StartsAt), move(t.RegistrationOpensAt), move(t.RegistrationClosesAt)
}
func (s *Service) Copy(ctx *app.Ctx, id int64) (*Tournament, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	var out *Tournament
	return out, s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		t, err := requireTournament(c, tx, id)
		if err != nil {
			return err
		}
		st, op, cl := shiftTournamentTimes(t, now)
		ts := db.FormatUTC(now)
		nid, err := db.InsertID(c, tx, "INSERT INTO tournaments (title,summary,description,cover_image_id,starts_at,registration_opens_at,registration_closes_at,sjtu_only,participant_contact,created_by,version,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,1,?,?)",
			t.Title, t.Summary, t.Description, db.IDArg(t.CoverImageID), db.TimeArg(st), db.TimeArg(op), db.TimeArg(cl), db.BoolInt(t.SjtuOnly), t.ParticipantContact, v.ID, ts, ts)
		db.Assign(&err, &out, func() (*Tournament, error) { return GetTournament(c, tx, nid) })
		return err
	})
}
func (s *Service) CopyPreview(ctx *app.Ctx, id int64) (*AdminDetail, error) {
	detail, err := s.AdminGet(ctx, id)
	if err != nil {
		return nil, err
	}
	cp := *detail.Tournament
	cp.StartsAt, cp.RegistrationOpensAt, cp.RegistrationClosesAt = shiftTournamentTimes(&cp, ctx.Now().UTC())
	cp.Status, cp.PublishedAt, cp.ReminderSentAt, cp.MovedFrom, cp.Version, cp.CreatedBy = StatusDraft, nil, nil, nil, 0, nil
	detail.Tournament, detail.Missing, detail.CreatorNickname, detail.RegistrationCount, detail.HasEntries, detail.CanDelete = &cp, Missing(&cp), "", 0, false, false
	return detail, nil
}
func cardOf(t *Tournament, now time.Time, signups int) Card {
	return Card{ID: t.ID, TournamentBase: t.TournamentBase, DefaultCoverImageID: t.DefaultCoverImageID, Status: t.Status, Phase: t.Phase(now), SignupCount: signups}
}
func (s *Service) loadTournaments(ctx context.Context, q db.DBTX, where string, args ...any) ([]*Tournament, error) {
	return db.QueryAll(ctx, q, scanTournament, "SELECT "+tournamentCols+" FROM tournaments "+where, args...)
}
func signupCounts(ctx context.Context, q db.DBTX) (map[int64]int, error) {
	out := map[int64]int{}
	_, err := db.QueryAll(ctx, q, func(r db.Scanner) (n int, err error) {
		var id int64
		err = r.Scan(&id, &n)
		out[id] = n
		return n, err
	}, "SELECT tournament_id,COUNT(*) FROM individual_signups GROUP BY tournament_id")
	return out, err
}
func (s *Service) List(ctx context.Context, now time.Time) ([]Group, error) {
	return db.Cached(s.d, fmt.Sprintf("tournaments:list:%d", now.Unix()/2), func() ([]Group, error) {
		rd, ts, counts, covers := s.d.ReadPool(), []*Tournament(nil), map[int64]int(nil), []media.PoolImage(nil)
		if err := db.Parallel(
			func() (e error) {
				ts, e = s.loadTournaments(ctx, rd, "WHERE status IN ('published','finished') ORDER BY registration_opens_at DESC,id DESC")
				return
			},
			func() (e error) { counts, e = signupCounts(ctx, rd); return },
			func() (e error) { covers, e = media.LoadPool(ctx, rd, "default_cover"); return },
		); err != nil {
			return nil, err
		}
		groups := map[string][]*Tournament{}
		for _, t := range ts {
			t.DefaultCoverImageID = media.PickCover(covers, t.ID, 13)
			groups[t.Phase(now)] = append(groups[t.Phase(now)], t)
		}
		sortKey := func(t *Tournament) time.Time { return *api.If(t.StartsAt != nil, t.StartsAt, &t.CreatedAt) }
		less := map[string]func(a, b *Tournament) bool{
			"open":     func(a, b *Tournament) bool { return a.RegistrationClosesAt.Before(*b.RegistrationClosesAt) },
			"upcoming": func(a, b *Tournament) bool { return a.RegistrationOpensAt.Before(*b.RegistrationOpensAt) },
			"closed":   func(a, b *Tournament) bool { return a.RegistrationClosesAt.After(*b.RegistrationClosesAt) },
			"finished": func(a, b *Tournament) bool { return sortKey(a).After(sortKey(b)) },
		}
		out := make([]Group, 0, 4)
		for _, p := range []string{"open", "upcoming", "closed", "finished"} {
			list := groups[p]
			sort.SliceStable(list, func(i, j int) bool { return less[p](list[i], list[j]) })
			g := Group{Phase: p, Label: phaseLabels[p], Tournaments: make([]Card, 0, len(list))}
			for _, t := range list {
				g.Tournaments = append(g.Tournaments, cardOf(t, now, counts[t.ID]))
			}
			out = append(out, g)
		}
		return out, nil
	})
}
func (s *Service) Detail(ctx *app.Ctx, id int64) (*Page, error) {
	rd := s.d.ReadPool()
	t, err := GetTournament(ctx.Context, rd, id)
	v := ctx.Viewer
	loggedIn := v != nil && !v.Disabled && v.ID > 0
	manager := loggedIn && v.HasCap(accounts.CapTournamentsManage)
	if err != nil || t == nil || (!t.IsPublic() && !manager) {
		return nil, api.ErrOr(err, api.NotFound("活动不存在"))
	}
	now := ctx.Now().UTC()
	page := &Page{Tournament: t, Phase: t.Phase(now), PhaseLabel: phaseLabels[t.Phase(now)], Articles: []RelatedArticle{}, Viewer: ViewerState{RegistrationOpen: t.RegistrationOpen(now), IsManager: manager, IndividualProblems: []string{}}}
	showContact := manager
	if loggedIn {
		sg, err := getSignup(ctx.Context, rd, id, v.ID)
		if err != nil {
			return nil, err
		}
		if sg != nil {
			page.Viewer.MySignup, page.Viewer.ParticipantContact, showContact = viewOf(sg), t.ParticipantContact, true
		} else if probs, err := s.individualProblems(ctx.Context, rd, t, v.ID, now); err != nil {
			return nil, err
		} else if probs != nil {
			page.Viewer.IndividualProblems = probs
		}
	}
	if !showContact {
		t.ParticipantContact = ""
	}
	var covers []media.PoolImage
	db.Assign(&err, &page.Pool, func() (*PoolView, error) { return s.pool(ctx.Context, rd, id) })
	db.Run(&err, func() (e error) { page.BodyHTML, _, e = markdown.Render(t.Description, s.siteURL, nil); return })
	db.Assign(&err, &covers, func() ([]media.PoolImage, error) { return media.LoadPool(ctx.Context, rd, "default_cover") })
	if err != nil {
		return nil, err
	}
	cover := media.PickCover(covers, t.ID, 13)
	t.DefaultCoverImageID, page.DefaultCoverImageID, page.Card = cover, cover, cardOf(t, now, page.Pool.Total)
	page.Articles, err = db.QueryAll(ctx.Context, rd, func(r db.Scanner) (item RelatedArticle, err error) {
		var pub sql.NullString
		err = r.Scan(&item.ID, &item.Title, &item.Slug, &pub)
		item.FirstPublishedAt, item.URL = db.NullTime(pub), "/news/"+url.PathEscape(item.Slug)+"/"
		return item, err
	}, "SELECT p.id,p.title,p.slug,p.first_published_at FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.live=1 AND p.search_public=1 AND a.related_tournament_id=? ORDER BY p.first_published_at DESC,p.id DESC", id)
	return page, err
}
func (s *Service) AdminList(ctx *app.Ctx) ([]AdminRow, error) {
	_, err := requireManager(ctx)
	rd, ts, counts, notices := s.d.ReadPool(), []*Tournament(nil), map[int64]int(nil), map[int64]map[string]int(nil)
	db.Assign(&err, &ts, func() ([]*Tournament, error) {
		return s.loadTournaments(ctx.Context, rd, "ORDER BY registration_opens_at IS NULL DESC,registration_opens_at DESC,id DESC")
	})
	db.Assign(&err, &counts, func() (map[int64]int, error) { return signupCounts(ctx.Context, rd) })
	db.Assign(&err, &notices, func() (map[int64]map[string]int, error) {
		return notify.HistoryCounts(ctx.Context, rd, notify.KindTournament)
	})
	now, out := ctx.Now().UTC(), make([]AdminRow, 0, len(ts))
	for _, t := range ts {
		out = append(out, AdminRow{Card: cardOf(t, now, counts[t.ID]), Missing: Missing(t), CanDelete: t.Status == StatusDraft && t.PublishedAt == nil, EveryoneNotices: notices[t.ID][notify.Everyone], ParticipantNotices: notices[t.ID][notify.Participants]})
	}
	return out, err
}
func (s *Service) AdminGet(ctx *app.Ctx, id int64) (*AdminDetail, error) {
	_, err := requireManager(ctx)
	rd := s.d.ReadPool()
	var t *Tournament
	db.Assign(&err, &t, func() (*Tournament, error) { return requireTournament(ctx.Context, rd, id) })
	if err != nil {
		return nil, err
	}
	d := &AdminDetail{Tournament: t, Missing: Missing(t), CanDelete: t.PublishedAt == nil && t.Status == StatusDraft}
	d.RegistrationCount, err = db.Count(ctx.Context, rd, "SELECT COUNT(*) FROM individual_signups WHERE tournament_id=?", id)
	d.HasEntries = d.RegistrationCount > 0
	if t.CreatedBy != nil {
		_ = rd.QueryRowContext(ctx.Context, "SELECT nickname FROM users WHERE id=?", *t.CreatedBy).Scan(&d.CreatorNickname)
	}
	return d, err
}
func (s *Service) GetBoard(ctx *app.Ctx, tournamentID int64) (*Board, error) {
	_, err := requireManager(ctx)
	rd := s.d.ReadPool()
	var t *Tournament
	var entries []BoardEntry
	db.Assign(&err, &t, func() (*Tournament, error) { return requireTournament(ctx.Context, rd, tournamentID) })
	db.Assign(&err, &entries, func() ([]BoardEntry, error) {
		return db.QueryAll(ctx.Context, rd, func(r db.Scanner) (e BoardEntry, err error) {
			var tank, damage, support, active, sjtu int
			var rt, rd2, rs sql.NullInt64
			err = r.Scan(&e.SignupID, &e.UserID, &e.Nickname, &e.Battletag, &tank, &damage, &support, &rt, &rd2, &rs, &active, &sjtu)
			e.Roles, e.IsActive, e.IsSJTU = rolesOf(tank == 1, damage == 1, support == 1), active == 1, sjtu == 1
			e.RankTank, e.RankDamage, e.RankSupport = db.NullInt(rt), db.NullInt(rd2), db.NullInt(rs)
			return e, err
		}, "SELECT g.id,g.user_id,u.nickname,COALESCE(a.battletag,''),g.role_tank,g.role_damage,g.role_support,a.rank_tank,a.rank_damage,a.rank_support,u.is_active,u.is_sjtu FROM individual_signups g JOIN users u ON u.id=g.user_id LEFT JOIN game_accounts a ON a.id=g.game_account_id WHERE g.tournament_id=? ORDER BY g.created_at,g.id", tournamentID)
	})
	if err != nil {
		return nil, err
	}
	c := cardOf(t, ctx.Now().UTC(), len(entries))
	return &Board{Tournament: &c, Entries: entries}, nil
}
func rolesOf(tank, damage, support bool) []string {
	out := []string{}
	for _, r := range []struct {
		on   bool
		name string
	}{{tank, "tank"}, {damage, "damage"}, {support, "support"}} {
		if r.on {
			out = append(out, r.name)
		}
	}
	return out
}
func getSignup(ctx context.Context, q db.DBTX, tournamentID, userID int64) (*IndividualSignup, error) {
	return db.QueryOpt(ctx, q, func(r db.Scanner) (s IndividualSignup, err error) {
		var ga sql.NullInt64
		var tank, damage, support int
		var created, updated string
		err = r.Scan(&s.ID, &s.TournamentID, &s.UserID, &ga, &tank, &damage, &support, &created, &updated)
		s.GameAccountID, s.RoleTank, s.RoleDamage, s.RoleSupport = db.NullInt64(ga), tank == 1, damage == 1, support == 1
		s.CreatedAt, s.UpdatedAt = db.MustTime(created), db.MustTime(updated)
		return s, err
	}, "SELECT id,tournament_id,user_id,game_account_id,role_tank,role_damage,role_support,created_at,updated_at FROM individual_signups WHERE tournament_id=? AND user_id=?", tournamentID, userID)
}
func viewOf(s *IndividualSignup) *SignupView {
	return &SignupView{ID: s.ID, GameAccountID: s.GameAccountID, Roles: rolesOf(s.RoleTank, s.RoleDamage, s.RoleSupport), CreatedAt: s.CreatedAt}
}
func (s *Service) individualProblems(ctx context.Context, q db.DBTX, t *Tournament, userID int64, now time.Time) ([]string, error) {
	var out []string
	if !t.RegistrationOpen(now) {
		out = append(out, "当前不在报名时间内")
	}
	var active, sjtu, verified, contacts, gas int
	if err := q.QueryRowContext(ctx, "SELECT u.is_active,u.is_sjtu,u.email_verified_at IS NOT NULL,(SELECT COUNT(*) FROM contacts c WHERE c.user_id=u.id),(SELECT COUNT(*) FROM game_accounts g WHERE g.user_id=u.id) FROM users u WHERE u.id=?", userID).Scan(&active, &sjtu, &verified, &contacts, &gas); err != nil {
		return nil, err
	}
	if active != 1 {
		return append(out, "你的账号已停用"), nil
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
	for _, p := range []struct {
		bad bool
		msg string
	}{{t.SjtuOnly && sjtu != 1, "本活动仅限交大成员报名"}, {gas == 0, "需要先添加至少一个游戏 ID"}, {contacts == 0, "需要先填写至少一种联系方式"}} {
		if p.bad {
			out = append(out, p.msg)
		}
	}
	return out, nil
}
func (s *Service) GetIndividualForm(ctx *app.Ctx, tournamentID int64) (*IndividualForm, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	rd := s.d.ReadPool()
	t, err := GetTournament(ctx.Context, rd, tournamentID)
	if err != nil || t == nil || (!t.IsPublic() && !v.HasCap(accounts.CapTournamentsManage)) {
		return nil, api.ErrOr(err, api.NotFound("活动不存在"))
	}
	tCopy := *t
	tCopy.ParticipantContact = ""
	gas, sg, probs, now := []GameAccountChoice(nil), (*IndividualSignup)(nil), []string(nil), ctx.Now().UTC()
	db.Assign(&err, &gas, func() ([]GameAccountChoice, error) {
		return db.QueryAll(ctx.Context, rd, func(r db.Scanner) (c GameAccountChoice, err error) {
			var rt, rd2, rs sql.NullInt64
			err = r.Scan(&c.ID, &c.Battletag, &rt, &rd2, &rs)
			c.RankTank, c.RankDamage, c.RankSupport = db.NullInt(rt), db.NullInt(rd2), db.NullInt(rs)
			return c, err
		}, "SELECT id,battletag,rank_tank,rank_damage,rank_support FROM game_accounts WHERE user_id=? ORDER BY id", v.ID)
	})
	db.Assign(&err, &sg, func() (*IndividualSignup, error) { return getSignup(ctx.Context, rd, tournamentID, v.ID) })
	db.Assign(&err, &probs, func() ([]string, error) { return s.individualProblems(ctx.Context, rd, t, v.ID, now) })
	if probs == nil {
		probs = []string{}
	}
	var my *SignupView
	if sg != nil {
		my = viewOf(sg)
	}
	return &IndividualForm{Tournament: &tCopy, GameAccounts: gas, MySignup: my, Problems: probs, CanSubmit: len(probs) == 0, CanCancel: sg != nil && (t.RegistrationClosesAt == nil || !now.After(*t.RegistrationClosesAt))}, err
}
func (s *Service) SignUpIndividual(ctx *app.Ctx, in SignupInput) (*SignupView, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	var out *SignupView
	return out, s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		t, err := GetTournament(c, tx, in.TournamentID)
		if err != nil || t == nil || !t.IsPublic() {
			return api.ErrOr(err, api.NotFound("活动不存在"))
		}
		probs, err := s.individualProblems(c, tx, t, v.ID, now)
		var owned int
		if err == nil && in.GameAccountID > 0 {
			owned, err = db.Count(c, tx, "SELECT COUNT(*) FROM game_accounts WHERE id=? AND user_id=?", in.GameAccountID, v.ID)
		}
		if err != nil {
			return err
		}
		if owned == 0 {
			probs = append(probs, "请选择你自己的游戏 ID")
		}
		tank, damage, support := db.BoolInt(slices.Contains(in.Roles, "tank")), db.BoolInt(slices.Contains(in.Roles, "damage")), db.BoolInt(slices.Contains(in.Roles, "support"))
		if tank+damage+support == 0 {
			probs = append(probs, "至少要勾选一个能打的位置")
		}
		if len(probs) > 0 {
			return api.InvalidFields(map[string][]string{"__all__": probs})
		}
		existing, err := getSignup(c, tx, t.ID, v.ID)
		if err != nil {
			return err
		}
		ts := db.FormatUTC(now)
		if existing == nil {
			err = db.Exec(c, tx, "INSERT INTO individual_signups (tournament_id,user_id,game_account_id,role_tank,role_damage,role_support,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?)", t.ID, v.ID, in.GameAccountID, tank, damage, support, ts, ts)
		} else {
			err = db.Exec(c, tx, "UPDATE individual_signups SET game_account_id=?,role_tank=?,role_damage=?,role_support=?,updated_at=? WHERE id=?", in.GameAccountID, tank, damage, support, ts, existing.ID)
		}
		var sg *IndividualSignup
		db.Assign(&err, &sg, func() (*IndividualSignup, error) { return getSignup(c, tx, t.ID, v.ID) })
		if err == nil && sg != nil {
			out = viewOf(sg)
		}
		return err
	})
}
func (s *Service) CancelIndividual(ctx *app.Ctx, tournamentID int64) error {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return err
	}
	now := ctx.Now().UTC()
	return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		t, err := GetTournament(c, tx, tournamentID)
		if err != nil || t == nil || !t.IsPublic() {
			return api.ErrOr(err, api.NotFound("活动不存在"))
		}
		sg, err := getSignup(c, tx, tournamentID, v.ID)
		if err != nil || sg == nil {
			return api.ErrOr(err, refuse("你还没有报名这项活动"))
		}
		if t.RegistrationClosesAt != nil && now.After(*t.RegistrationClosesAt) {
			return refuse("报名已截止，不能再取消")
		}
		return db.Exec(c, tx, "DELETE FROM individual_signups WHERE id=?", sg.ID)
	})
}
func (s *Service) pool(ctx context.Context, q db.DBTX, tournamentID int64) (*PoolView, error) {
	avatars, err := media.LoadPool(ctx, q, "default_avatar")
	if err != nil {
		return nil, err
	}
	pv := &PoolView{}
	var users []int64
	pv.Entries, err = db.QueryAll(ctx, q, func(r db.Scanner) (e PoolEntry, err error) {
		var tank, damage, support int
		err = r.Scan(&e.SignupID, &e.UserID, &e.Nickname, &tank, &damage, &support)
		e.Roles, pv.Total, pv.Tank, pv.Damage, pv.Support = rolesOf(tank == 1, damage == 1, support == 1), pv.Total+1, pv.Tank+tank, pv.Damage+damage, pv.Support+support
		users = append(users, e.UserID)
		return e, err
	}, "SELECT g.id,g.user_id,u.nickname,g.role_tank,g.role_damage,g.role_support FROM individual_signups g JOIN users u ON u.id=g.user_id WHERE g.tournament_id=? ORDER BY g.created_at,g.id", tournamentID)
	if ph, args := db.InClause(users); err == nil && ph != "" {
		images := map[int64]*int64{}
		_, err = db.QueryAll(ctx, q, func(r db.Scanner) (id int64, err error) {
			active, role, img := 0, "", sql.NullInt64{}
			err = r.Scan(&id, &active, &role, &img)
			if active == 1 {
				images[id] = api.If(img.Valid, db.NullInt64(img), media.PickAvatar(avatars, id, role))
			}
			return id, err
		}, "SELECT id,is_active,main_role,avatar_image_id FROM users WHERE id IN ("+ph+")", args...)
		for i := range pv.Entries {
			pv.Entries[i].AvatarImageID = images[pv.Entries[i].UserID]
		}
	}
	return pv, err
}
func (s *Service) PersonalIndividualSignups(ctx *app.Ctx) ([]PersonalIndividualSignup, error) {
	viewer, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	return db.QueryAll(ctx.Context, s.d.ReadPool(), func(r db.Scanner) (item PersonalIndividualSignup, err error) {
		var starts, battletag, opens, closes sql.NullString
		var account sql.NullInt64
		var tank, damage, support int
		var created string
		err = r.Scan(&item.ID, &item.TournamentID, &item.Title, &starts, &battletag, &tank, &damage, &support, &item.TournamentStatus, &opens, &closes, &account, &created)
		item.StartsAt, item.StartsLabel = db.NullTime(starts), "待定"
		if item.StartsAt != nil {
			item.StartsLabel = item.StartsAt.In(shanghai).Format("2006.01.02 15:04")
		}
		item.RoleTank, item.RoleDamage, item.RoleSupport, item.CreatedAt, item.GameAccountID = tank == 1, damage == 1, support == 1, db.MustTime(created), db.NullInt64(account)
		if battletag.Valid {
			tag := battletag.String
			item.Battletag = &tag
		}
		open := (&Tournament{Status: item.TournamentStatus, TournamentBase: TournamentBase{RegistrationOpensAt: db.NullTime(opens), RegistrationClosesAt: db.NullTime(closes)}}).RegistrationOpen(now)
		item.RegistrationOpen, item.CanCancel, item.CanEdit = open, open, open
		return item, err
	}, "SELECT signup.id,signup.tournament_id,t.title,t.starts_at,account.battletag,signup.role_tank,signup.role_damage,signup.role_support,t.status,t.registration_opens_at,t.registration_closes_at,signup.game_account_id,signup.created_at FROM individual_signups signup JOIN tournaments t ON t.id=signup.tournament_id LEFT JOIN game_accounts account ON account.id=signup.game_account_id WHERE signup.user_id=? ORDER BY signup.created_at DESC,signup.id DESC", viewer.ID)
}
func (s *Service) PersonalRegistrations(ctx *app.Ctx) (*MineOut, error) {
	individuals, err := s.PersonalIndividualSignups(ctx)
	out := &MineOut{IndividualSignups: individuals}
	if err == nil && s.signingKey != "" {
		out.Calendar, err = s.MyCalendarAddress(ctx)
	}
	return out, err
}
func AgendaItems(ctx context.Context, q db.DBTX, userID int64, now time.Time, limit int) ([]AgendaItem, error) {
	items := []AgendaItem{}
	_, err := db.QueryAll(ctx, q, func(sc db.Scanner) (tid int64, err error) {
		title, starts := "", sql.NullString{}
		err = sc.Scan(&tid, &title, &starts)
		if when := db.NullTime(starts); err == nil && (when == nil || !when.Before(now)) {
			items = append(items, AgendaItem{Kind: "活动", Title: title, URL: "/tournaments/" + strconv.FormatInt(tid, 10) + "/", When: when, Note: "已报名"})
		}
		return tid, err
	}, `SELECT t.id,t.title,t.starts_at FROM individual_signups s JOIN tournaments t ON t.id=s.tournament_id WHERE s.user_id=? AND t.status='published'`, userID)
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].When != nil && (items[j].When == nil || items[i].When.Before(*items[j].When))
	})
	return items[:min(len(items), api.If(limit > 0, limit, len(items)))], err
}
func (s *Service) MineAgenda(ctx *app.Ctx) ([]AgendaItem, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	return AgendaItems(ctx.Context, s.d.ReadPool(), v.ID, ctx.Now(), AgendaMaxItems)
}
func (s *Service) calendarAddr(userID, version int64) *CalendarAddress {
	tok, _ := crypto.SignObject(s.signingKey, CalendarSalt, api.If[any](version > 0, []int64{userID, version}, userID))
	u := s.siteURL + "/calendar/" + tok + ".ics"
	_, rest, ok := strings.Cut(u, "://")
	return &CalendarAddress{URL: u, Webcal: api.If(ok, "webcal://"+rest, u)}
}
func (s *Service) MyCalendarAddress(ctx *app.Ctx) (*CalendarAddress, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	var ver int64
	err = s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT calendar_version FROM users WHERE id=?`, v.ID).Scan(&ver)
	return s.calendarAddr(v.ID, ver), err
}
func (s *Service) RenewCalendar(ctx *app.Ctx) (*CalendarAddress, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	var ver int64
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		return tx.QueryRowContext(txCtx, `UPDATE users SET calendar_version=calendar_version+1 WHERE id=? RETURNING calendar_version`, v.ID).Scan(&ver)
	})
	return s.calendarAddr(v.ID, ver), err
}
func foldICS(line string) string {
	var parts []string
	cur, size := "", 0
	for _, ch := range line {
		s := string(ch)
		if size+len(s) > 75 {
			parts, cur, size = append(parts, cur), " ", 1
		}
		cur, size = cur+s, size+len(s)
	}
	return strings.Join(append(parts, cur), "\r\n")
}
func (s *Service) ServeCalendar(w http.ResponseWriter, r *http.Request) {
	raw, okExt := strings.CutSuffix(r.PathValue("file"), ".ics")
	var payload any
	if !okExt || (crypto.UnsignObject(s.signingKey, CalendarSalt, raw, &payload) != nil && crypto.Loads(s.signingKey, CalendarSalt, raw, &payload) != nil) {
		http.NotFound(w, r)
		return
	}
	var pk, ver int64
	switch p := payload.(type) {
	case float64:
		pk = int64(p)
	case []any:
		if len(p) == 2 {
			a, ok1 := p[0].(float64)
			b, ok2 := p[1].(float64)
			if ok1 && ok2 {
				pk, ver = int64(a), int64(b)
			}
		}
	}
	var nick string
	if pk <= 0 || s.d.ReadPool().QueryRowContext(r.Context(), `SELECT nickname FROM users WHERE id=? AND is_active=1 AND calendar_version=?`, pk, ver).Scan(&nick) != nil {
		http.NotFound(w, r)
		return
	}
	now := s.clock.Now().UTC()
	items, err := AgendaItems(r.Context(), s.d.ReadPool(), pk, now, 0)
	if err != nil {
		http.Error(w, "服务器开小差了，稍后再试", http.StatusInternalServerError)
		return
	}
	_, rest, ok := strings.Cut(s.siteURL, "://")
	host := strings.Trim(api.If(ok, rest, s.siteURL), "/")
	host = api.If(host == "", "sjtu-ow", host)
	stamp := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//SJTU-OW//sjtu-ow//ZH", "CALSCALE:GREGORIAN", "X-WR-CALNAME:" + icsEscape.Replace(nick+" 的社团安排"), "X-WR-TIMEZONE:Asia/Shanghai"}
	for _, it := range items {
		if it.When != nil {
			dur, u := api.If(eventLength[it.Kind] > 0, eventLength[it.Kind], 3*time.Hour), s.siteURL+it.URL
			lines = append(lines, "BEGIN:VEVENT", "UID:"+icsEscape.Replace(strings.ReplaceAll(strings.Trim(it.URL, "/"), "/", "-"))+"@"+host, "DTSTAMP:"+stamp(now), "DTSTART:"+stamp(*it.When), "DTEND:"+stamp(it.When.Add(dur)), "SUMMARY:"+icsEscape.Replace(it.Kind+"："+it.Title), "DESCRIPTION:"+icsEscape.Replace(it.Note+"\n"+u), "URL:"+u, "END:VEVENT")
		}
	}
	lines = append(lines, "END:VCALENDAR")
	for i, l := range lines {
		lines[i] = foldICS(l)
	}
	api.SetHeaders(w, "Content-Type", "text/calendar; charset=utf-8", "Cache-Control", "private, max-age=900", "X-Robots-Tag", "noindex")
	_, _ = w.Write([]byte(strings.Join(lines, "\r\n") + "\r\n"))
}
func contactFact(t *Tournament) [][2]string {
	return api.If(t.ParticipantContact != "", [][2]string{{"选手联系方式", t.ParticipantContact}}, nil)
}
func (s *Service) participants(ctx context.Context, q db.DBTX, tournamentID int64) ([]mail.Person, error) {
	return db.QueryAll(ctx, q, func(r db.Scanner) (p mail.Person, err error) {
		return p, r.Scan(&p.Name, &p.Address)
	}, "SELECT u.nickname,u.email FROM users u WHERE u.is_active=1 AND u.email<>'' AND u.id IN (SELECT user_id FROM individual_signups WHERE tournament_id=?) ORDER BY u.id", tournamentID)
}
func (s *Service) updateLetter(t *Tournament, movedFrom *time.Time, note string) mail.Letter {
	moved := movedFrom != nil && t.StartsAt != nil && !movedFrom.Equal(*t.StartsAt)
	lead, when := fmt.Sprintf("「%s」的信息有更新，请以活动页面上的为准。", t.Title), "待定"
	if moved {
		lead = fmt.Sprintf("「%s」的时间改了：原来 %s，现在 %s。", t.Title, moment(*movedFrom), moment(*t.StartsAt))
	}
	if t.StartsAt != nil {
		when = moment(*t.StartsAt)
	}
	var paragraphs []string
	if note != "" {
		paragraphs = append(paragraphs, "管理员的说明："+note)
	}
	if moved {
		paragraphs = append(paragraphs, "开始前会按新的时间再提醒一次。新时间来不了的话，请尽早联系活动管理员。")
	}
	return mail.Letter{Subject: "活动有更新：" + t.Title, Lead: lead, Facts: append([][2]string{{"活动时间", when}}, contactFact(t)...), Paragraphs: paragraphs, Action: []string{"查看活动页面", s.tournamentURL(t.ID)}, Reason: fmt.Sprintf("你收到这封邮件，是因为你报名了「%s」。", t.Title)}
}
func (s *Service) AnnounceKind() notify.Kind {
	return notify.Kind{
		Key: notify.KindTournament, Noun: "这场活动", CanSend: func(v *app.Viewer) bool { return v != nil && !v.Disabled && v.HasCap(accounts.CapTournamentsManage) },
		Load: func(ctx context.Context, q db.DBTX, id int64) (*notify.Subject, error) {
			t, err := GetTournament(ctx, q, id)
			if err != nil || t == nil {
				return nil, err
			}
			return &notify.Subject{StartsAt: t.StartsAt, MovedFrom: t.MovedFrom, Title: t.Title, Live: t.Status == StatusPublished, SJTUOnly: t.SjtuOnly}, nil
		},
		Letter: func(ctx context.Context, q db.DBTX, id int64, unsubscribe string, now time.Time) (mail.Letter, error) {
			t, err := GetTournament(ctx, q, id)
			if err != nil || t == nil {
				return mail.Letter{}, err
			}
			lead := "社团发布了新的活动「" + t.Title + "」，现在可以报名了。"
			if t.RegistrationOpensAt != nil && t.RegistrationOpensAt.After(now) {
				lead = "社团发布了新的活动「" + t.Title + "」，" + moment(*t.RegistrationOpensAt) + " 开始报名。"
			}
			var facts [][2]string
			if t.StartsAt != nil {
				facts = append(facts, [2]string{"活动时间", moment(*t.StartsAt)})
			}
			if t.RegistrationClosesAt != nil {
				facts = append(facts, [2]string{"报名截止", moment(*t.RegistrationClosesAt)})
			}
			if t.SjtuOnly {
				facts = append(facts, [2]string{"参与范围", "仅限交大成员"})
			}
			return mail.Letter{Subject: "新活动：" + t.Title, Lead: lead, Facts: facts, Paragraphs: api.If(t.Summary != "", []string{t.Summary}, nil), Action: []string{"查看并报名", s.tournamentURL(t.ID)}, Reason: "你收到这封邮件，是因为你在社区开着「活动通知」。", Unsubscribe: unsubscribe}, nil
		},
		Participants: func(ctx context.Context, q db.DBTX, id int64, note string, _ time.Time) (*notify.ParticipantDraft, error) {
			t, err := requireTournament(ctx, q, id)
			var people []mail.Person
			db.Assign(&err, &people, func() ([]mail.Person, error) { return s.participants(ctx, q, id) })
			if err != nil {
				return nil, err
			}
			return &notify.ParticipantDraft{Letter: s.updateLetter(t, t.MovedFrom, note), People: people, Problem: api.If(t.Status != StatusPublished, "只有已发布的活动可以通知报名的人。", "")}, nil
		},
		ParticipantsSent: func(ctx context.Context, tx *db.Tx, id int64) error {
			return db.Exec(ctx, tx, "UPDATE tournaments SET moved_from=NULL WHERE id=?", id)
		},
	}
}
func (s *Service) SendDueReminders(ctx context.Context, now time.Time) (int, error) {
	rd, hours := s.d.ReadPool(), 24
	if err := rd.QueryRowContext(ctx, "SELECT tournament_reminder_hours FROM site_settings WHERE id=1").Scan(&hours); err != nil || hours <= 0 {
		hours = 24
	}
	offset := time.Duration(hours) * time.Hour
	due := func(t *Tournament) bool {
		return t != nil && t.Status == StatusPublished && t.StartsAt != nil && t.ReminderSentAt == nil && now.Before(*t.StartsAt) && !now.Before(t.StartsAt.Add(-offset)) && !now.Before(t.UpdatedAt.Add(ReminderGrace))
	}
	ts, err := s.loadTournaments(ctx, rd, "WHERE status='published' AND starts_at IS NOT NULL AND reminder_sent_at IS NULL")
	if err != nil {
		return 0, err
	}
	total := 0
	for _, t0 := range ts {
		if !due(t0) {
			continue
		}
		sent := 0
		if err := s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
			t, err := GetTournament(c, tx, t0.ID)
			if err != nil || !due(t) {
				return err
			}
			people, err := s.participants(c, tx, t.ID)
			if err != nil || len(people) == 0 {
				return err
			}
			letter := mail.Letter{Subject: "活动提醒：" + t.Title, Lead: fmt.Sprintf("「%s」将在 %s 开始，你已报名参加。", t.Title, moment(*t.StartsAt)), Facts: append([][2]string{{"活动时间", moment(*t.StartsAt)}}, contactFact(t)...), Paragraphs: []string{"请以活动页面上的安排为准。临时无法参加时，请尽早联系活动管理员。"}, Action: []string{"查看活动页面", s.tournamentURL(t.ID)}, Reason: fmt.Sprintf("你收到这封邮件，是因为你报名了「%s」。", t.Title)}
			sent, err = mail.Send(c, tx, nil, s.siteURL, letter, people, now)
			if err != nil {
				return err
			}
			return db.Exec(c, tx, "UPDATE tournaments SET reminder_sent_at=? WHERE id=? AND reminder_sent_at IS NULL", db.FormatUTC(now), t.ID)
		}); err != nil {
			return total, err
		}
		total += sent
	}
	return total, nil
}
