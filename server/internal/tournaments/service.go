package tournaments

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/notify"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/markdown"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/outbox"
)

type Service struct {
	calendar CalendarAddressReader
	notifier *notify.Service
	d        *db.DB
	siteURL  string
	mod      ModerationSink
	viewers  ViewerBuilder
}

func NewService(d *db.DB, siteURL string) *Service {
	return &Service{d: d, siteURL: strings.TrimRight(siteURL, "/")}
}

func (s *Service) SetModeration(m ModerationSink)                   { s.mod = m }
func (s *Service) SetViewerBuilder(b ViewerBuilder)                 { s.viewers = b }
func (s *Service) SetCalendarAddressReader(r CalendarAddressReader) { s.calendar = r }
func (s *Service) SetNotifier(n *notify.Service)                    { s.notifier = n }

func refuse(msg string) *api.Error { return api.NewErr(http.StatusConflict, "refused", msg) }

func requireLogin(ctx *app.Ctx) (*app.Viewer, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	return ctx.Viewer, nil
}

func requireManager(ctx *app.Ctx) (*app.Viewer, error) {
	v, err := requireLogin(ctx)
	if err != nil {
		return nil, err
	}
	if !v.HasCap(accounts.CapTournamentsManage) {
		return nil, api.Forbidden()
	}
	return v, nil
}

func (s *Service) tournamentURL(id int64) string {
	return fmt.Sprintf("%s/tournaments/%d/", s.siteURL, id)
}

func (s *Service) send(ctx context.Context, tx *db.Tx, c *app.Ctx, l mail.Letter, to []mail.Person, now time.Time) error {
	var batch *app.LetterBatch
	if c != nil {
		batch = c.Letters
	}
	_, err := outbox.Send(ctx, tx, batch, s.siteURL, l, to, now)
	return err
}

func (s *Service) submitModeration(ctx context.Context, t *Tournament, authorID int64) {
	if s.mod == nil || t.Description == "" {
		return
	}
	if err := s.mod.Submit(ctx, "tournament_description", t.ID, "description", t.Description, fmt.Sprintf("/tournaments/%d/", t.ID), authorID); err != nil {
		slog.Warn("活动说明送审失败", "id", t.ID, "err", err.Error())
	}
}

func Missing(t *Tournament) []string {
	var gaps []string
	if strings.TrimSpace(t.Title) == "" {
		gaps = append(gaps, "标题")
	}
	if t.RegistrationOpensAt == nil {
		gaps = append(gaps, "报名开始时间")
	}
	if t.RegistrationClosesAt == nil {
		gaps = append(gaps, "报名截止时间")
	}
	if t.RegistrationOpensAt != nil && t.RegistrationClosesAt != nil && !t.RegistrationOpensAt.Before(*t.RegistrationClosesAt) {
		gaps = append(gaps, "晚于报名开始的报名截止时间")
	}
	return gaps
}

func editValues(t *Tournament) EditValues {
	return EditValues{
		Title: t.Title, Summary: t.Summary, Description: t.Description, CoverImageID: t.CoverImageID,
		StartsAt: t.StartsAt, RegistrationOpensAt: t.RegistrationOpensAt, RegistrationClosesAt: t.RegistrationClosesAt,
		SjtuOnly: t.SjtuOnly, ParticipantContact: t.ParticipantContact,
	}
}

func editConflict(t *Tournament) *api.Error {
	e := api.NewErr(409, "stale", "另一个人刚改过，已换成最新内容")
	e.Current = struct {
		Version int64      `json:"version"`
		Values  EditValues `json:"values"`
	}{Version: t.Version, Values: editValues(t)}
	return e
}

func acknowledgeEdit(ch Changes, result *SaveResult, t *Tournament) {
	provided := []struct {
		name    string
		present bool
	}{
		{"title", ch.Title != nil}, {"summary", ch.Summary != nil}, {"description", ch.Description != nil},
		{"cover_image_id", ch.CoverImageID != nil}, {"remove_cover", ch.RemoveCover != nil}, {"starts_at", ch.StartsAt != nil},
		{"registration_opens_at", ch.RegistrationOpensAt != nil}, {"registration_closes_at", ch.RegistrationClosesAt != nil},
		{"sjtu_only", ch.SjtuOnly != nil}, {"participant_contact", ch.ParticipantContact != nil},
	}
	blocked := map[string]bool{}
	for name, messages := range result.Fields {
		if len(messages) > 0 {
			blocked[name] = true
		}
	}
	if blocked["registration_opens_at"] || blocked["registration_closes_at"] {
		blocked["registration_opens_at"], blocked["registration_closes_at"] = true, true
	}
	result.Saved = []string{}
	for _, item := range provided {
		if item.present && !blocked[item.name] {
			result.Saved = append(result.Saved, item.name)
		}
	}
	result.Values = editValues(t)
}

