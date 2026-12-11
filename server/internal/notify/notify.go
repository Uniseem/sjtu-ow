package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/djsign"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/jobs"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/outbox"
)

const (
	KeepDays        = 30
	KindArticle     = "article"
	KindTournament  = "tournament"
	Everyone        = "everyone"
	Participants    = "participants"
	EveryoneGap     = 30 * time.Minute
	NoteMax         = 500
	JobDeliver      = "notify.deliver"
	UnsubscribeSalt = "core.announcements.unsubscribe"
)

var shanghai = time.FixedZone("Asia/Shanghai", 8*3600)

type (
	Service struct {
		d                   *db.DB
		siteURL, signingKey string
		mailReady           func() bool
		kinds               map[string]Kind
		viewers             func(context.Context, int64) (*app.Viewer, error)
	}
	Subject struct {
		StartsAt, MovedFrom, GoLiveAt *time.Time
		Title                         string
		Live, SJTUOnly                bool
	}
	ParticipantDraft struct {
		Letter  mail.Letter
		People  []mail.Person
		Problem string
	}
	Kind struct {
		Key, Noun        string
		CanSend          func(*app.Viewer) bool
		Load             func(ctx context.Context, q db.DBTX, id int64) (*Subject, error)
		Letter           func(ctx context.Context, q db.DBTX, id int64, unsubscribe string, now time.Time) (mail.Letter, error)
		Participants     func(ctx context.Context, q db.DBTX, id int64, note string, now time.Time) (*ParticipantDraft, error)
		ParticipantsSent func(ctx context.Context, tx *db.Tx, id int64) error
	}
	HeldLetter struct {
		ID         int64  `json:"id"`
		Subject    string `json:"subject"`
		Who        string `json:"who"`
		Count      int    `json:"count"`
		PreviewURL string `json:"preview_url"`
	}
	HeldBatch struct {
		Batch        string       `json:"batch"`
		State        string       `json:"state"`
		Letters      []HeldLetter `json:"letters"`
		Back         string       `json:"back"`
		InBackOffice bool         `json:"in_back_office"`
	}
	WaitingBatch struct {
		Batch        string    `json:"batch"`
		Subjects     []string  `json:"subjects"`
		People       int       `json:"people"`
		At           time.Time `json:"at"`
		InBackOffice bool      `json:"in_back_office"`
	}
	DecideResult struct {
		Letters int `json:"letters"`
		People  int `json:"people"`
	}
	HistoryItem struct {
		ID             int64     `json:"id"`
		Audience       string    `json:"audience"`
		Subject        string    `json:"subject"`
		RecipientCount int       `json:"recipient_count"`
		Waiting        bool      `json:"waiting"`
		CreatedAt      time.Time `json:"created_at"`
	}
	Status struct {
		Problem    string        `json:"problem"`
		Recipients int           `json:"recipients"`
		WillWait   bool          `json:"will_wait"`
		History    []HistoryItem `json:"history"`
	}
	Result struct {
		BroadcastID int64 `json:"broadcast_id"`
		Recipients  int   `json:"recipients"`
		Waiting     bool  `json:"waiting"`
	}
	ParticipantsNote struct {
		Kind, Noun, Title, Subject, Note string
		ObjectID, Actor                  int64
		Recipients                       int
	}
	Prefs struct {
		Nickname string `json:"nickname,omitempty"`
		Accepts  bool   `json:"accepts"`
	}
	heldRow struct {
		id                              int64
		batch, letter, recipients, back string
		inBack                          bool
		state                           string
		created                         time.Time
	}
	recipient struct {
		id          int64
		name, email string
	}
)

func NewService(d *db.DB, siteURL, signingKey string, mailReady func() bool) *Service {
	return &Service{d: d, siteURL: strings.TrimRight(siteURL, "/"), signingKey: signingKey, mailReady: mailReady, kinds: map[string]Kind{}}
}
func (s *Service) Register(k Kind) { s.kinds[k.Key] = k }
func (s *Service) SetViewerBuilder(b func(context.Context, int64) (*app.Viewer, error)) {
	s.viewers = b
}
func refuse(msg string) *api.Error { return api.NewErr(http.StatusConflict, "refused", msg) }

func login(ctx *app.Ctx) (*app.Viewer, error) {
	if ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	return ctx.Viewer, nil
}

