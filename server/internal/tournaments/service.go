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
func moment(t time.Time) string    { return t.In(shanghai).Format("2006-01-02 15:04") }
func (s *Service) tournamentURL(id int64) string {
	return fmt.Sprintf("%s/tournaments/%d/", s.siteURL, id)
}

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

func (s *Service) send(ctx context.Context, tx *db.Tx, c *app.Ctx, l mail.Letter, to []mail.Person, now time.Time) error {
	var batch *app.LetterBatch
	if c != nil {
		batch = c.Letters
	}
	_, err := outbox.Send(ctx, tx, batch, s.siteURL, l, to, now)
	return err
}

func (s *Service) submitModeration(ctx context.Context, t *Tournament, authorID int64) {
	if s.mod != nil && t.Description != "" {
		if err := s.mod.Submit(ctx, "tournament_description", t.ID, "description", t.Description, fmt.Sprintf("/tournaments/%d/", t.ID), authorID); err != nil {
			slog.Warn("活动说明送审失败", "id", t.ID, "err", err.Error())
		}
	}
}

func Missing(t *Tournament) []string {
	gaps := []string{}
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

func parseWhen(raw string) (*time.Time, bool) {
	if raw = strings.TrimSpace(raw); raw == "" {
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
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}

func (s *Service) CreateTournament(ctx *app.Ctx) (*Tournament, error) {
	v, err := requireManager(ctx)
	if err != nil {
		return nil, err
	}
	now := db.FormatUTC(ctx.Now().UTC())
	var out *Tournament
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(txCtx, `INSERT INTO tournaments (created_by, version, created_at, updated_at) VALUES (?, 1, ?, ?)`, v.ID, now, now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		out, err = GetTournament(txCtx, tx, id)
		return err
	})
	return out, err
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
			e := api.NewErr(409, "stale", "另一个人刚改过，已换成最新内容")
			e.Current = struct {
				Version int64      `json:"version"`
				Values  EditValues `json:"values"`
			}{Version: t.Version, Values: editValues(t)}
			return e
		}
		var sets []string
		var args []any
		set := func(col string, val any) { sets, args = append(sets, col+" = ?"), append(args, val) }
		bad := func(field, msg string) { res.Fields[field] = append(res.Fields[field], msg) }
		strField := func(p *string, cur, col, msg string, limit int) {
			if p != nil {
				if x := strings.TrimSpace(*p); utf8.RuneCountInString(x) > limit {
					bad(col, msg)
				} else if x != cur {
					set(col, x)
				}
			}
		}
		strField(ch.Title, t.Title, "title", "标题最多 100 字。", 100)
		strField(ch.Summary, t.Summary, "summary", "简介最多 300 字。", 300)
		strField(ch.ParticipantContact, t.ParticipantContact, "participant_contact", "选手联系方式最多 100 字。", 100)
		if ch.Description != nil && *ch.Description != t.Description {
			_, plain, _, _, _, _ := markdown.Facts(*ch.Description, s.siteURL, nil)
			set("description", *ch.Description)
			set("description_plain", plain)
			descChanged = true
		}
		if ch.SjtuOnly != nil && *ch.SjtuOnly != t.SjtuOnly {
			set("sjtu_only", db.BoolInt(*ch.SjtuOnly))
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
			if p, ok := parseWhen(*ch.StartsAt); !ok {
				bad("starts_at", "时间格式不对。")
			} else if !sameTime(p, t.StartsAt) {
				set("starts_at", db.TimeArg(p))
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
					set("registration_opens_at", db.TimeArg(opens))
				}
				if ch.RegistrationClosesAt != nil && !sameTime(closes, t.RegistrationClosesAt) {
					set("registration_closes_at", db.TimeArg(closes))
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
			sets, args = append(sets, "reminder_sent_at = NULL", "moved_from = ?"), append(args, movedFrom)
		}
		res.Version = t.Version
		if len(sets) > 0 {
			sets, args = append(sets, "version = version + 1", "updated_at = ?"), append(args, db.FormatUTC(now), id)
			if _, err := tx.ExecContext(txCtx, `UPDATE tournaments SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
				return err
			}
			res.Version = t.Version + 1
		}
		after, err = GetTournament(txCtx, tx, id)
		if err != nil {
			return err
		}
		blocked := map[string]bool{}
		for name, msgs := range res.Fields {
			if len(msgs) > 0 {
				blocked[name] = true
			}
		}
		if blocked["registration_opens_at"] || blocked["registration_closes_at"] {
			blocked["registration_opens_at"], blocked["registration_closes_at"] = true, true
		}
		res.Saved = []string{}
		for _, item := range []struct {
			name string
			ok   bool
		}{
			{"title", ch.Title != nil}, {"summary", ch.Summary != nil}, {"description", ch.Description != nil},
			{"cover_image_id", ch.CoverImageID != nil}, {"remove_cover", ch.RemoveCover != nil}, {"starts_at", ch.StartsAt != nil},
			{"registration_opens_at", ch.RegistrationOpensAt != nil}, {"registration_closes_at", ch.RegistrationClosesAt != nil},
			{"sjtu_only", ch.SjtuOnly != nil}, {"participant_contact", ch.ParticipantContact != nil},
		} {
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
			ts := db.FormatUTC(now)
			if _, err := tx.ExecContext(txCtx, `UPDATE tournaments SET status=?, published_at=CASE WHEN ?='published' AND published_at IS NULL THEN ? ELSE published_at END, version=version+1, updated_at=? WHERE id=?`,
				status, status, ts, ts, id); err != nil {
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
		to, err := s.participants(txCtx, tx, id)
		if err != nil {
			return "", err
		}
		if len(to) > 0 {
			var facts [][2]string
			if reason != "" {
				facts = [][2]string{{"说明", reason}}
			}
			if err := s.send(txCtx, tx, ctx, mail.Letter{
				Subject: "活动已取消：" + t.Title, Lead: fmt.Sprintf("「%s」已经取消，你的报名不再有效。", t.Title),
				Facts: facts, Paragraphs: []string{"给你带来不便，抱歉。之后有新的活动会在网站上公布。"},
				Action: []string{"查看活动页面", s.tournamentURL(t.ID)}, Reason: fmt.Sprintf("你收到这封邮件，是因为你报名了「%s」。", t.Title),
			}, to, now); err != nil {
				return "", err
			}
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

func weeksAhead(times []*time.Time, now time.Time) time.Duration {
	const week = 7 * 24 * time.Hour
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
		ts := db.FormatUTC(now)
		res, err := tx.ExecContext(txCtx, `INSERT INTO tournaments (title, summary, description, cover_image_id, starts_at, registration_opens_at, registration_closes_at, sjtu_only, participant_contact, created_by, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			t.Title, t.Summary, t.Description, db.IDArg(t.CoverImageID), move(t.StartsAt), move(t.RegistrationOpensAt), move(t.RegistrationClosesAt), db.BoolInt(t.SjtuOnly), t.ParticipantContact, v.ID, ts, ts)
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
	detail.Tournament, detail.Missing = &cp, Missing(&cp)
	detail.CreatorNickname, detail.RegistrationCount, detail.HasEntries, detail.CanDelete = "", 0, false, false
	return detail, nil
}

func cardOf(t *Tournament, now time.Time, signups int) Card {
	return Card{
		ID: t.ID, Title: t.Title, Summary: t.Summary, CoverImageID: t.CoverImageID, DefaultCoverImageID: t.DefaultCoverImageID,
		StartsAt: t.StartsAt, RegistrationOpensAt: t.RegistrationOpensAt, RegistrationClosesAt: t.RegistrationClosesAt,
		SjtuOnly: t.SjtuOnly, Status: t.Status, Phase: t.Phase(now), SignupCount: signups,
	}
}

func (s *Service) loadTournaments(ctx context.Context, q db.DBTX, where string, args ...any) ([]*Tournament, error) {
	return db.QueryAll(ctx, q, scanTournament, `SELECT `+tournamentCols+` FROM tournaments `+where, args...)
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
	sortKey := func(t *Tournament) time.Time {
		if t.StartsAt != nil {
			return *t.StartsAt
		}
		return t.CreatedAt
	}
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
		Tournament: t, Phase: t.Phase(now), PhaseLabel: phaseLabels[t.Phase(now)], Articles: []RelatedArticle{},
		Viewer: ViewerState{RegistrationOpen: t.RegistrationOpen(now), IsManager: manager, IndividualProblems: []string{}},
	}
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
	if page.Pool, err = s.pool(ctx.Context, rd, id); err != nil {
		return nil, err
	}
	if !showContact {
		t.ParticipantContact = ""
	}
	if page.BodyHTML, _, err = markdown.Render(t.Description, s.siteURL, nil); err != nil {
		return nil, err
	}
	covers, err := media.LoadPool(ctx.Context, rd, "default_cover")
	if err != nil {
		return nil, err
	}
	cover := media.PickCover(covers, t.ID, 13)
	t.DefaultCoverImageID, page.DefaultCoverImageID = cover, cover
	page.Card = cardOf(t, now, page.Pool.Total)
	page.Articles, err = db.QueryAll(ctx.Context, rd, func(r db.Scanner) (RelatedArticle, error) {
		var item RelatedArticle
		var pub sql.NullString
		err := r.Scan(&item.ID, &item.Title, &item.Slug, &pub)
		item.FirstPublishedAt, item.URL = db.NullTime(pub), "/news/"+url.PathEscape(item.Slug)+"/"
		return item, err
	}, `SELECT p.id,p.title,p.slug,p.first_published_at FROM pages p JOIN articles a ON a.page_id=p.id
		WHERE p.live=1 AND p.search_public=1 AND a.related_tournament_id=? ORDER BY p.first_published_at DESC,p.id DESC`, id)
	return page, err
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
		out = append(out, AdminRow{
			Card: cardOf(t, now, counts[t.ID]), Missing: Missing(t),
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
	entries, err := db.QueryAll(ctx.Context, rd, func(r db.Scanner) (BoardEntry, error) {
		var e BoardEntry
		var tank, damage, support, active, sjtu int
		var rt, rd2, rs sql.NullInt64
		err := r.Scan(&e.SignupID, &e.UserID, &e.Nickname, &e.Battletag, &tank, &damage, &support, &rt, &rd2, &rs, &active, &sjtu)
		e.Roles = rolesOf(tank == 1, damage == 1, support == 1)
		e.IsActive, e.IsSJTU = active == 1, sjtu == 1
		e.RankTank, e.RankDamage, e.RankSupport = db.NullInt(rt), db.NullInt(rd2), db.NullInt(rs)
		return e, err
	}, `SELECT g.id, g.user_id, u.nickname, COALESCE(a.battletag, ''), g.role_tank, g.role_damage, g.role_support, a.rank_tank, a.rank_damage, a.rank_support, u.is_active, u.is_sjtu
		FROM individual_signups g JOIN users u ON u.id = g.user_id LEFT JOIN game_accounts a ON a.id = g.game_account_id WHERE g.tournament_id = ? ORDER BY g.created_at, g.id`, tournamentID)
	if err != nil {
		return nil, err
	}
	c := cardOf(t, ctx.Now().UTC(), len(entries))
	return &Board{Tournament: &c, Entries: entries}, nil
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
	return db.QueryOpt(ctx, q, func(r db.Scanner) (IndividualSignup, error) {
		var s IndividualSignup
		var ga sql.NullInt64
		var tank, damage, support int
		var created, updated string
		err := r.Scan(&s.ID, &s.TournamentID, &s.UserID, &ga, &tank, &damage, &support, &created, &updated)
		s.GameAccountID = db.NullInt64(ga)
		s.RoleTank, s.RoleDamage, s.RoleSupport = tank == 1, damage == 1, support == 1
		s.CreatedAt, s.UpdatedAt = db.MustTime(created), db.MustTime(updated)
		return s, err
	}, `SELECT id, tournament_id, user_id, game_account_id, role_tank, role_damage, role_support, created_at, updated_at FROM individual_signups WHERE tournament_id = ? AND user_id = ?`, tournamentID, userID)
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
	if err := q.QueryRowContext(ctx, `SELECT u.is_active, u.is_sjtu, u.email_verified_at IS NOT NULL, (SELECT COUNT(*) FROM contacts c WHERE c.user_id = u.id), (SELECT COUNT(*) FROM game_accounts g WHERE g.user_id = u.id) FROM users u WHERE u.id = ?`, userID).
		Scan(&active, &sjtu, &verified, &contacts, &gas); err != nil {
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
	gas, err := db.QueryAll(ctx.Context, rd, func(r db.Scanner) (GameAccountChoice, error) {
		var c GameAccountChoice
		var rt, rd2, rs sql.NullInt64
		err := r.Scan(&c.ID, &c.Battletag, &rt, &rd2, &rs)
		c.RankTank, c.RankDamage, c.RankSupport = db.NullInt(rt), db.NullInt(rd2), db.NullInt(rs)
		return c, err
	}, `SELECT id, battletag, rank_tank, rank_damage, rank_support FROM game_accounts WHERE user_id = ? ORDER BY id`, v.ID)
	if err != nil {
		return nil, err
	}
	sg, err := getSignup(ctx.Context, rd, tournamentID, v.ID)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	probs, err := s.individualProblems(ctx.Context, rd, t, v.ID, now)
	if err != nil {
		return nil, err
	}
	if probs == nil {
		probs = []string{}
	}
	var my *SignupView
	if sg != nil {
		my = viewOf(sg)
	}
	return &IndividualForm{
		Tournament: &tCopy, GameAccounts: gas, MySignup: my, Problems: probs,
		CanSubmit: len(probs) == 0,
		CanCancel: sg != nil && (t.RegistrationClosesAt == nil || !now.After(*t.RegistrationClosesAt)),
	}, nil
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
		ts := db.FormatUTC(now)
		if existing == nil {
			_, err = tx.ExecContext(txCtx, `INSERT INTO individual_signups (tournament_id, user_id, game_account_id, role_tank, role_damage, role_support, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				t.ID, v.ID, in.GameAccountID, tank, damage, support, ts, ts)
		} else {
			_, err = tx.ExecContext(txCtx, `UPDATE individual_signups SET game_account_id = ?, role_tank = ?, role_damage = ?, role_support = ?, updated_at = ? WHERE id = ?`,
				in.GameAccountID, tank, damage, support, ts, existing.ID)
		}
		if err != nil {
			return err
		}
		sg, err := getSignup(txCtx, tx, t.ID, v.ID)
		if err == nil {
			out = viewOf(sg)
		}
		return err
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
	avatars, err := media.LoadPool(ctx, q, "default_avatar")
	if err != nil {
		return nil, err
	}
	pv := &PoolView{Entries: []PoolEntry{}}
	var users []int64
	entries, err := db.QueryAll(ctx, q, func(r db.Scanner) (PoolEntry, error) {
		var e PoolEntry
		var tank, damage, support int
		err := r.Scan(&e.SignupID, &e.UserID, &e.Nickname, &tank, &damage, &support)
		e.Roles = rolesOf(tank == 1, damage == 1, support == 1)
		pv.Total++
		pv.Tank, pv.Damage, pv.Support = pv.Tank+tank, pv.Damage+damage, pv.Support+support
		users = append(users, e.UserID)
		return e, err
	}, `SELECT g.id, g.user_id, u.nickname, g.role_tank, g.role_damage, g.role_support FROM individual_signups g JOIN users u ON u.id = g.user_id WHERE g.tournament_id = ? ORDER BY g.created_at, g.id`, tournamentID)
	if err != nil {
		return nil, err
	}
	pv.Entries = entries
	if ph, args := db.InClause(users); ph != "" {
		images := map[int64]*int64{}
		rows, err := q.QueryContext(ctx, `SELECT id,is_active,main_role,avatar_image_id FROM users WHERE id IN (`+ph+`)`, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var active int
			var role string
			var img sql.NullInt64
			if err := rows.Scan(&id, &active, &role, &img); err != nil {
				return nil, err
			}
			if active == 1 {
				if img.Valid {
					images[id] = db.NullInt64(img)
				} else {
					images[id] = media.PickAvatar(avatars, id, role)
				}
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for i := range pv.Entries {
			pv.Entries[i].AvatarImageID = images[pv.Entries[i].UserID]
		}
	}
	return pv, nil
}

func (s *Service) PersonalIndividualSignups(ctx *app.Ctx) ([]PersonalIndividualSignup, error) {
	viewer, err := requireLogin(ctx)
	if err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	return db.QueryAll(ctx.Context, s.d.ReadPool(), func(r db.Scanner) (PersonalIndividualSignup, error) {
		var item PersonalIndividualSignup
		var starts, battletag, opens, closes sql.NullString
		var account sql.NullInt64
		var tank, damage, support int
		var created string
		err := r.Scan(&item.ID, &item.TournamentID, &item.Title, &starts, &battletag, &tank, &damage, &support, &item.TournamentStatus, &opens, &closes, &account, &created)
		item.StartsAt = db.NullTime(starts)
		if item.StartsAt == nil {
			item.StartsLabel = "待定"
		} else {
			item.StartsLabel = item.StartsAt.In(shanghai).Format("2006.01.02 15:04")
		}
		item.RoleTank, item.RoleDamage, item.RoleSupport = tank == 1, damage == 1, support == 1
		item.CreatedAt = db.MustTime(created)
		if battletag.Valid {
			tag := battletag.String
			item.Battletag = &tag
		}
		item.GameAccountID = db.NullInt64(account)
		tr := &Tournament{Status: item.TournamentStatus, RegistrationOpensAt: db.NullTime(opens), RegistrationClosesAt: db.NullTime(closes)}
		item.RegistrationOpen = tr.RegistrationOpen(now)
		item.CanCancel, item.CanEdit = item.RegistrationOpen, item.RegistrationOpen
		return item, err
	}, `SELECT signup.id,signup.tournament_id,t.title,t.starts_at,account.battletag,signup.role_tank,signup.role_damage,signup.role_support,t.status,
		t.registration_opens_at,t.registration_closes_at,signup.game_account_id,signup.created_at
		FROM individual_signups signup JOIN tournaments t ON t.id=signup.tournament_id LEFT JOIN game_accounts account ON account.id=signup.game_account_id
		WHERE signup.user_id=? ORDER BY signup.created_at DESC,signup.id DESC`, viewer.ID)
}

func (s *Service) PersonalRegistrations(ctx *app.Ctx) (*MineOut, error) {
	individuals, err := s.PersonalIndividualSignups(ctx)
	if err != nil {
		return nil, err
	}
	out := &MineOut{IndividualSignups: individuals}
	if s.calendar != nil {
		u, w, err := s.calendar(ctx)
		if err != nil {
			return nil, err
		}
		out.Calendar = &CalendarAddress{URL: u, Webcal: w}
	}
	return out, nil
}

func contactFact(t *Tournament) [][2]string {
	if t.ParticipantContact == "" {
		return nil
	}
	return [][2]string{{"选手联系方式", t.ParticipantContact}}
}

func (s *Service) participants(ctx context.Context, q db.DBTX, tournamentID int64) ([]mail.Person, error) {
	return db.QueryAll(ctx, q, func(r db.Scanner) (mail.Person, error) {
		var p mail.Person
		return p, r.Scan(&p.Name, &p.Address)
	}, `SELECT u.nickname, u.email FROM users u WHERE u.is_active = 1 AND u.email <> '' AND u.id IN (SELECT user_id FROM individual_signups WHERE tournament_id = ?) ORDER BY u.id`, tournamentID)
}

func (s *Service) updateLetter(t *Tournament, movedFrom *time.Time, note string) mail.Letter {
	moved := movedFrom != nil && t.StartsAt != nil && !movedFrom.Equal(*t.StartsAt)
	lead := fmt.Sprintf("「%s」的信息有更新，请以活动页面上的为准。", t.Title)
	if moved {
		lead = fmt.Sprintf("「%s」的时间改了：原来 %s，现在 %s。", t.Title, moment(*movedFrom), moment(*t.StartsAt))
	}
	var paragraphs []string
	if note != "" {
		paragraphs = append(paragraphs, "管理员的说明："+note)
	}
	if moved {
		paragraphs = append(paragraphs, "开始前会按新的时间再提醒一次。新时间来不了的话，请尽早联系活动管理员。")
	}
	when := "待定"
	if t.StartsAt != nil {
		when = moment(*t.StartsAt)
	}
	return mail.Letter{
		Subject: "活动有更新：" + t.Title, Lead: lead, Facts: append([][2]string{{"活动时间", when}}, contactFact(t)...),
		Paragraphs: paragraphs, Action: []string{"查看活动页面", s.tournamentURL(t.ID)},
		Reason: fmt.Sprintf("你收到这封邮件，是因为你报名了「%s」。", t.Title),
	}
}

func (s *Service) AnnounceKind() notify.Kind {
	return notify.Kind{
		Key:     notify.KindTournament,
		Noun:    "这场活动",
		CanSend: func(v *app.Viewer) bool { return v != nil && !v.Disabled && v.HasCap(accounts.CapTournamentsManage) },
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
			var paragraphs []string
			if t.Summary != "" {
				paragraphs = []string{t.Summary}
			}
			return mail.Letter{
				Subject: "新活动：" + t.Title, Lead: lead, Facts: facts, Paragraphs: paragraphs,
				Action: []string{"查看并报名", s.tournamentURL(t.ID)}, Reason: "你收到这封邮件，是因为你在社区开着「活动通知」。", Unsubscribe: unsubscribe,
			}, nil
		},
		Participants: func(ctx context.Context, q db.DBTX, id int64, note string, _ time.Time) (*notify.ParticipantDraft, error) {
			t, err := GetTournament(ctx, q, id)
			if err != nil {
				return nil, err
			}
			if t == nil {
				return nil, api.NotFound("活动不存在")
			}
			people, err := s.participants(ctx, q, id)
			if err != nil {
				return nil, err
			}
			problem := ""
			if t.Status != StatusPublished {
				problem = "只有已发布的活动可以通知报名的人。"
			}
			return &notify.ParticipantDraft{Letter: s.updateLetter(t, t.MovedFrom, note), People: people, Problem: problem}, nil
		},
		ParticipantsSent: func(ctx context.Context, tx *db.Tx, id int64) error {
			_, err := tx.ExecContext(ctx, `UPDATE tournaments SET moved_from = NULL WHERE id = ?`, id)
			return err
		},
	}
}

func (s *Service) NotifyParticipants(ctx *app.Ctx, id int64, note string) (int, error) {
	if _, err := requireManager(ctx); err != nil {
		return 0, err
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > NotifyNoteMax {
		return 0, api.InvalidFields(map[string][]string{"note": {fmt.Sprintf("说明最多 %d 字。", NotifyNoteMax)}})
	}
	now, count := ctx.Now().UTC(), 0
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		t, err := GetTournament(txCtx, tx, id)
		if err != nil {
			return err
		}
		if t == nil {
			return api.NotFound("活动不存在")
		}
		if t.Status != StatusPublished {
			return refuse("只有已发布的活动可以通知报名的人。")
		}
		people, err := s.participants(txCtx, tx, id)
		if err != nil {
			return err
		}
		count = len(people)
		letter := s.updateLetter(t, t.MovedFrom, note)
		if letter.Notice, err = notify.RecordParticipants(txCtx, tx, notify.ParticipantsNote{
			Kind: notify.KindTournament, ObjectID: id, Noun: "这场活动", Title: t.Title, Subject: letter.Subject, Note: note, Actor: ctx.Viewer.ID, Recipients: count,
		}, now); err != nil {
			return err
		}
		if err := s.send(txCtx, tx, ctx, letter, people, now); err != nil {
			return err
		}
		_, err = tx.ExecContext(txCtx, `UPDATE tournaments SET moved_from = NULL WHERE id = ?`, id)
		return err
	})
	return count, err
}

func (s *Service) SendDueReminders(ctx context.Context, now time.Time) (int, error) {
	rd := s.d.ReadPool()
	hours := 24
	if err := rd.QueryRowContext(ctx, `SELECT tournament_reminder_hours FROM site_settings WHERE id = 1`).Scan(&hours); err != nil || hours <= 0 {
		hours = 24
	}
	offset := time.Duration(hours) * time.Hour
	ts, err := s.loadTournaments(ctx, rd, `WHERE status = 'published' AND starts_at IS NOT NULL AND reminder_sent_at IS NULL`)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, t0 := range ts {
		if !now.Before(*t0.StartsAt) || now.Before(t0.StartsAt.Add(-offset)) || now.Before(t0.UpdatedAt.Add(ReminderGrace)) {
			continue
		}
		sent := 0
		if err := s.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
			t, err := GetTournament(txCtx, tx, t0.ID)
			if err != nil || t == nil || t.Status != StatusPublished || t.StartsAt == nil || t.ReminderSentAt != nil ||
				!now.Before(*t.StartsAt) || now.Before(t.StartsAt.Add(-offset)) || now.Before(t.UpdatedAt.Add(ReminderGrace)) {
				return err
			}
			people, err := s.participants(txCtx, tx, t.ID)
			if err != nil || len(people) == 0 {
				return err
			}
			letter := mail.Letter{
				Subject: "活动提醒：" + t.Title, Lead: fmt.Sprintf("「%s」将在 %s 开始，你已报名参加。", t.Title, moment(*t.StartsAt)),
				Facts:      append([][2]string{{"活动时间", moment(*t.StartsAt)}}, contactFact(t)...),
				Paragraphs: []string{"请以活动页面上的安排为准。临时无法参加时，请尽早联系活动管理员。"},
				Action:     []string{"查看活动页面", s.tournamentURL(t.ID)}, Reason: fmt.Sprintf("你收到这封邮件，是因为你报名了「%s」。", t.Title),
			}
			for _, p := range people {
				if err := s.send(txCtx, tx, nil, letter, []mail.Person{p}, now); err != nil {
					return err
				}
				sent++
			}
			_, err = tx.ExecContext(txCtx, `UPDATE tournaments SET reminder_sent_at = ? WHERE id = ? AND reminder_sent_at IS NULL`, db.FormatUTC(now), t.ID)
			return err
		}); err != nil {
			return total, err
		}
		total += sent
	}
	return total, nil
}