func parseWhen(raw string) (*time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, true
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, false
	}
	u := t.UTC()
	return &u, true
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func (s *Service) CreateTournament(ctx *app.Ctx) (*Tournament, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	now := db.FormatUTC(ctx.Now().UTC())
	var t *Tournament
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(txCtx, `INSERT INTO tournaments (created_by, version, created_at, updated_at) VALUES (?, 1, ?, ?)`, v.ID, now, now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		t, err = GetTournament(txCtx, tx, id)
		return err
	})
	return t, err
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
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		t, err := GetTournament(txCtx, tx, id)
		if err != nil {
			return err
		}
		if t == nil {
			return api.NotFound("活动不存在")
		}
		if baseVersion != t.Version {
			return editConflict(t)
		}
		var sets []string
		var args []any
		set := func(col string, val any) {
			sets = append(sets, col+" = ?")
			args = append(args, val)
		}
		bad := func(field, msg string) { res.Fields[field] = append(res.Fields[field], msg) }

		if ch.Title != nil {
			x := strings.TrimSpace(*ch.Title)
			if utf8.RuneCountInString(x) > 100 {
				bad("title", "标题最多 100 字。")
			} else if x != t.Title {
				set("title", x)
			}
		}
		if ch.Summary != nil {
			x := strings.TrimSpace(*ch.Summary)
			if utf8.RuneCountInString(x) > 300 {
				bad("summary", "简介最多 300 字。")
			} else if x != t.Summary {
				set("summary", x)
			}
		}
		if ch.Description != nil && *ch.Description != t.Description {
			set("description", *ch.Description)
			_, plain, _, _, _, _ := markdown.Facts(*ch.Description, s.siteURL, nil)
			set("description_plain", plain)
			descChanged = true
		}
		if ch.ParticipantContact != nil {
			x := strings.TrimSpace(*ch.ParticipantContact)
			if utf8.RuneCountInString(x) > 100 {
				bad("participant_contact", "选手联系方式最多 100 字。")
			} else if x != t.ParticipantContact {
				set("participant_contact", x)
			}
		}
		if ch.SjtuOnly != nil && *ch.SjtuOnly != t.SjtuOnly {
			set("sjtu_only", b2i(*ch.SjtuOnly))
		}
		switch {
		case ch.RemoveCover != nil && *ch.RemoveCover && t.CoverImageID != nil:
			set("cover_image_id", nil)
		case ch.CoverImageID != nil && (t.CoverImageID == nil || *t.CoverImageID != *ch.CoverImageID):
			var n int
			if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM images WHERE id = ?`, *ch.CoverImageID).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				bad("cover_image_id", "封面图片不存在。")
			} else {
				set("cover_image_id", *ch.CoverImageID)
			}
		}

		newStarts, startsChanged := t.StartsAt, false
		if ch.StartsAt != nil {
			p, ok := parseWhen(*ch.StartsAt)
			if !ok {
				bad("starts_at", "时间格式不对。")
			} else if !sameTime(p, t.StartsAt) {
				set("starts_at", timeArg(p))
				newStarts, startsChanged = p, true
			}
		}
		if ch.RegistrationOpensAt != nil || ch.RegistrationClosesAt != nil {
			opens, closes, okAll := t.RegistrationOpensAt, t.RegistrationClosesAt, true
			if ch.RegistrationOpensAt != nil {
				if p, ok := parseWhen(*ch.RegistrationOpensAt); !ok {
					bad("registration_opens_at", "时间格式不对。")
					okAll = false
				} else {
					opens = p
				}
			}
			if ch.RegistrationClosesAt != nil {
				if p, ok := parseWhen(*ch.RegistrationClosesAt); !ok {
					bad("registration_closes_at", "时间格式不对。")
					okAll = false
				} else {
					closes = p
				}
			}
			if okAll && opens != nil && closes != nil && !opens.Before(*closes) {
				bad("registration_closes_at", "报名截止时间要晚于报名开始时间。")
				okAll = false
			}
			if okAll {
				if ch.RegistrationOpensAt != nil && !sameTime(opens, t.RegistrationOpensAt) {
					set("registration_opens_at", timeArg(opens))
				}
				if ch.RegistrationClosesAt != nil && !sameTime(closes, t.RegistrationClosesAt) {
					set("registration_closes_at", timeArg(closes))
				}
			}
		}
		if startsChanged && t.Status == StatusPublished && t.StartsAt != nil && newStarts != nil && newStarts.After(now) {
			told := t.MovedFrom
			if told == nil {
				told = t.StartsAt
			}
			var movedFrom any
			if !told.Equal(*newStarts) {
				movedFrom = db.FormatUTC(*told)
			}
			sets = append(sets, "reminder_sent_at = NULL", "moved_from = ?")
			args = append(args, movedFrom)
		}
		res.Version = t.Version
		if len(sets) > 0 {
			sets = append(sets, "version = version + 1", "updated_at = ?")
			args = append(args, db.FormatUTC(now), id)
			if _, err := tx.ExecContext(txCtx, `UPDATE tournaments SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
				return err
			}
			res.Version = t.Version + 1
		}
		after, err = GetTournament(txCtx, tx, id)
		if err == nil {
			acknowledgeEdit(ch, res, after)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(res.Fields) == 0 {
		res.Fields = nil
	}
	if descChanged && after != nil {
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
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		t, err := GetTournament(txCtx, tx, id)
		if err != nil {
			return err
		}
		if t == nil {
			return api.NotFound("活动不存在")
		}
		status, err := fn(t, now, tx, txCtx)
		if err != nil {
			return err
		}
		if status != "" {
			if _, err := tx.ExecContext(txCtx, `UPDATE tournaments SET status = ?,
				published_at = CASE WHEN ? = 'published' AND published_at IS NULL THEN ? ELSE published_at END,
				version = version + 1, updated_at = ? WHERE id = ?`,
				status, status, db.FormatUTC(now), db.FormatUTC(now), id); err != nil {
				return err
			}
		}
		out, err = GetTournament(txCtx, tx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.submitModeration(ctx.Context, out, v.ID)
	return out, nil
}

func (s *Service) Publish(ctx *app.Ctx, id int64) (*Tournament, error) {
	return s.transition(ctx, id, func(t *Tournament, _ time.Time, _ *db.Tx, _ context.Context) (string, error) {
		if t.Status == StatusCancelled {
			return "", refuse("已取消的活动不能再发布。")
		}
		if gaps := Missing(t); len(gaps) > 0 {
			return "", refuse("还没填好：" + strings.Join(gaps, "、") + "。填好再发布。")
		}
		return StatusPublished, nil
	})
}

func (s *Service) Finish(ctx *app.Ctx, id int64) (*Tournament, error) {
	return s.transition(ctx, id, func(t *Tournament, _ time.Time, _ *db.Tx, _ context.Context) (string, error) {
		if t.Status != StatusPublished {
			return "", refuse("只有已发布的活动可以标记为已结束。")
		}
		return StatusFinished, nil
	})
}

func (s *Service) Cancel(ctx *app.Ctx, id int64, reason string) (*Tournament, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > NotifyNoteMax {
		return nil, api.InvalidFields(map[string][]string{"reason": {fmt.Sprintf("说明最多 %d 字。", NotifyNoteMax)}})
	}
	return s.transition(ctx, id, func(t *Tournament, now time.Time, tx *db.Tx, txCtx context.Context) (string, error) {
		if t.Status == StatusCancelled {
			return "", refuse("活动已经取消了。")
		}
		if t.Status == StatusDraft && len(Missing(t)) > 0 {
			return "", refuse("还没填好的草稿不用取消，直接删除。")
		}
		recipients, err := s.participants(txCtx, tx, id)
		if err != nil {
			return "", err
		}
		if err := s.notifyCancelled(txCtx, tx, ctx, t, recipients, reason, now); err != nil {
			return "", err
		}
		return StatusCancelled, nil
	})
}

func (s *Service) DeleteTournament(ctx *app.Ctx, id int64) error {
	if _, err := requireManager(ctx); err != nil {
		return err
	}
	return s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		t, err := GetTournament(txCtx, tx, id)
		if err != nil {
			return err
		}
		if t == nil {
			return api.NotFound("活动不存在")
		}
		if t.PublishedAt != nil || t.Status != StatusDraft {
			return refuse("发布过的活动只能取消，不能删除。")
		}
		_, err = tx.ExecContext(txCtx, `DELETE FROM tournaments WHERE id = ?`, id)
		return err
	})
}