func queryHeld(ctx context.Context, q db.DBTX, query string, args ...any) ([]heldRow, error) {
	return db.QueryAll(ctx, q, func(r db.Scanner) (heldRow, error) {
		var h heldRow
		var inBack int
		var created string
		err := r.Scan(&h.id, &h.batch, &h.letter, &h.recipients, &h.back, &inBack, &h.state, &created)
		h.inBack, h.created = inBack == 1, db.MustTime(created)
		return h, err
	}, `SELECT id, batch, letter, recipients, back, in_back_office, state, created_at FROM held_letters `+query, args...)
}

func parseRecipients(raw string) []mail.Person {
	var pairs [][2]string
	if json.Unmarshal([]byte(raw), &pairs) != nil {
		return nil
	}
	out := make([]mail.Person, len(pairs))
	for i, p := range pairs {
		out[i] = mail.Person{Address: p[0], Name: p[1]}
	}
	return out
}

func who(ps []mail.Person, ownEmail string) string {
	names := make([]string, len(ps))
	for i, p := range ps {
		if ownEmail != "" && p.Address == ownEmail {
			names[i] = "你自己"
		} else if p.Name != "" {
			names[i] = p.Name
		} else {
			names[i] = p.Address
		}
	}
	if len(names) > 6 {
		return strings.Join(names[:5], "、") + fmt.Sprintf(" 等 %d 人", len(names))
	}
	return strings.Join(names, "、")
}

func (s *Service) Held(ctx *app.Ctx, batch string) (*HeldBatch, error) {
	v, err := login(ctx)
	if err != nil {
		return nil, err
	}
	all, err := queryHeld(ctx.Context, s.d.ReadPool(), `WHERE batch=? AND actor_id=? ORDER BY id`, batch, v.ID)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, api.NotFound("没有这件事的信")
	}
	out := &HeldBatch{Batch: batch, State: "done", Letters: []HeldLetter{}, Back: all[0].back, InBackOffice: all[0].inBack}
	cutoff := ctx.Now().Add(-outbox.Wait)
	var email string
	_ = s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT email FROM users WHERE id=?`, v.ID).Scan(&email)
	for _, r := range all {
		if r.state != "waiting" {
			continue
		}
		if r.created.Before(cutoff) {
			out.State = "expired"
			continue
		}
		out.State, out.Back, out.InBackOffice = "waiting", r.back, r.inBack
		var l mail.Letter
		_ = json.Unmarshal([]byte(r.letter), &l)
		recs := parseRecipients(r.recipients)
		out.Letters = append(out.Letters, HeldLetter{ID: r.id, Subject: l.Subject, PreviewURL: fmt.Sprintf("/api/letters/%s/%d/preview", batch, r.id), Who: who(recs, email), Count: len(recs)})
	}
	return out, nil
}

func (s *Service) DecideHeld(ctx *app.Ctx, batch string, send []int64, skip bool) (*DecideResult, error) {
	v, err := login(ctx)
	if err != nil {
		return nil, err
	}
	if skip {
		send = nil
	}
	var res DecideResult
	var known int
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM held_letters WHERE batch=? AND actor_id=?`, batch, v.ID).Scan(&known); err != nil || known == 0 {
			return err
		}
		res.Letters, res.People, err = outbox.Decide(txCtx, tx, v.ID, batch, send, false, s.siteURL, ctx.Now())
		return err
	})
	if err == nil && known == 0 {
		err = api.NotFound("没有这件事的信")
	}
	return &res, err
}

func (s *Service) Waiting(ctx *app.Ctx) ([]WaitingBatch, error) {
	v, err := login(ctx)
	if err != nil {
		return nil, err
	}
	all, err := queryHeld(ctx.Context, s.d.ReadPool(), `WHERE actor_id=? AND state='waiting' AND created_at>=? ORDER BY created_at DESC, id`, v.ID, db.FormatUTC(ctx.Now().Add(-outbox.Wait)))
	if err != nil {
		return nil, err
	}
	out, index := []WaitingBatch{}, map[string]int{}
	for _, r := range all {
		i, ok := index[r.batch]
		if !ok {
			i, index[r.batch] = len(out), len(out)
			out = append(out, WaitingBatch{Batch: r.batch, Subjects: []string{}, At: r.created, InBackOffice: r.inBack})
		}
		var l mail.Letter
		_ = json.Unmarshal([]byte(r.letter), &l)
		out[i].Subjects = append(out[i].Subjects, l.Subject)
		out[i].People += len(parseRecipients(r.recipients))
	}
	return out, nil
}

