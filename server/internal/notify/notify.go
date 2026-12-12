package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/crypto"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/jobs"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
)

const (
	KeepDays, NoteMax                                   = 30, 500
	KindArticle, KindTournament, Everyone, Participants = "article", "tournament", "everyone", "participants"
	EveryoneGap                                         = 30 * time.Minute
	JobDeliver, UnsubscribeSalt                         = "notify.deliver", "core.announcements.unsubscribe"
	frozenMailCSP                                       = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'self'; base-uri 'none'; form-action 'none'; sandbox"
	frozenErrorCSP                                      = "default-src 'none'; script-src 'none'; style-src 'self'; img-src 'self' data:; font-src 'self'; frame-ancestors 'self'; base-uri 'none'; form-action 'self'"
)

var (
	shanghai              = time.FixedZone("Asia/Shanghai", 8*3600)
	errHeldPreviewMissing = errors.New("frozen letter not found")
)

type (
	Module  struct{ svc *Service }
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
	Prefs struct {
		Nickname string `json:"nickname,omitempty"`
		Accepts  bool   `json:"accepts"`
	}
	NoticePreview struct {
		StartsAt    *time.Time `json:"starts_at"`
		MovedFrom   *time.Time `json:"moved_from"`
		ObjectTitle string     `json:"object_title"`
		SJTUOnly    bool       `json:"sjtu_only"`
		Status
		Audience       string `json:"audience"`
		Subject        string `json:"subject"`
		BodyText       string `json:"body_text"`
		BodyHTML       string `json:"body_html"`
		PreviewVersion string `json:"preview_version"`
		NoteMax        int    `json:"note_max"`
		PreviewURL     string `json:"preview_url"`
	}
	noticeDraft struct {
		preview NoticePreview
		letter  mail.Letter
		people  []mail.Person
		subject *Subject
		before  int
		note    string
	}
	heldRow struct {
		id                                     int64
		batch, letter, recipients, back, state string
		inBack                                 bool
		created                                time.Time
	}
	recipient struct {
		id          int64
		name, email string
	}
	tokenIn struct {
		Token string `path:"token"`
	}
)