const week = 7 * 24 * time.Hour

func weeksAhead(times []*time.Time, now time.Time) time.Duration {
	var earliest *time.Time
	for _, t := range times {
		if t != nil && (earliest == nil || t.Before(*earliest)) {
			earliest = t
		}
	}
	if earliest == nil || earliest.Add(week).After(now) {
		return week
	}
	return (now.Sub(*earliest)/week + 1) * week
}

func (s *Service) Copy(ctx *app.Ctx, id int64) (*Tournament, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	var out *Tournament
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		t, err := GetTournament(txCtx, tx, id)
		if err != nil {
			return err
		}
		if t == nil {
			return api.NotFound("活动不存在")
		}
		shift := weeksAhead([]*time.Time{t.StartsAt, t.RegistrationOpensAt, t.RegistrationClosesAt}, now)
		move := func(p *time.Time) any {
			if p == nil {
				return nil
			}
			return db.FormatUTC(p.Add(shift))
		}
		res, err := tx.ExecContext(txCtx, `INSERT INTO tournaments
			(title, summary, description, cover_image_id, starts_at, registration_opens_at, registration_closes_at,
			 sjtu_only, participant_contact, created_by, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			t.Title, t.Summary, t.Description, idArg(t.CoverImageID), move(t.StartsAt), move(t.RegistrationOpensAt),
			move(t.RegistrationClosesAt), b2i(t.SjtuOnly), t.ParticipantContact, v.ID, db.FormatUTC(now), db.FormatUTC(now))
		if err != nil {
			return err
		}
		nid, err := res.LastInsertId()
		if err != nil {
			return err
		}
		out, err = GetTournament(txCtx, tx, nid)
		return err
	})
	return out, err
}

func (s *Service) CopyPreview(ctx *app.Ctx, id int64) (*AdminDetail, error) {
	detail, err := s.AdminGet(ctx, id)
	if err != nil {
		return nil, err
	}
	cp := *detail.Tournament
	shift := weeksAhead([]*time.Time{cp.StartsAt, cp.RegistrationOpensAt, cp.RegistrationClosesAt}, ctx.Now().UTC())
	move := func(v *time.Time) *time.Time {
		if v == nil {
			return nil
		}
		m := v.Add(shift)
		return &m
	}
	cp.StartsAt, cp.RegistrationOpensAt, cp.RegistrationClosesAt = move(cp.StartsAt), move(cp.RegistrationOpensAt), move(cp.RegistrationClosesAt)
	cp.Status, cp.PublishedAt, cp.ReminderSentAt, cp.MovedFrom, cp.Version, cp.CreatedBy = StatusDraft, nil, nil, nil, 0, nil
	detail.Tournament = &cp
	detail.Missing = Missing(&cp)
	if detail.Missing == nil {
		detail.Missing = []string{}
	}
	detail.CreatorNickname, detail.RegistrationCount, detail.HasEntries, detail.CanDelete = "", 0, false, false
	return detail, nil
}

func cardOf(t *Tournament, now time.Time, signups int) Card {
	return Card{
		ID: t.ID, Title: t.Title, Summary: t.Summary, CoverImageID: t.CoverImageID,
		DefaultCoverImageID: t.DefaultCoverImageID, StartsAt: t.StartsAt,
		RegistrationOpensAt: t.RegistrationOpensAt, RegistrationClosesAt: t.RegistrationClosesAt,
		SjtuOnly: t.SjtuOnly, Status: t.Status, Phase: t.Phase(now), SignupCount: signups,
	}
}

func (s *Service) loadTournaments(ctx context.Context, q db.DBTX, where string, args ...any) ([]*Tournament, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+tournamentCols+` FROM tournaments `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Tournament
	for rows.Next() {
		t, err := scanTournament(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func signupCounts(ctx context.Context, q db.DBTX) (map[int64]int, error) {
	rows, err := q.QueryContext(ctx, `SELECT tournament_id, COUNT(*) FROM individual_signups GROUP BY tournament_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func sortKey(t *Tournament) time.Time {
	if t.StartsAt != nil {
		return *t.StartsAt
	}
	return t.CreatedAt
}

func (s *Service) List(ctx context.Context, now time.Time) ([]Group, error) {
	rd := s.d.ReadPool()
	ts, err := s.loadTournaments(ctx, rd, `WHERE status IN ('published', 'finished') ORDER BY registration_opens_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	counts, err := signupCounts(ctx, rd)
	if err != nil {
		return nil, err
	}
	covers, err := media.LoadPool(ctx, rd, "default_cover")
	if err != nil {
		return nil, err
	}
	groups := map[string][]*Tournament{}
	for _, t := range ts {
		t.DefaultCoverImageID = media.PickCover(covers, t.ID, 13)
		p := t.Phase(now)
		groups[p] = append(groups[p], t)
	}
	less := map[string]func(a, b *Tournament) bool{
		"open":     func(a, b *Tournament) bool { return a.RegistrationClosesAt.Before(*b.RegistrationClosesAt) },
		"upcoming": func(a, b *Tournament) bool { return a.RegistrationOpensAt.Before(*b.RegistrationOpensAt) },
		"closed":   func(a, b *Tournament) bool { return a.RegistrationClosesAt.After(*b.RegistrationClosesAt) },
		"finished": func(a, b *Tournament) bool { return sortKey(a).After(sortKey(b)) },
	}
	order := []string{"open", "upcoming", "closed", "finished"}
	out := make([]Group, 0, len(order))
	for _, p := range order {
		list := groups[p]
		sort.SliceStable(list, func(i, j int) bool { return less[p](list[i], list[j]) })
		g := Group{Phase: p, Label: phaseLabels[p], Tournaments: []Card{}}
		for _, t := range list {
			g.Tournaments = append(g.Tournaments, cardOf(t, now, counts[t.ID]))
		}
		out = append(out, g)
	}
	return out, nil
}

func (s *Service) Detail(ctx *app.Ctx, id int64) (*Page, error) {
	rd := s.d.ReadPool()
	t, err := GetTournament(ctx.Context, rd, id)
	if err != nil {
		return nil, err
	}
	v := ctx.Viewer
	loggedIn := v != nil && !v.Disabled && v.ID > 0
	manager := loggedIn && v.HasCap(accounts.CapTournamentsManage)
	if t == nil || (!t.IsPublic() && !manager) {
		return nil, api.NotFound("活动不存在")
	}
	now := ctx.Now().UTC()
	page := &Page{
		Tournament: t, Phase: t.Phase(now), PhaseLabel: phaseLabels[t.Phase(now)],
		Articles: []RelatedArticle{},
		Viewer:   ViewerState{RegistrationOpen: t.RegistrationOpen(now), IsManager: manager, IndividualProblems: []string{}},
	}
	showContact := manager
	if loggedIn {
		sg, err := getSignup(ctx.Context, rd, id, v.ID)
		if err != nil {
			return nil, err
		}
		if sg != nil {
			page.Viewer.MySignup = viewOf(sg)
			page.Viewer.ParticipantContact = t.ParticipantContact
			showContact = true
		} else {
			probs, err := s.individualProblems(ctx.Context, rd, t, v.ID, now)
			if err != nil {
				return nil, err
			}
			if probs != nil {
				page.Viewer.IndividualProblems = probs
			}
		}
	}
	if page.Pool, err = s.pool(ctx.Context, rd, id); err != nil {
		return nil, err
	}
	if !showContact {
		t.ParticipantContact = ""
	}
	body, _, err := markdown.Render(t.Description, s.siteURL, nil)
	if err != nil {
		return nil, err
	}
	page.BodyHTML = body
	covers, err := media.LoadPool(ctx.Context, rd, "default_cover")
	if err != nil {
		return nil, err
	}
	cover := media.PickCover(covers, t.ID, 13)
	t.DefaultCoverImageID, page.DefaultCoverImageID = cover, cover
	page.Card = cardOf(t, now, page.Pool.Total)
	rows, err := rd.QueryContext(ctx.Context, `SELECT p.id,p.title,p.slug,p.first_published_at
		FROM pages p JOIN articles a ON a.page_id=p.id
		WHERE p.live=1 AND p.search_public=1 AND a.related_tournament_id=?
		ORDER BY p.first_published_at DESC,p.id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item RelatedArticle
		var published sql.NullString
		if err := rows.Scan(&item.ID, &item.Title, &item.Slug, &published); err != nil {
			return nil, err
		}
		item.FirstPublishedAt = nullTime(published)
		item.URL = "/news/" + url.PathEscape(item.Slug) + "/"
		page.Articles = append(page.Articles, item)
	}
	return page, rows.Err()
}

func (s *Service) AdminList(ctx *app.Ctx) ([]AdminRow, error) {
	if _, err := requireManager(ctx); err != nil {
		return nil, err
	}
	rd := s.d.ReadPool()
	ts, err := s.loadTournaments(ctx.Context, rd, `ORDER BY registration_opens_at IS NULL DESC, registration_opens_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	counts, err := signupCounts(ctx.Context, rd)
	if err != nil {
		return nil, err
	}
	notices, err := notify.HistoryCounts(ctx.Context, rd, notify.KindTournament)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	out := make([]AdminRow, 0, len(ts))
	for _, t := range ts {
		miss := Missing(t)
		if miss == nil {
			miss = []string{}
		}
		out = append(out, AdminRow{
			Card: cardOf(t, now, counts[t.ID]), Missing: miss,
			CanDelete:          t.Status == StatusDraft && t.PublishedAt == nil,
			EveryoneNotices:    notices[t.ID][notify.Everyone],
			ParticipantNotices: notices[t.ID][notify.Participants],
		})
	}
	return out, nil
}

func (s *Service) AdminGet(ctx *app.Ctx, id int64) (*AdminDetail, error) {
	if _, err := requireManager(ctx); err != nil {
		return nil, err
	}
	rd := s.d.ReadPool()
	t, err := GetTournament(ctx.Context, rd, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, api.NotFound("活动不存在")
	}
	d := &AdminDetail{Tournament: t, Missing: Missing(t), CanDelete: t.PublishedAt == nil && t.Status == StatusDraft}
	if d.Missing == nil {
		d.Missing = []string{}
	}
	if err := rd.QueryRowContext(ctx.Context, `SELECT COUNT(*) FROM individual_signups WHERE tournament_id = ?`, id).Scan(&d.RegistrationCount); err != nil {
		return nil, err
	}
	d.HasEntries = d.RegistrationCount > 0
	if t.CreatedBy != nil {
		_ = rd.QueryRowContext(ctx.Context, `SELECT nickname FROM users WHERE id = ?`, *t.CreatedBy).Scan(&d.CreatorNickname)
	}
	return d, nil
}

func (s *Service) GetBoard(ctx *app.Ctx, tournamentID int64) (*Board, error) {
	if _, err := requireManager(ctx); err != nil {
		return nil, err
	}
	rd := s.d.ReadPool()
	t, err := GetTournament(ctx.Context, rd, tournamentID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, api.NotFound("活动不存在")
	}
	c := cardOf(t, ctx.Now().UTC(), 0)
	b := &Board{Tournament: &c, Entries: []BoardEntry{}}
	rows, err := rd.QueryContext(ctx.Context, `SELECT g.id, g.user_id, u.nickname, COALESCE(a.battletag, ''), g.role_tank, g.role_damage,
		g.role_support, a.rank_tank, a.rank_damage, a.rank_support, u.is_active, u.is_sjtu
		FROM individual_signups g JOIN users u ON u.id = g.user_id LEFT JOIN game_accounts a ON a.id = g.game_account_id
		WHERE g.tournament_id = ? ORDER BY g.created_at, g.id`, tournamentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e BoardEntry
		var tank, damage, support, active, sjtu int
		var rt, rd2, rs sql.NullInt64
		if err := rows.Scan(&e.SignupID, &e.UserID, &e.Nickname, &e.Battletag, &tank, &damage, &support, &rt, &rd2, &rs, &active, &sjtu); err != nil {
			return nil, err
		}
		e.Roles = rolesOf(tank == 1, damage == 1, support == 1)
		e.IsActive, e.IsSJTU = active == 1, sjtu == 1
		for _, p := range []struct {
			n   sql.NullInt64
			dst **int
		}{{rt, &e.RankTank}, {rd2, &e.RankDamage}, {rs, &e.RankSupport}} {
			if p.n.Valid {
				x := int(p.n.Int64)
				*p.dst = &x
			}
		}
		b.Entries = append(b.Entries, e)
	}
	c.SignupCount = len(b.Entries)
	return b, rows.Err()
}