func CleanupHeld(ctx context.Context, tx *db.Tx, now time.Time) (int64, error) {
	res, err := tx.ExecContext(ctx, `DELETE FROM held_letters WHERE created_at<?`, db.FormatUTC(now.Add(-KeepDays*24*time.Hour)))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Service) Token(userID int64) string {
	t, _ := djsign.Dumps(s.signingKey, UnsubscribeSalt, userID)
	return t
}
func (s *Service) UnsubscribeURL(userID int64) string {
	return s.siteURL + "/unsubscribe/" + s.Token(userID) + "/"
}

func (s *Service) userFor(ctx context.Context, q db.DBTX, token string) (int64, Prefs, bool) {
	var id int64
	if djsign.Loads(s.signingKey, UnsubscribeSalt, token, &id) != nil || id <= 0 {
		return 0, Prefs{}, false
	}
	var p Prefs
	var acc int
	if q.QueryRowContext(ctx, `SELECT nickname, accepts_announcements FROM users WHERE id=? AND is_active=1`, id).Scan(&p.Nickname, &acc) != nil {
		return 0, Prefs{}, false
	}
	p.Accepts = acc == 1
	return id, p, true
}

func (s *Service) UnsubscribeInfo(ctx *app.Ctx, token string) (*Prefs, error) {
	_, p, ok := s.userFor(ctx.Context, s.d.ReadPool(), token)
	if !ok {
		return nil, api.NotFound("这个链接无效")
	}
	return &p, nil
}

func (s *Service) Unsubscribe(ctx *app.Ctx, token string) (*Prefs, error) {
	var out Prefs
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		id, p, ok := s.userFor(txCtx, tx, token)
		if !ok {
			return api.NotFound("这个链接无效")
		}
		if p.Accepts {
			if _, err := tx.ExecContext(txCtx, `UPDATE users SET accepts_announcements=0 WHERE id=?`, id); err != nil {
				return err
			}
		}
		p.Accepts = false
		out = p
		return nil
	})
	return &out, err
}