func NewModule(svc *Service) *Module { return &Module{svc: svc} }
func NewService(d *db.DB, siteURL, signingKey string, mailReady func() bool) *Service {
	return &Service{d: d, siteURL: strings.TrimRight(siteURL, "/"), signingKey: signingKey, mailReady: mailReady, kinds: map[string]Kind{}}
}
func (s *Service) Register(k Kind) { s.kinds[k.Key] = k }
func (s *Service) SetViewerBuilder(b func(context.Context, int64) (*app.Viewer, error)) {
	s.viewers = b
}
func refuse(msg string) *api.Error { return api.NewErr(http.StatusConflict, "refused", msg) }
func (s *Service) Token(userID int64) string {
	t, _ := crypto.Dumps(s.signingKey, UnsubscribeSalt, userID)
	return t
}
func (s *Service) UnsubscribeURL(userID int64) string {
	return s.siteURL + "/unsubscribe/" + s.Token(userID) + "/"
}
func CleanupHeld(ctx context.Context, tx *db.Tx, now time.Time) (int64, error) {
	return db.ExecRows(ctx, tx, `DELETE FROM held_letters WHERE created_at<?`, db.FormatUTC(now.Add(-KeepDays*24*time.Hour)))
}
func (s *Service) HeldPreview(w http.ResponseWriter, r *http.Request) {
	s.serveFrozenPreview(w, r, false)
}
func (s *Service) LegacyHeldPreview(w http.ResponseWriter, r *http.Request) {
	s.serveFrozenPreview(w, r, true)
}
func RepeatNotice(noun, title string, before int) string {
	return api.If(before <= 0, "", fmt.Sprintf("关于%s「%s」，之前已经发过 %d 次邮件，这次可能有修改，请以这封为准。", noun, title, before))
}
func queryHeld(ctx context.Context, q db.DBTX, query string, args ...any) ([]heldRow, error) {
	return db.QueryAll(ctx, q, func(r db.Scanner) (h heldRow, err error) {
		inBack, created := 0, ""
		err = r.Scan(&h.id, &h.batch, &h.letter, &h.recipients, &h.back, &inBack, &h.state, &created)
		h.inBack, h.created = inBack == 1, db.MustTime(created)
		return h, err
	}, `SELECT id, batch, letter, recipients, back, in_back_office, state, created_at FROM held_letters `+query, args...)
}
func who(ps []mail.Person, ownEmail string) string {
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = api.If(ownEmail != "" && p.Address == ownEmail, "你自己", api.If(p.Name != "", p.Name, p.Address))
	}
	return api.If(len(names) > 6, strings.Join(names[:min(5, len(names))], "、")+fmt.Sprintf(" 等 %d 人", len(names)), strings.Join(names, "、"))
}
func (s *Service) Held(ctx *app.Ctx, batch string) (*HeldBatch, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	all, err := queryHeld(ctx.Context, s.d.ReadPool(), `WHERE batch=? AND actor_id=? ORDER BY id`, batch, v.ID)
	if err != nil || len(all) == 0 {
		return nil, api.ErrOr(err, api.NotFound("没有这件事的信"))
	}
	out, cutoff := &HeldBatch{Batch: batch, State: "done", Letters: []HeldLetter{}, Back: all[0].back, InBackOffice: all[0].inBack}, ctx.Now().Add(-mail.Wait)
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
		recs := mail.ParseRecipients(r.recipients)
		out.Letters = append(out.Letters, HeldLetter{ID: r.id, Subject: l.Subject, PreviewURL: fmt.Sprintf("/api/letters/%s/%d/preview", batch, r.id), Who: who(recs, email), Count: len(recs)})
	}
	return out, nil
}
func (s *Service) DecideHeld(ctx *app.Ctx, batch string, send []int64, skip bool) (*DecideResult, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	res, known := DecideResult{}, 0
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if known, err = db.Count(txCtx, tx, `SELECT COUNT(*) FROM held_letters WHERE batch=? AND actor_id=?`, batch, v.ID); err != nil || known == 0 {
			return err
		}
		res.Letters, res.People, err = mail.Decide(txCtx, tx, v.ID, batch, api.If(skip, nil, send), false, s.siteURL, ctx.Now())
		return err
	})
	return &res, api.If[error](err == nil && known == 0, api.NotFound("没有这件事的信"), err)
}
func (s *Service) Waiting(ctx *app.Ctx) ([]WaitingBatch, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	all, err := queryHeld(ctx.Context, s.d.ReadPool(), `WHERE actor_id=? AND state='waiting' AND created_at>=? ORDER BY created_at DESC, id`, v.ID, db.FormatUTC(ctx.Now().Add(-mail.Wait)))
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
		out[i].Subjects, out[i].People = append(out[i].Subjects, l.Subject), out[i].People+len(mail.ParseRecipients(r.recipients))
	}
	return out, nil
}
func (s *Service) userFor(ctx context.Context, q db.DBTX, token string) (int64, Prefs, bool) {
	id, p, acc := int64(0), Prefs{}, 0
	if crypto.Loads(s.signingKey, UnsubscribeSalt, token, &id) != nil || id <= 0 || q.QueryRowContext(ctx, `SELECT nickname, accepts_announcements FROM users WHERE id=? AND is_active=1`, id).Scan(&p.Nickname, &acc) != nil {
		return 0, Prefs{}, false
	}
	p.Accepts = acc == 1
	return id, p, true
}
func (s *Service) UnsubscribeInfo(ctx *app.Ctx, token string) (*Prefs, error) {
	if _, p, ok := s.userFor(ctx.Context, s.d.ReadPool(), token); ok {
		return &p, nil
	}
	return nil, api.NotFound("这个链接无效")
}
func (s *Service) Unsubscribe(ctx *app.Ctx, token string) (*Prefs, error) {
	var out Prefs
	return &out, s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		id, p, ok := s.userFor(txCtx, tx, token)
		if !ok {
			return api.NotFound("这个链接无效")
		}
		if p.Accepts {
			if err := db.Exec(txCtx, tx, `UPDATE users SET accepts_announcements=0 WHERE id=?`, id); err != nil {
				return err
			}
		}
		p.Accepts, out = false, p
		return nil
	})
}
func (s *Service) MyPrefs(ctx *app.Ctx) (*Prefs, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	var acc int
	err = s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT accepts_announcements FROM users WHERE id=?`, v.ID).Scan(&acc)
	return &Prefs{Accepts: acc == 1}, err
}
func (s *Service) SetMyPrefs(ctx *app.Ctx, accepts bool) (*Prefs, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	return &Prefs{Accepts: accepts}, s.d.ExecTx(ctx.Context, `UPDATE users SET accepts_announcements=? WHERE id=?`, db.BoolInt(accepts), v.ID)
}
func (s *Service) OneClick(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Unsubscribe(&app.Ctx{Context: r.Context()}, strings.TrimSpace(r.PathValue("token"))); err != nil {
		http.Error(w, "这个链接无效", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("已退订活动通知\n"))
}
func (s *Service) authKind(ctx *app.Ctx, key string) (Kind, error) {
	k, ok := s.kinds[key]
	if !ok {
		return Kind{}, api.NotFound("没有这类内容")
	}
	v, err := api.RequireLogin(ctx)
	if err != nil || k.CanSend == nil || !k.CanSend(v) {
		return Kind{}, api.ErrOr(err, api.Forbidden())
	}
	return k, nil
}
func recipients(ctx context.Context, q db.DBTX, sjtuOnly bool) ([]recipient, error) {
	return db.QueryAll(ctx, q, func(r db.Scanner) (rec recipient, err error) {
		return rec, r.Scan(&rec.id, &rec.name, &rec.email)
	}, `SELECT id, nickname, email FROM users WHERE is_active=1 AND accepts_announcements=1 AND email_verified_at IS NOT NULL AND email<>''`+api.If(sjtuOnly, ` AND is_sjtu=1`, ``)+` ORDER BY id`)
}
func history(ctx context.Context, q db.DBTX, kind string, id int64) ([]HistoryItem, error) {
	return db.QueryAll(ctx, q, func(r db.Scanner) (h HistoryItem, err error) {
		w, created := 0, ""
		err = r.Scan(&h.ID, &h.Audience, &h.Subject, &h.RecipientCount, &w, &created)
		h.Waiting, h.CreatedAt = w == 1, db.MustTime(created)
		return h, err
	}, `SELECT id, audience, subject, recipient_count, waits_for_publish, created_at FROM broadcasts WHERE kind=? AND object_id=? ORDER BY created_at DESC, id DESC`, kind, id)
}
func (s *Service) problem(ctx context.Context, q db.DBTX, kind string, id int64, subj *Subject, now time.Time) (string, error) {
	if !subj.Live && subj.GoLiveAt == nil {
		return "发布之后才能通知全体成员。", nil
	}
	st, waiting, recent := db.NewStep(ctx, q), 0, ""
	st.Count(&waiting, `SELECT COUNT(*) FROM broadcasts WHERE kind=? AND object_id=? AND waits_for_publish=1`, kind, id)
	st.Scan(`SELECT COALESCE(MAX(created_at), '') FROM broadcasts WHERE kind=? AND object_id=? AND audience='everyone' AND created_at>=?`, []any{kind, id, db.FormatUTC(now.Add(-EveryoneGap))}, &recent)
	switch {
	case st.Err != nil:
		return "", st.Err
	case waiting > 0:
		return "已经安排在上线时通知全体成员，到时会发出，不用再安排。", nil
	case recent != "":
		return fmt.Sprintf("%s 刚通知过全体成员，%d 分钟内不再发。", db.MustTime(recent).In(shanghai).Format("15:04"), int(EveryoneGap.Minutes())), nil
	case s.mailReady != nil && !s.mailReady():
		return "还没有配置邮件（全站设置里的 SMTP），发不出去。", nil
	}
	return "", nil
}
func SendWaiting(ctx context.Context, tx *db.Tx, kind string, id int64, now time.Time) (bool, error) {
	ids, err := db.QueryCol[int64](ctx, tx, `UPDATE broadcasts SET waits_for_publish=0 WHERE kind=? AND object_id=? AND waits_for_publish=1 RETURNING id`, kind, id)
	for _, bid := range ids {
		db.Run(&err, func() error {
			raw, _ := json.Marshal(map[string]int64{"broadcast_id": bid})
			_, err := jobs.Enqueue(ctx, tx, jobs.Job{Kind: JobDeliver, Lane: jobs.LaneDefault, Args: string(raw)}, now)
			return err
		})
	}
	return len(ids) > 0, err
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
			kind, id, before, delivered := "", int64(0), 0, sql.NullString{}
			err := tx.QueryRowContext(txCtx, `SELECT kind, object_id, before_count, delivered_at FROM broadcasts WHERE id=?`, args.BroadcastID).Scan(&kind, &id, &before, &delivered)
			if errors.Is(err, sql.ErrNoRows) || delivered.Valid || err != nil {
				return api.If(errors.Is(err, sql.ErrNoRows) || delivered.Valid, nil, err)
			}
			k, ok := s.kinds[kind]
			if !ok {
				return api.NotFound("没有这类内容")
			}
			subj, err := k.Load(txCtx, tx, id)
			if err != nil || subj == nil {
				return err
			}
			now, base, people, sent := time.Now().UTC(), mail.Letter{}, []recipient(nil), 0
			db.Assign(&err, &base, func() (mail.Letter, error) { return k.Letter(txCtx, tx, id, "", now) })
			db.Assign(&err, &people, func() ([]recipient, error) { return recipients(txCtx, tx, subj.SJTUOnly) })
			if err != nil {
				return err
			}
			base.Notice = RepeatNotice(k.Noun, subj.Title, before)
			for _, p := range people {
				l := base
				l.Unsubscribe = s.UnsubscribeURL(p.id)
				n, err := mail.Send(txCtx, tx, nil, s.siteURL, l, []mail.Person{{Address: p.email, Name: p.name}}, now)
				if err != nil {
					return err
				}
				sent += n
			}
			return db.Exec(txCtx, tx, `UPDATE broadcasts SET recipient_count=?, delivered_at=? WHERE id=?`, sent, db.FormatUTC(now), args.BroadcastID)
		})
	}
}
func HistoryCounts(ctx context.Context, q db.DBTX, kind string) (map[int64]map[string]int, error) {
	counts := map[int64]map[string]int{}
	_, err := db.QueryAll(ctx, q, func(r db.Scanner) (id int64, err error) {
		aud, cnt := "", 0
		err = r.Scan(&id, &aud, &cnt)
		if counts[id] == nil {
			counts[id] = map[string]int{}
		}
		counts[id][aud] = cnt
		return id, err
	}, `SELECT object_id, audience, COUNT(*) FROM broadcasts WHERE kind=? AND waits_for_publish=0 GROUP BY object_id, audience`, kind)
	return counts, err
}
func inlineArt(body string) string {
	for cid, raw := range mail.Art() {
		body = strings.ReplaceAll(body, "cid:"+cid, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(raw))
	}
	return body
}
func (s *Service) makeNoticeDraft(ctx *app.Ctx, q db.DBTX, kind string, id int64, audience, note string, expires int64, publishing ...bool) (*noticeDraft, error) {
	k, err := s.authKind(ctx, kind)
	if err != nil {
		return nil, err
	}
	if audience == "" || audience == "all" || audience == Everyone {
		audience = "all"
	} else if audience != Participants {
		return nil, api.FieldErr("audience", "收件人范围不对。")
	}
	note = strings.TrimSpace(note)
	fe := api.FieldErrors{}
	if fe.AddIf(utf8.RuneCountInString(note) > NoteMax, "note", fmt.Sprintf("说明最多 %d 字。", NoteMax)) || fe.AddIf(audience == "all" && note != "", "note", "通知全体成员不使用管理员说明。") {
		return nil, fe.Err()
	}
	rawSubj, err := k.Load(ctx.Context, q, id)
	subject, err := api.Require(rawSubj, err, "内容不存在")
	if err != nil {
		return nil, err
	}
	isPub := len(publishing) > 0 && publishing[0]
	if isPub {
		cp := *subject
		cp.Live, cp.GoLiveAt = true, nil
		subject = &cp
	}
	now := ctx.Now().UTC()
	draft := &noticeDraft{subject: subject, note: note}
	draft.preview.ObjectTitle, draft.preview.SJTUOnly, draft.preview.Audience, draft.preview.NoteMax = subject.Title, subject.SJTUOnly, audience, NoteMax
	if audience == Participants {
		draft.preview.StartsAt, draft.preview.MovedFrom = subject.StartsAt, subject.MovedFrom
		if k.Participants == nil {
			return nil, api.NotFound("这类内容没有参与者通知")
		}
		part, err := k.Participants(ctx.Context, q, id, note, now)
		if err != nil {
			return nil, err
		}
		draft.letter, draft.people, draft.preview.Problem = part.Letter, mail.People(part.People), part.Problem
		if s.mailReady != nil && !s.mailReady() && draft.preview.Problem == "" {
			draft.preview.Problem = "还没有配置邮件（全站设置里的 SMTP），发不出去。"
		}
	} else {
		var people []recipient
		db.Assign(&err, &draft.preview.Problem, func() (string, error) { return s.problem(ctx.Context, q, kind, id, subject, now) })
		db.Assign(&err, &people, func() ([]recipient, error) { return recipients(ctx.Context, q, subject.SJTUOnly) })
		db.Assign(&err, &draft.letter, func() (mail.Letter, error) { return k.Letter(ctx.Context, q, id, "", now) })
		if err != nil {
			return nil, err
		}
		for _, p := range people {
			draft.people = append(draft.people, mail.Person{Address: p.email, Name: p.name})
		}
		draft.preview.WillWait = !subject.Live && subject.GoLiveAt != nil
	}
	var name string
	db.Assign(&err, &draft.before, func() (int, error) {
		return db.Count(ctx.Context, q, `SELECT COUNT(*) FROM broadcasts WHERE kind=? AND object_id=?`, kind, id)
	})
	db.Assign(&err, &draft.preview.History, func() ([]HistoryItem, error) { return history(ctx.Context, q, kind, id) })
	db.Run(&err, func() error {
		return q.QueryRowContext(ctx.Context, `SELECT nickname FROM users WHERE id=?`, ctx.Viewer.ID).Scan(&name)
	})
	if err != nil {
		return nil, err
	}
	draft.letter.Notice = RepeatNotice(k.Noun, subject.Title, draft.before)
	draft.preview.Recipients, draft.preview.Subject = len(draft.people), draft.letter.Subject
	personal := draft.letter
	if audience == "all" {
		personal.Unsubscribe = s.UnsubscribeURL(ctx.Viewer.ID)
	}
	draft.preview.BodyText = personal.Text(name, s.siteURL, now)
	if draft.preview.BodyHTML, err = personal.HTML(name, s.siteURL, now); err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(struct {
		Actor, ID, Expires        int64
		Kind, Audience, Note, Day string
		Letter                    mail.Letter
		People                    []mail.Person
		Before                    int
		Waiting, Publishing       bool
	}{ctx.Viewer.ID, id, expires, kind, audience, note, now.In(shanghai).Format("2006-01-02"), draft.letter, draft.people, draft.before, draft.preview.WillWait, isPub})
	mac := hmac.New(sha256.New, []byte(s.signingKey))
	_, _ = mac.Write(payload)
	draft.preview.PreviewVersion = strconv.FormatInt(expires, 10) + "." + hex.EncodeToString(mac.Sum(nil))
	qv := url.Values{"to": {audience}, "note": {note}, "version": {draft.preview.PreviewVersion}}
	if isPub {
		qv.Set("publishing", "1")
	}
	draft.preview.PreviewURL = "/api/admin/announce/" + url.PathEscape(kind) + "/" + strconv.FormatInt(id, 10) + "/preview?" + qv.Encode()
	return draft, nil
}
func (s *Service) preview(ctx *app.Ctx, kind string, id int64, audience, note string, pub bool) (*NoticePreview, error) {
	q, err := s.d.ReadPool().BeginTx(ctx.Context, nil)
	if err != nil {
		return nil, err
	}
	defer q.Rollback()
	draft, err := s.makeNoticeDraft(ctx, q, kind, id, audience, note, ctx.Now().Add(15*time.Minute).Unix(), pub)
	if err != nil {
		return nil, err
	}
	return &draft.preview, nil
}
func (s *Service) PreviewNotice(ctx *app.Ctx, kind string, id int64, audience, note string) (*NoticePreview, error) {
	return s.preview(ctx, kind, id, audience, note, false)
}
func (s *Service) PreviewAfterPublish(ctx *app.Ctx, kind string, id int64) (*NoticePreview, error) {
	return s.preview(ctx, kind, id, "all", "", true)
}
func parsePreviewExpires(version string, now time.Time, msg string) (int64, error) {
	parts := strings.Split(version, ".")
	if len(parts) != 2 {
		return 0, api.NewErr(409, "stale_preview", msg)
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || exp <= now.Unix() || exp > now.Add(15*time.Minute).Unix() {
		return 0, api.NewErr(409, "stale_preview", msg)
	}
	return exp, nil
}
func (s *Service) SendPreviewed(ctx *app.Ctx, kind string, id int64, audience, note, version string) (*Result, error) {
	exp, err := parsePreviewExpires(version, ctx.Now(), "通知预览已失效，请重新打开预览。")
	if err != nil {
		return nil, err
	}
	var res Result
	return &res, s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		return s.sendNoticeTx(ctx, txCtx, tx, kind, id, audience, note, version, exp, false, &res)
	})
}
func (s *Service) SendAfterPublish(ctx *app.Ctx, txCtx context.Context, tx *db.Tx, kind string, id int64, version string) (*Result, error) {
	exp, err := parsePreviewExpires(version, ctx.Now(), "通知预览已失效，请重新打开发布页。")
	if err != nil {
		return nil, err
	}
	var res Result
	return &res, s.sendNoticeTx(ctx, txCtx, tx, kind, id, "all", "", version, exp, true, &res)
}
func (s *Service) sendNoticeTx(ctx *app.Ctx, txCtx context.Context, tx *db.Tx, kind string, id int64, audience, note, version string, expires int64, publishing bool, result *Result) error {
	var ck api.Check
	snap := *ctx
	snap.Context = txCtx
	draft, err := s.makeNoticeDraft(&snap, tx, kind, id, audience, note, expires, publishing)
	if ck.Set(err) || ck.If(!hmac.Equal([]byte(draft.preview.PreviewVersion), []byte(version)), api.NewErr(409, "stale_preview", "通知内容或收件人有变化，请重新打开预览。")) || ck.If(draft.preview.Problem != "", refuse(draft.preview.Problem)) || ck.If(len(draft.people) == 0, refuse("没有可收信的人。")) {
		return ck.Err
	}
	storedAud, now, deliveredRecs := api.If(draft.preview.Audience == Participants, Participants, Everyone), ctx.Now().UTC(), api.If(draft.preview.WillWait, 0, len(draft.people))
	bid, err := db.InsertID(txCtx, tx, `INSERT INTO broadcasts (kind, object_id, audience, before_count, note, subject, sent_by, recipient_count, waits_for_publish, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, kind, id, storedAud, draft.before, draft.note, draft.letter.Subject, ctx.Viewer.ID, deliveredRecs, db.BoolInt(draft.preview.WillWait), db.FormatUTC(now))
	if err != nil {
		return err
	}
	if !draft.preview.WillWait {
		for _, person := range draft.people {
			letter := draft.letter
			if storedAud == Everyone {
				var uid int64
				if err := tx.QueryRowContext(txCtx, `SELECT id FROM users WHERE email=?`, person.Address).Scan(&uid); err != nil {
					return err
				}
				letter.Unsubscribe = s.UnsubscribeURL(uid)
			}
			if _, err := mail.Send(txCtx, tx, nil, s.siteURL, letter, []mail.Person{person}, now); err != nil {
				return err
			}
		}
		if err := db.Exec(txCtx, tx, `UPDATE broadcasts SET delivered_at=? WHERE id=?`, db.FormatUTC(now), bid); err != nil {
			return err
		}
	}
	if storedAud == Participants && s.kinds[kind].ParticipantsSent != nil {
		if err := s.kinds[kind].ParticipantsSent(txCtx, tx, id); err != nil {
			return err
		}
	}
	*result = Result{BroadcastID: bid, Recipients: len(draft.people), Waiting: draft.preview.WillWait}
	return api.Audit(txCtx, tx, ctx.Viewer.ID, kind+"s.announce", kind, id, map[string]any{"recipients": len(draft.people), "audience": storedAud, "on_publish": draft.preview.WillWait, "before": draft.before}, now)
}
func setPreviewHeaders(w http.ResponseWriter, csp string) {
	api.SetHeaders(w, "Cache-Control", "no-store", "X-Content-Type-Options", "nosniff", "Referrer-Policy", "no-referrer", "X-Frame-Options", "SAMEORIGIN", "Content-Security-Policy", csp)
}
func (s *Service) NoticeDocument(w http.ResponseWriter, r *http.Request) {
	setPreviewHeaders(w, frozenMailCSP)
	if s.viewers == nil {
		http.Error(w, "暂时无法预览通知。", http.StatusServiceUnavailable)
		return
	}
	sess, err := auth.NewStore(s.d, nil).Lookup(r.Context(), auth.TokenFromRequest(r))
	if err != nil || sess == nil {
		if err != nil {
			http.Error(w, "暂时无法预览通知。", http.StatusInternalServerError)
		} else {
			http.NotFound(w, r)
		}
		return
	}
	viewer, err := s.viewers(r.Context(), sess.UserID)
	if err != nil {
		http.Error(w, "暂时无法预览通知。", http.StatusInternalServerError)
		return
	}
	id, idErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	version := r.URL.Query().Get("version")
	if viewer == nil || viewer.Disabled || idErr != nil || id <= 0 || len(strings.Split(version, ".")) != 2 {
		http.NotFound(w, r)
		return
	}
	ctx := &app.Ctx{Context: r.Context(), Viewer: viewer}
	expires, err := parsePreviewExpires(version, ctx.Now(), "")
	if err != nil {
		http.Error(w, "通知预览已失效，请刷新预览。", http.StatusConflict)
		return
	}
	q, err := s.d.ReadPool().BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "暂时无法预览通知。", http.StatusInternalServerError)
		return
	}
	defer q.Rollback()
	draft, err := s.makeNoticeDraft(ctx, q, r.PathValue("kind"), id, r.URL.Query().Get("to"), r.URL.Query().Get("note"), expires, r.URL.Query().Get("publishing") == "1")
	if err != nil {
		var ae *api.Error
		if errors.As(err, &ae) && (ae.Status == 401 || ae.Status == 403 || ae.Status == 404) {
			http.NotFound(w, r)
		} else {
			http.Error(w, "暂时无法预览通知。", http.StatusInternalServerError)
		}
		return
	}
	if draft.preview.PreviewVersion != version {
		http.Error(w, "通知内容或收件人有变化，请刷新预览。", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(inlineArt(draft.preview.BodyHTML)))
}
func (s *Service) frozenPreviewBody(r *http.Request) (string, error) {
	sess, err := auth.NewStore(s.d, nil).Lookup(r.Context(), auth.TokenFromRequest(r))
	if err != nil || sess == nil {
		return "", api.ErrOr(err, errHeldPreviewMissing)
	}
	var active int
	if err := s.d.ReadPool().QueryRowContext(r.Context(), "SELECT is_active FROM users WHERE id=?", sess.UserID).Scan(&active); err != nil || active != 1 {
		return "", api.If(errors.Is(err, sql.ErrNoRows) || err == nil, errHeldPreviewMissing, err)
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return "", errHeldPreviewMissing
	}
	var frozen, recs, stamp string
	if err := s.d.ReadPool().QueryRowContext(r.Context(), `SELECT letter, recipients, created_at FROM held_letters WHERE id=? AND batch=? AND actor_id=?`, id, r.PathValue("batch"), sess.UserID).Scan(&frozen, &recs, &stamp); err != nil {
		return "", api.If(errors.Is(err, sql.ErrNoRows), errHeldPreviewMissing, err)
	}
	var letter mail.Letter
	if err := json.Unmarshal([]byte(frozen), &letter); err != nil {
		return "", err
	}
	ps, created, err := mail.ParseRecipients(recs), time.Time{}, error(nil)
	if created, err = db.ParseUTC(stamp); err != nil {
		return "", err
	}
	name := ""
	if len(ps) > 0 {
		name = ps[0].Name
	}
	body, err := letter.HTML(name, s.siteURL, api.If(created.IsZero(), time.Now().UTC(), created))
	return inlineArt(body), err
}
func (s *Service) serveFrozenPreview(w http.ResponseWriter, r *http.Request, legacy bool) {
	setPreviewHeaders(w, frozenMailCSP)
	body, err := s.frozenPreviewBody(r)
	if errors.Is(err, errHeldPreviewMissing) {
		if legacy {
			w.Header().Set("Content-Security-Policy", frozenErrorCSP)
			api.LegacyErrorPage(w, http.StatusNotFound)
		} else {
			http.NotFound(w, r)
		}
		return
	}
	if err != nil {
		http.Error(w, "暂时无法打开信件。", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(body))
}
func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/letters", api.Member, func(ctx *app.Ctx, _ struct{}) (out struct {
		Batches []WaitingBatch `json:"batches"`
	}, err error) {
		out.Batches, err = m.svc.Waiting(ctx)
		return
	})
	api.Get(r, "/api/letters/{batch}", api.Member, func(ctx *app.Ctx, in struct {
		Batch string `path:"batch"`
	}) (*HeldBatch, error) {
		return m.svc.Held(ctx, in.Batch)
	})
	api.Raw(r, http.MethodGet, "/api/letters/{batch}/{id}/preview", nil, m.svc.HeldPreview)
	api.Raw(r, http.MethodGet, "/letters/{batch}/{id}/{$}", nil, m.svc.LegacyHeldPreview)
	api.Post(r, "/api/letters/{batch}", api.Member, func(ctx *app.Ctx, in struct {
		Batch string   `path:"batch"`
		Send  []api.ID `json:"send"`
		Skip  bool     `json:"skip"`
	}) (*DecideResult, error) {
		ids := make([]int64, len(in.Send))
		for i, id := range in.Send {
			ids[i] = int64(id)
		}
		return m.svc.DecideHeld(ctx, in.Batch, ids, in.Skip)
	}, api.NoLimit("只处理自己的批次，每封只认领一次"))
	api.Get(r, "/api/admin/announce/{kind}/{id}", api.Member, func(ctx *app.Ctx, in struct {
		Kind string `path:"kind"`
		ID   api.ID `path:"id"`
		To   string `query:"to"`
		Note string `query:"note"`
	}) (*NoticePreview, error) {
		return m.svc.PreviewNotice(ctx, in.Kind, int64(in.ID), in.To, in.Note)
	})
	api.Raw(r, http.MethodGet, "/api/admin/announce/{kind}/{id}/preview", nil, m.svc.NoticeDocument)
	api.Post(r, "/api/admin/announce/{kind}/{id}/confirm", api.Member, func(ctx *app.Ctx, in struct {
		Kind           string `path:"kind"`
		ID             api.ID `path:"id"`
		To             string `query:"to"`
		Audience       string `json:"audience"`
		Note           string `json:"note"`
		PreviewVersion string `json:"preview_version"`
	}) (*Result, error) {
		if in.Audience != "" && in.To != "" && in.Audience != in.To {
			return nil, api.FieldErr("audience", "收件人范围不一致。")
		}
		return m.svc.SendPreviewed(ctx, in.Kind, int64(in.ID), api.If(in.Audience != "", in.Audience, in.To), in.Note, in.PreviewVersion)
	}, api.NoLimit("已预览确认，事务内复核冻结内容和收件人"))
	api.Get(r, "/api/announcements/unsubscribe/{token}", api.Public, func(ctx *app.Ctx, in tokenIn) (*Prefs, error) { return m.svc.UnsubscribeInfo(ctx, in.Token) }, api.Limit(api.RLUnsubscribe))
	api.Post(r, "/api/announcements/unsubscribe/{token}", api.Public, func(ctx *app.Ctx, in tokenIn) (*Prefs, error) { return m.svc.Unsubscribe(ctx, in.Token) }, api.Limit(api.RLUnsubscribe))
	api.Get(r, "/api/me/announcements", api.Member, func(ctx *app.Ctx, _ struct{}) (*Prefs, error) { return m.svc.MyPrefs(ctx) })
	api.Post(r, "/api/me/announcements", api.Member, func(ctx *app.Ctx, in struct {
		Accepts bool `json:"accepts"`
	}) (*Prefs, error) {
		return m.svc.SetMyPrefs(ctx, in.Accepts)
	}, api.NoLimit("改自己的一个开关，幂等"))
	api.Raw(r, http.MethodPost, "/unsubscribe/{token}/{$}", []api.LimitDecl{api.RLUnsubscribe}, m.svc.OneClick)
}
