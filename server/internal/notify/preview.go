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
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/outbox"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
)

const (
	frozenMailCSP  = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'self'; base-uri 'none'; form-action 'none'; sandbox"
	frozenErrorCSP = "default-src 'none'; script-src 'none'; style-src 'self'; img-src 'self' data:; font-src 'self'; frame-ancestors 'self'; base-uri 'none'; form-action 'self'"
)

var errHeldPreviewMissing = errors.New("frozen letter not found")

type (
	Module        struct{ svc *Service }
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
)

func NewModule(svc *Service) *Module { return &Module{svc: svc} }

func inlineArt(body string) string {
	for cid, raw := range mail.Art() {
		body = strings.ReplaceAll(body, "cid:"+cid, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(raw))
	}
	return body
}

func (s *Service) makeNoticeDraft(ctx *app.Ctx, q db.DBTX, kind string, id int64, audience, note string, expires int64, publishing ...bool) (*noticeDraft, error) {
	k, err := s.kindFor(kind)
	if err != nil {
		return nil, err
	}
	if err := s.require(ctx, k); err != nil {
		return nil, err
	}
	switch audience {
	case "", "all", Everyone:
		audience = "all"
	case Participants:
	default:
		return nil, api.InvalidFields(map[string][]string{"audience": {"收件人范围不对。"}})
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > NoteMax {
		return nil, api.InvalidFields(map[string][]string{"note": {fmt.Sprintf("说明最多 %d 字。", NoteMax)}})
	}
	if audience == "all" && note != "" {
		return nil, api.InvalidFields(map[string][]string{"note": {"通知全体成员不使用管理员说明。"}})
	}
	subject, err := k.Load(ctx.Context, q, id)
	if err != nil || subject == nil {
		if err == nil {
			err = api.NotFound("内容不存在")
		}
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
		if draft.preview.Problem, err = s.problem(ctx.Context, q, kind, id, subject, now); err != nil {
			return nil, err
		}
		people, err := recipients(ctx.Context, q, subject.SJTUOnly)
		if err != nil {
			return nil, err
		}
		for _, p := range people {
			draft.people = append(draft.people, mail.Person{Address: p.email, Name: p.name})
		}
		if draft.letter, err = k.Letter(ctx.Context, q, id, "", now); err != nil {
			return nil, err
		}
		draft.preview.WillWait = !subject.Live && subject.GoLiveAt != nil
	}
	if draft.before, err = countBefore(ctx.Context, q, kind, id); err != nil {
		return nil, err
	}
	draft.letter.Notice = RepeatNotice(k.Noun, subject.Title, draft.before)
	draft.preview.Recipients, draft.preview.Subject = len(draft.people), draft.letter.Subject
	if draft.preview.History, err = history(ctx.Context, q, kind, id); err != nil {
		return nil, err
	}
	var name string
	if err := q.QueryRowContext(ctx.Context, `SELECT nickname FROM users WHERE id=?`, ctx.Viewer.ID).Scan(&name); err != nil {
		return nil, err
	}
	personal := draft.letter
	if audience == "all" {
		personal.Unsubscribe = s.UnsubscribeURL(ctx.Viewer.ID)
	}
	draft.preview.BodyText = personal.Text(name, s.siteURL, now)
	if draft.preview.BodyHTML, err = personal.HTML(name, s.siteURL, now); err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(struct {
		Actor      int64
		Kind       string
		ID         int64
		Audience   string
		Note       string
		Letter     mail.Letter
		People     []mail.Person
		Before     int
		Waiting    bool
		Day        string
		Expires    int64
		Publishing bool
	}{ctx.Viewer.ID, kind, id, audience, note, draft.letter, draft.people, draft.before, draft.preview.WillWait, now.In(shanghai).Format("2006-01-02"), expires, isPub})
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

func (s *Service) PreviewNotice(ctx *app.Ctx, kind string, id int64, audience, note string) (*NoticePreview, error) {
	q, err := s.d.ReadPool().BeginTx(ctx.Context, nil)
	if err != nil {
		return nil, err
	}
	defer q.Rollback()
	draft, err := s.makeNoticeDraft(ctx, q, kind, id, audience, note, ctx.Now().Add(15*time.Minute).Unix())
	if err != nil {
		return nil, err
	}
	return &draft.preview, nil
}

func (s *Service) PreviewAfterPublish(ctx *app.Ctx, kind string, id int64) (*NoticePreview, error) {
	q, err := s.d.ReadPool().BeginTx(ctx.Context, nil)
	if err != nil {
		return nil, err
	}
	defer q.Rollback()
	draft, err := s.makeNoticeDraft(ctx, q, kind, id, "all", "", ctx.Now().Add(15*time.Minute).Unix(), true)
	if err != nil {
		return nil, err
	}
	return &draft.preview, nil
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
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		return s.sendNoticeTx(ctx, txCtx, tx, kind, id, audience, note, version, exp, false, &res)
	})
	return &res, err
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
	snap := *ctx
	snap.Context = txCtx
	draft, err := s.makeNoticeDraft(&snap, tx, kind, id, audience, note, expires, publishing)
	if err != nil {
		return err
	}
	if !hmac.Equal([]byte(draft.preview.PreviewVersion), []byte(version)) {
		return api.NewErr(409, "stale_preview", "通知内容或收件人有变化，请重新打开预览。")
	}
	if draft.preview.Problem != "" {
		return refuse(draft.preview.Problem)
	}
	if len(draft.people) == 0 {
		return refuse("没有可收信的人。")
	}
	storedAud := Everyone
	if draft.preview.Audience == Participants {
		storedAud = Participants
	}
	now := ctx.Now().UTC()
	deliveredRecs := len(draft.people)
	if draft.preview.WillWait {
		deliveredRecs = 0
	}
	row, err := tx.ExecContext(txCtx, `INSERT INTO broadcasts (kind, object_id, audience, before_count, note, subject, sent_by, recipient_count, waits_for_publish, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		kind, id, storedAud, draft.before, draft.note, draft.letter.Subject, ctx.Viewer.ID, deliveredRecs, db.BoolInt(draft.preview.WillWait), db.FormatUTC(now))
	if err != nil {
		return err
	}
	bid, err := row.LastInsertId()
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
			if _, err := outbox.Send(txCtx, tx, nil, s.siteURL, letter, []mail.Person{person}, now); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(txCtx, `UPDATE broadcasts SET delivered_at=? WHERE id=?`, db.FormatUTC(now), bid); err != nil {
			return err
		}
	}
	if storedAud == Participants {
		if k, err := s.kindFor(kind); err != nil {
			return err
		} else if k.ParticipantsSent != nil {
			if err := k.ParticipantsSent(txCtx, tx, id); err != nil {
				return err
			}
		}
	}
	if err := audit.Record(txCtx, tx, ctx.Viewer.ID, kind+"s.announce", kind, id, map[string]any{"recipients": len(draft.people), "audience": storedAud, "on_publish": draft.preview.WillWait, "before": draft.before}, now); err != nil {
		return err
	}
	*result = Result{BroadcastID: bid, Recipients: len(draft.people), Waiting: draft.preview.WillWait}
	return nil
}

func setPreviewHeaders(w http.ResponseWriter, csp string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("Content-Security-Policy", csp)
}

func (s *Service) NoticeDocument(w http.ResponseWriter, r *http.Request) {
	setPreviewHeaders(w, frozenMailCSP)
	if s.viewers == nil {
		http.Error(w, "暂时无法预览通知。", http.StatusServiceUnavailable)
		return
	}
	sess, err := auth.NewStore(s.d, nil).Lookup(r.Context(), auth.TokenFromRequest(r))
	if err != nil {
		http.Error(w, "暂时无法预览通知。", http.StatusInternalServerError)
		return
	}
	if sess == nil {
		http.NotFound(w, r)
		return
	}
	viewer, err := s.viewers(r.Context(), sess.UserID)
	if err != nil {
		http.Error(w, "暂时无法预览通知。", http.StatusInternalServerError)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if viewer == nil || viewer.Disabled || err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	version := r.URL.Query().Get("version")
	parts := strings.Split(version, ".")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	ctx := &app.Ctx{Context: r.Context(), Viewer: viewer}
	expires, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || expires <= ctx.Now().Unix() || expires > ctx.Now().Add(15*time.Minute).Unix() {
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
			return
		}
		http.Error(w, "暂时无法预览通知。", http.StatusInternalServerError)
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
		if err == nil {
			err = errHeldPreviewMissing
		}
		return "", err
	}
	var active int
	err = s.d.ReadPool().QueryRowContext(r.Context(), "SELECT is_active FROM users WHERE id=?", sess.UserID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && active != 1) {
		return "", errHeldPreviewMissing
	}
	if err != nil {
		return "", err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return "", errHeldPreviewMissing
	}
	var frozen, recs, stamp string
	err = s.d.ReadPool().QueryRowContext(r.Context(), `SELECT letter, recipients, created_at FROM held_letters WHERE id=? AND batch=? AND actor_id=?`, id, r.PathValue("batch"), sess.UserID).Scan(&frozen, &recs, &stamp)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errHeldPreviewMissing
	}
	if err != nil {
		return "", err
	}
	var letter mail.Letter
	if err := json.Unmarshal([]byte(frozen), &letter); err != nil {
		return "", err
	}
	name := ""
	if ps := parseRecipients(recs); len(ps) > 0 {
		name = ps[0].Name
	}
	created, err := db.ParseUTC(stamp)
	if err != nil {
		return "", err
	}
	if created.IsZero() {
		created = time.Now().UTC()
	}
	body, err := letter.HTML(name, s.siteURL, created)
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

func (s *Service) HeldPreview(w http.ResponseWriter, r *http.Request) {
	s.serveFrozenPreview(w, r, false)
}
func (s *Service) LegacyHeldPreview(w http.ResponseWriter, r *http.Request) {
	s.serveFrozenPreview(w, r, true)
}
func (s *Service) MissingLegacyLetterPreview(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", frozenErrorCSP)
	api.LegacyErrorPage(w, http.StatusNotFound)
}

type announceIn struct {
	Kind string `path:"kind"`
	ID   api.ID `path:"id"`
	To   string `query:"to"`
	Note string `query:"note"`
}
type tokenIn struct {
	Token string `path:"token"`
}

func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/letters", api.Member, func(ctx *app.Ctx, _ struct{}) (struct {
		Batches []WaitingBatch `json:"batches"`
	}, error) {
		b, err := m.svc.Waiting(ctx)
		return struct {
			Batches []WaitingBatch `json:"batches"`
		}{Batches: b}, err
	})
	api.Get(r, "/api/letters/{batch}", api.Member, func(ctx *app.Ctx, in struct {
		Batch string `path:"batch"`
	}) (*HeldBatch, error) {
		return m.svc.Held(ctx, in.Batch)
	})
	api.Raw(r, http.MethodGet, "/api/letters/{batch}/{id}/preview", nil, m.svc.HeldPreview)
	api.Raw(r, http.MethodGet, "/letters/{batch}/{id}/{$}", nil, m.svc.LegacyHeldPreview)
	api.Raw(r, http.MethodGet, "/admin/letters/{batch}/{id}/{$}", nil, m.svc.MissingLegacyLetterPreview)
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

	api.Get(r, "/api/admin/announce/{kind}/{id}", api.Member, func(ctx *app.Ctx, in announceIn) (*NoticePreview, error) {
		return m.svc.PreviewNotice(ctx, in.Kind, int64(in.ID), in.To, in.Note)
	})
	api.Raw(r, http.MethodGet, "/api/admin/announce/{kind}/{id}/preview", nil, m.svc.NoticeDocument)
	api.Post(r, "/api/admin/announce/{kind}/{id}", api.Member, func(ctx *app.Ctx, in announceIn) (*Result, error) {
		return m.svc.Announce(ctx, in.Kind, int64(in.ID))
	}, api.NoLimit("同一件事 30 分钟冷却，服务里数"))
	api.Post(r, "/api/admin/announce/{kind}/{id}/confirm", api.Member, func(ctx *app.Ctx, in struct {
		Kind           string `path:"kind"`
		ID             api.ID `path:"id"`
		To             string `query:"to"`
		Audience       string `json:"audience"`
		Note           string `json:"note"`
		PreviewVersion string `json:"preview_version"`
	}) (*Result, error) {
		if in.Audience != "" && in.To != "" && in.Audience != in.To {
			return nil, api.InvalidFields(map[string][]string{"audience": {"收件人范围不一致。"}})
		}
		aud := in.Audience
		if aud == "" {
			aud = in.To
		}
		return m.svc.SendPreviewed(ctx, in.Kind, int64(in.ID), aud, in.Note, in.PreviewVersion)
	}, api.NoLimit("已预览确认，事务内复核冻结内容和收件人"))

	api.Get(r, "/api/announcements/unsubscribe/{token}", api.Public, func(ctx *app.Ctx, in tokenIn) (*Prefs, error) {
		return m.svc.UnsubscribeInfo(ctx, in.Token)
	}, api.Limit(ratelimit.Unsubscribe))
	api.Post(r, "/api/announcements/unsubscribe/{token}", api.Public, func(ctx *app.Ctx, in tokenIn) (*Prefs, error) {
		return m.svc.Unsubscribe(ctx, in.Token)
	}, api.Limit(ratelimit.Unsubscribe))
	api.Get(r, "/api/me/announcements", api.Member, func(ctx *app.Ctx, _ struct{}) (*Prefs, error) { return m.svc.MyPrefs(ctx) })
	api.Post(r, "/api/me/announcements", api.Member, func(ctx *app.Ctx, in struct {
		Accepts bool `json:"accepts"`
	}) (*Prefs, error) {
		return m.svc.SetMyPrefs(ctx, in.Accepts)
	}, api.NoLimit("改自己的一个开关，幂等"))
	api.Raw(r, http.MethodPost, "/unsubscribe/{token}/{$}", []ratelimit.Decl{ratelimit.Unsubscribe}, m.svc.OneClick)
}