func (s *Service) MyPrefs(ctx *app.Ctx) (*Prefs, error) {
	v, err := login(ctx)
	if err != nil {
		return nil, err
	}
	var acc int
	err = s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT accepts_announcements FROM users WHERE id=?`, v.ID).Scan(&acc)
	return &Prefs{Accepts: acc == 1}, err
}

func (s *Service) SetMyPrefs(ctx *app.Ctx, accepts bool) (*Prefs, error) {
	v, err := login(ctx)
	if err != nil {
		return nil, err
	}
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(txCtx, `UPDATE users SET accepts_announcements=? WHERE id=?`, db.BoolInt(accepts), v.ID)
		return err
	})
	return &Prefs{Accepts: accepts}, err
}

func (s *Service) OneClick(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Unsubscribe(&app.Ctx{Context: r.Context()}, strings.TrimSpace(r.PathValue("token"))); err != nil {
		http.Error(w, "这个链接无效", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("已退订活动通知\n"))
}

func (s *Service) kindFor(key string) (Kind, error) {
	k, ok := s.kinds[key]
	if !ok {
		return Kind{}, api.NotFound("没有这类内容")
	}
	return k, nil
}

func (s *Service) require(ctx *app.Ctx, k Kind) error {
	v, err := login(ctx)
	if err != nil {
		return err
	}
	if k.CanSend == nil || !k.CanSend(v) {
		return api.Forbidden()
	}
	return nil
}

func recipients(ctx context.Context, q db.DBTX, sjtuOnly bool) ([]recipient, error) {
	sqlStr := `SELECT id, nickname, email FROM users WHERE is_active=1 AND accepts_announcements=1 AND email_verified_at IS NOT NULL AND email<>''`
	if sjtuOnly {
		sqlStr += ` AND is_sjtu=1`
	}
	return db.QueryAll(ctx, q, func(r db.Scanner) (recipient, error) {
		var rec recipient
		return rec, r.Scan(&rec.id, &rec.name, &rec.email)
	}, sqlStr+` ORDER BY id`)
}

func history(ctx context.Context, q db.DBTX, kind string, id int64) ([]HistoryItem, error) {
	return db.QueryAll(ctx, q, func(r db.Scanner) (HistoryItem, error) {
		var h HistoryItem
		var w int
		var created string
		err := r.Scan(&h.ID, &h.Audience, &h.Subject, &h.RecipientCount, &w, &created)
		h.Waiting, h.CreatedAt = w == 1, db.MustTime(created)
		return h, err
	}, `SELECT id, audience, subject, recipient_count, waits_for_publish, created_at FROM broadcasts WHERE kind=? AND object_id=? ORDER BY created_at DESC, id DESC`, kind, id)
}

func (s *Service) problem(ctx context.Context, q db.DBTX, kind string, id int64, subj *Subject, now time.Time) (string, error) {
	if !subj.Live && subj.GoLiveAt == nil {
		return "发布之后才能通知全体成员。", nil
	}
	var waiting int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM broadcasts WHERE kind=? AND object_id=? AND waits_for_publish=1`, kind, id).Scan(&waiting); err != nil {
		return "", err
	}
	if waiting > 0 {
		return "已经安排在上线时通知全体成员，到时会发出，不用再安排。", nil
	}
	var recent string
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(created_at), '') FROM broadcasts WHERE kind=? AND object_id=? AND audience='everyone' AND created_at>=?`, kind, id, db.FormatUTC(now.Add(-EveryoneGap))).Scan(&recent); err != nil {
		return "", err
	}
	if recent != "" {
		return fmt.Sprintf("%s 刚通知过全体成员，%d 分钟内不再发。", db.MustTime(recent).In(shanghai).Format("15:04"), int(EveryoneGap.Minutes())), nil
	}
	if s.mailReady != nil && !s.mailReady() {
		return "还没有配置邮件（全站设置里的 SMTP），发不出去。", nil
	}
	return "", nil
}

func RepeatNotice(noun, title string, before int) string {
	if before <= 0 {
		return ""
	}
	return fmt.Sprintf("关于%s「%s」，之前已经发过 %d 次邮件，这次可能有修改，请以这封为准。", noun, title, before)
}

func countBefore(ctx context.Context, q db.DBTX, kind string, id int64) (int, error) {
	var n int
	return n, q.QueryRowContext(ctx, `SELECT COUNT(*) FROM broadcasts WHERE kind=? AND object_id=?`, kind, id).Scan(&n)
}

func (s *Service) Status(ctx *app.Ctx, kind string, id int64) (*Status, error) {
	k, err := s.kindFor(kind)
	if err != nil {
		return nil, err
	}
	if err := s.require(ctx, k); err != nil {
		return nil, err
	}
	q := s.d.ReadPool()
	subj, err := k.Load(ctx.Context, q, id)
	if err != nil || subj == nil {
		if err == nil {
			err = api.NotFound("内容不存在")
		}
		return nil, err
	}
	p, err := s.problem(ctx.Context, q, kind, id, subj, ctx.Now())
	if err != nil {
		return nil, err
	}
	people, err := recipients(ctx.Context, q, subj.SJTUOnly)
	if err != nil {
		return nil, err
	}
	h, err := history(ctx.Context, q, kind, id)
	return &Status{Problem: p, Recipients: len(people), WillWait: !subj.Live && subj.GoLiveAt != nil, History: h}, err
}

func enqueueDeliver(ctx context.Context, tx *db.Tx, broadcastID int64, now time.Time) error {
	raw, _ := json.Marshal(map[string]int64{"broadcast_id": broadcastID})
	_, err := jobs.Enqueue(ctx, tx, jobs.Job{Kind: JobDeliver, Lane: jobs.LaneDefault, Args: string(raw)}, now)
	return err
}

func (s *Service) Announce(ctx *app.Ctx, kind string, id int64) (*Result, error) {
	k, err := s.kindFor(kind)
	if err != nil {
		return nil, err
	}
	if err := s.require(ctx, k); err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	var res Result
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		subj, err := k.Load(txCtx, tx, id)
		if err != nil || subj == nil {
			if err == nil {
				err = api.NotFound("内容不存在")
			}
			return err
		}
		p, err := s.problem(txCtx, tx, kind, id, subj, now)
		if err != nil || p != "" {
			if err == nil {
				err = refuse(p)
			}
			return err
		}
		before, err := countBefore(txCtx, tx, kind, id)
		if err != nil {
			return err
		}
		waiting, count := !subj.Live && subj.GoLiveAt != nil, 0
		if !waiting {
			people, err := recipients(txCtx, tx, subj.SJTUOnly)
			if err != nil {
				return err
			}
			count = len(people)
		}
		letter, err := k.Letter(txCtx, tx, id, "", now)
		if err != nil {
			return err
		}
		r, err := tx.ExecContext(txCtx, `INSERT INTO broadcasts (kind, object_id, audience, before_count, note, subject, sent_by, recipient_count, waits_for_publish, created_at) VALUES (?, ?, 'everyone', ?, '', ?, ?, ?, ?, ?)`,
			kind, id, before, letter.Subject, ctx.Viewer.ID, count, db.BoolInt(waiting), db.FormatUTC(now))
		if err != nil {
			return err
		}
		bid, err := r.LastInsertId()
		if err != nil {
			return err
		}
		if err := audit.Record(txCtx, tx, ctx.Viewer.ID, kind+"s.announce", kind, id, map[string]any{"recipients": count, "on_publish": waiting, "before": before}, now); err != nil {
			return err
		}
		if !waiting {
			if err := enqueueDeliver(txCtx, tx, bid, now); err != nil {
				return err
			}
		}
		res = Result{BroadcastID: bid, Recipients: count, Waiting: waiting}
		return nil
	})
	return &res, err
}

func SendWaiting(ctx context.Context, tx *db.Tx, kind string, id int64, now time.Time) (bool, error) {
	ids, err := db.QueryAll(ctx, tx, func(r db.Scanner) (int64, error) {
		var bid int64
		return bid, r.Scan(&bid)
	}, `UPDATE broadcasts SET waits_for_publish=0 WHERE kind=? AND object_id=? AND waits_for_publish=1 RETURNING id`, kind, id)
	if err != nil {
		return false, err
	}
	for _, bid := range ids {
		if err := enqueueDeliver(ctx, tx, bid, now); err != nil {
			return false, err
		}
	}
	return len(ids) > 0, nil
}

func RecordParticipants(ctx context.Context, tx *db.Tx, n ParticipantsNote, now time.Time) (string, error) {
	before, err := countBefore(ctx, tx, n.Kind, n.ObjectID)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO broadcasts (kind, object_id, audience, before_count, note, subject, sent_by, recipient_count, waits_for_publish, created_at) VALUES (?, ?, 'participants', ?, ?, ?, ?, ?, 0, ?)`,
		n.Kind, n.ObjectID, before, n.Note, n.Subject, n.Actor, n.Recipients, db.FormatUTC(now)); err != nil {
		return "", err
	}
	return RepeatNotice(n.Noun, n.Title, before), audit.Record(ctx, tx, n.Actor, n.Kind+"s.notify_participants", n.Kind, n.ObjectID, map[string]any{"recipients": n.Recipients, "before": before}, now)
}

func (s *Service) Deliver() jobs.Handler {
	return func(ctx context.Context, d *db.DB, j jobs.Job) error {
		var args struct {
			BroadcastID int64 `json:"broadcast_id"`
		}
		if err := json.Unmarshal([]byte(j.Args), &args); err != nil {
			return err
		}
		return d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
			var kind string
			var id int64
			var before int
			var delivered sql.NullString
			err := tx.QueryRowContext(txCtx, `SELECT kind, object_id, before_count, delivered_at FROM broadcasts WHERE id=?`, args.BroadcastID).Scan(&kind, &id, &before, &delivered)
			if errors.Is(err, sql.ErrNoRows) || delivered.Valid {
				return nil
			}
			if err != nil {
				return err
			}
			k, err := s.kindFor(kind)
			if err != nil {
				return err
			}
			subj, err := k.Load(txCtx, tx, id)
			if err != nil || subj == nil {
				return err
			}
			now := time.Now().UTC()
			base, err := k.Letter(txCtx, tx, id, "", now)
			if err != nil {
				return err
			}
			base.Notice = RepeatNotice(k.Noun, subj.Title, before)
			people, err := recipients(txCtx, tx, subj.SJTUOnly)
			if err != nil {
				return err
			}
			sent := 0
			for _, p := range people {
				l := base
				l.Unsubscribe = s.UnsubscribeURL(p.id)
				n, err := outbox.Send(txCtx, tx, nil, s.siteURL, l, []mail.Person{{Address: p.email, Name: p.name}}, now)
				if err != nil {
					return err
				}
				sent += n
			}
			_, err = tx.ExecContext(txCtx, `UPDATE broadcasts SET recipient_count=?, delivered_at=? WHERE id=?`, sent, db.FormatUTC(now), args.BroadcastID)
			return err
		})
	}
}

func HistoryCounts(ctx context.Context, q db.DBTX, kind string) (map[int64]map[string]int, error) {
	counts := map[int64]map[string]int{}
	_, err := db.QueryAll(ctx, q, func(r db.Scanner) (int64, error) {
		var id int64
		var aud string
		var cnt int
		err := r.Scan(&id, &aud, &cnt)
		if counts[id] == nil {
			counts[id] = map[string]int{}
		}
		counts[id][aud] = cnt
		return id, err
	}, `SELECT object_id, audience, COUNT(*) FROM broadcasts WHERE kind=? AND waits_for_publish=0 GROUP BY object_id, audience`, kind)
	return counts, err
}
