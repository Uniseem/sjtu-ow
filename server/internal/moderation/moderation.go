package moderation

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/outbox"
)

const (
	TargetNickname       = "nickname"
	TargetMotto          = "motto"
	TargetArticle        = "article"
	TargetTournamentDesc = "tournament_description"
	TargetPage           = "page"
	TargetImage          = "image"
	TargetComment        = "comment"

	ExcerptChars   = 2000
	ReviseMaxChars = 500
	NoteMax        = 300
	KeepDays       = 180
	PageSize       = 25

	StatusPending = "pending"
	StatusOK      = "ok"
	StatusHandled = "handled"
	StatusIgnored = "ignored"

	itemCols = `id, target_type, target_id, field, url, author_id, excerpt, full_text, text_hash, risk, categories, reason, quote, model, status, reviewed_by, reviewed_at, handling_note, checked_at, notified_at, attempts, last_error, failed_at, created_at`
)

var (
	targetLabels = map[string]string{TargetNickname: "昵称", TargetMotto: "个人宣言", TargetArticle: "文章 / 稿件", TargetTournamentDesc: "活动说明", TargetPage: "普通页面", TargetImage: "图片", TargetComment: "评论"}
	shortTypes   = map[string]bool{TargetNickname: true, TargetMotto: true, TargetComment: true}
	handleStatus = map[string]string{"ok": StatusOK, "handled": StatusHandled, "ignored": StatusIgnored}
	reviseNouns  = map[string]string{TargetArticle: "文章", TargetPage: "页面"}
)

type (
	Item struct {
		Model        string     `json:"model"`
		AuthorName   string     `json:"author_name"`
		ReviewerName string     `json:"reviewer_name"`
		ID           int64      `json:"id"`
		TargetType   string     `json:"target_type"`
		TargetLabel  string     `json:"target_label"`
		TargetID     int64      `json:"target_id"`
		Field        string     `json:"field"`
		URL          string     `json:"url"`
		AuthorID     *int64     `json:"author_id"`
		Excerpt      string     `json:"excerpt"`
		FullText     string     `json:"full_text,omitempty"`
		TextHash     string     `json:"text_hash"`
		Risk         string     `json:"risk"`
		Categories   []string   `json:"categories"`
		Reason       string     `json:"reason"`
		Quote        string     `json:"quote"`
		Status       string     `json:"status"`
		ReviewedBy   *int64     `json:"reviewed_by"`
		ReviewedAt   *time.Time `json:"reviewed_at"`
		HandlingNote string     `json:"handling_note"`
		CheckedAt    *time.Time `json:"checked_at"`
		NotifiedAt   *time.Time `json:"notified_at"`
		Attempts     int        `json:"attempts"`
		LastError    string     `json:"last_error"`
		FailedAt     *time.Time `json:"failed_at"`
		CreatedAt    time.Time  `json:"created_at"`
	}
	ListInput struct {
		All                      bool
		Status, Risk, TargetType string
		SinceDays, Page          int
	}
	ListResult struct {
		Items     []*Item `json:"items"`
		Total     int     `json:"total"`
		Page      int     `json:"page"`
		PageSize  int     `json:"page_size"`
		Enabled   bool    `json:"enabled"`
		Waiting   int     `json:"waiting"`
		Failed    int     `json:"failed"`
		LastError string  `json:"last_error"`
	}
	HistoryRow struct {
		ID        int64  `json:"id"`
		ActorName string `json:"actor_name"`
		Result    string `json:"result"`
		Note      string `json:"note"`
		CreatedAt string `json:"created_at"`
	}
	Detail struct {
		HistoryRows   []HistoryRow  `json:"history_rows"`
		Item          *Item         `json:"item"`
		AuthorFlags   int           `json:"author_flags"`
		AuthorProblem string        `json:"author_problem"`
		History       []audit.Entry `json:"history"`
	}
	Service struct {
		d       *db.DB
		siteURL string
	}
	Module struct{ svc *Service }
	ListIn struct {
		All        bool   `query:"all"`
		Status     string `query:"status"`
		Risk       string `query:"risk"`
		TargetType string `query:"target_type"`
		Since      int    `query:"since"`
		Page       int    `query:"page"`
	}
	IDIn struct {
		ID api.ID `path:"id"`
	}
	HandleIn struct {
		ClearMotto bool   `json:"clear_motto,omitempty"`
		ID         api.ID `path:"id"`
		Action     string `json:"action"`
		Note       string `json:"note"`
	}
	AskIn struct {
		ID      api.ID `path:"id"`
		Message string `json:"message"`
	}
	ItemOut struct {
		Item *Item `json:"item"`
	}
)

func (i *Item) NeedsReview() bool { return i.Status == StatusPending && i.Risk != "none" }
func NewService(d *db.DB, siteURL string) *Service {
	return &Service{d: d, siteURL: strings.TrimRight(siteURL, "/")}
}
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

func (s *Service) Enabled(ctx context.Context, q db.DBTX) bool {
	var e, c int
	return q.QueryRowContext(ctx, `SELECT moderation_enabled, moderation_configured FROM site_settings WHERE id = 1`).Scan(&e, &c) == nil && e == 1 && c == 1
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func (s *Service) Submit(ctx context.Context, targetType string, targetID int64, field, text, url string, authorID int64) error {
	text = strings.TrimSpace(text)
	if text == "" || !s.Enabled(ctx, s.d.ReadPool()) {
		return nil
	}
	sum := sha256.Sum256([]byte(text))
	digest, excerpt, full := hex.EncodeToString(sum[:]), truncate(text, ExcerptChars), text
	if shortTypes[targetType] {
		full = ""
	}
	var author any
	if authorID > 0 {
		author = authorID
	}
	now := db.FormatUTC(time.Now().UTC())
	return s.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		var existing int64
		err := tx.QueryRowContext(txCtx, `SELECT id FROM moderation_items WHERE target_type=? AND target_id=? AND field=? AND text_hash=?`, targetType, targetID, field, digest).Scan(&existing)
		if err == nil {
			_, err = tx.ExecContext(txCtx, `DELETE FROM moderation_items WHERE target_type=? AND target_id=? AND field=? AND checked_at IS NULL AND text_hash<>?`, targetType, targetID, field, digest)
			return err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var stale int64
		err = tx.QueryRowContext(txCtx, `SELECT id FROM moderation_items WHERE target_type=? AND target_id=? AND field=? AND checked_at IS NULL ORDER BY created_at DESC,id DESC LIMIT 1`, targetType, targetID, field).Scan(&stale)
		if err == nil {
			if _, err := tx.ExecContext(txCtx, `DELETE FROM moderation_items WHERE target_type=? AND target_id=? AND field=? AND checked_at IS NULL AND id<>?`, targetType, targetID, field, stale); err != nil {
				return err
			}
			_, err = tx.ExecContext(txCtx, `UPDATE moderation_items SET excerpt=?,url=?,author_id=?,full_text=?,text_hash=?,attempts=0,last_error='',failed_at=NULL WHERE id=?`, excerpt, url, author, full, digest, stale)
			return err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = tx.ExecContext(txCtx, `INSERT INTO moderation_items (target_type,target_id,field,url,author_id,excerpt,full_text,text_hash,risk,created_at) VALUES (?,?,?,?,?,?,?,?,'unknown',?)`, targetType, targetID, field, url, author, excerpt, full, digest, now)
		return err
	})
}

func requireReviewer(ctx *app.Ctx) (*app.Viewer, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	if !ctx.Viewer.HasCap(accounts.CapModerationReview) {
		return nil, api.Forbidden()
	}
	return ctx.Viewer, nil
}

func scanItem(sc db.Scanner) (*Item, error) {
	var i Item
	var author, by sql.NullInt64
	var reviewed, checked, notified, failed sql.NullString
	var cats, created string
	if err := sc.Scan(&i.ID, &i.TargetType, &i.TargetID, &i.Field, &i.URL, &author, &i.Excerpt, &i.FullText, &i.TextHash,
		&i.Risk, &cats, &i.Reason, &i.Quote, &i.Model, &i.Status, &by, &reviewed, &i.HandlingNote, &checked, &notified,
		&i.Attempts, &i.LastError, &failed, &created); err != nil {
		return nil, err
	}
	i.AuthorID, i.ReviewedBy = db.NullInt64(author), db.NullInt64(by)
	i.ReviewedAt, i.CheckedAt, i.NotifiedAt, i.FailedAt = db.NullTime(reviewed), db.NullTime(checked), db.NullTime(notified), db.NullTime(failed)
	i.CreatedAt, i.Categories, i.TargetLabel = db.MustTime(created), []string{}, targetLabels[i.TargetType]
	_ = json.Unmarshal([]byte(cats), &i.Categories)
	return &i, nil
}

func getItem(ctx context.Context, q db.DBTX, id int64) (*Item, error) {
	i, err := scanItem(q.QueryRowContext(ctx, `SELECT `+itemCols+` FROM moderation_items WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return i, err
}

func fillPeople(ctx context.Context, q db.DBTX, items []*Item) error {
	var ids []int64
	seen := map[int64]bool{}
	for _, it := range items {
		for _, id := range []*int64{it.AuthorID, it.ReviewedBy} {
			if id != nil && !seen[*id] {
				ids, seen[*id] = append(ids, *id), true
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	ph, args := db.InClause(ids)
	rows, err := q.QueryContext(ctx, `SELECT id,nickname FROM users WHERE id IN (`+ph+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	names := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return err
		}
		names[id] = name
	}
	for _, it := range items {
		if it.AuthorID != nil {
			it.AuthorName = names[*it.AuthorID]
		}
		if it.ReviewedBy != nil {
			it.ReviewerName = names[*it.ReviewedBy]
		}
	}
	return rows.Err()
}

func (s *Service) List(ctx *app.Ctx, in ListInput) (*ListResult, error) {
	if _, err := requireReviewer(ctx); err != nil {
		return nil, err
	}
	rd, status := s.d.ReadPool(), in.Status
	if status == "" && !in.All {
		status = StatusPending
	}
	where, args := []string{"risk <> 'none'"}, []any{}
	if in.SinceDays > 0 {
		where, args = append(where, "created_at >= ?"), append(args, db.FormatUTC(ctx.Now().UTC().Add(-time.Duration(in.SinceDays)*24*time.Hour)))
	}
	if status != "" {
		where, args = append(where, "status = ?"), append(args, status)
	}
	if status == StatusPending {
		where = append(where, "checked_at IS NOT NULL")
	}
	if in.Risk != "" {
		where, args = append(where, "risk = ?"), append(args, in.Risk)
	}
	if in.TargetType != "" {
		where, args = append(where, "target_type = ?"), append(args, in.TargetType)
	}
	cond := strings.Join(where, " AND ")
	res := &ListResult{Items: []*Item{}, PageSize: PageSize, Page: max(in.Page, 1), Enabled: s.Enabled(ctx.Context, rd)}
	var err error
	if res.Total, err = db.Count(ctx.Context, rd, `SELECT COUNT(*) FROM moderation_items WHERE `+cond, args...); err != nil {
		return nil, err
	}
	res.Items, err = db.QueryAll(ctx.Context, rd, func(sc db.Scanner) (*Item, error) {
		it, err := scanItem(sc)
		if it != nil {
			it.FullText = ""
		}
		return it, err
	}, `SELECT `+itemCols+` FROM moderation_items WHERE `+cond+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, append(args, PageSize, (res.Page-1)*PageSize)...)
	if err != nil {
		return nil, err
	}
	if err := fillPeople(ctx.Context, rd, res.Items); err != nil {
		return nil, err
	}
	if err := rd.QueryRowContext(ctx.Context, `SELECT COUNT(*), COALESCE(SUM(failed_at IS NOT NULL), 0) FROM moderation_items WHERE checked_at IS NULL`).Scan(&res.Waiting, &res.Failed); err != nil {
		return nil, err
	}
	if res.Failed > 0 {
		_ = rd.QueryRowContext(ctx.Context, `SELECT last_error FROM moderation_items WHERE checked_at IS NULL AND failed_at IS NOT NULL ORDER BY failed_at DESC LIMIT 1`).Scan(&res.LastError)
	}
	return res, nil
}

func authorProblem(ctx context.Context, q db.DBTX, i *Item) (string, error) {
	if i.AuthorID == nil {
		return "这条内容没有作者（系统内容，或作者已注销），不能发信。", nil
	}
	var active int
	var email string
	if err := q.QueryRowContext(ctx, `SELECT is_active, email FROM users WHERE id = ?`, *i.AuthorID).Scan(&active, &email); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "这条内容没有作者（系统内容，或作者已注销），不能发信。", nil
		}
		return "", err
	}
	if active != 1 {
		return "作者的账号已停用，不能发信。", nil
	}
	if strings.HasSuffix(email, ".invalid") || email == "" {
		return "作者没有邮箱，不能发信。", nil
	}
	return "", nil
}

func (s *Service) Get(ctx *app.Ctx, id int64) (*Detail, error) {
	if _, err := requireReviewer(ctx); err != nil {
		return nil, err
	}
	rd := s.d.ReadPool()
	i, err := getItem(ctx.Context, rd, id)
	if err != nil {
		return nil, err
	}
	if i == nil {
		return nil, api.NotFound("记录不存在")
	}
	if err := fillPeople(ctx.Context, rd, []*Item{i}); err != nil {
		return nil, err
	}
	d := &Detail{Item: i}
	if i.AuthorID != nil {
		if d.AuthorFlags, err = db.Count(ctx.Context, rd, `SELECT COUNT(*) FROM moderation_items WHERE author_id=? AND id<>? AND risk<>'none'`, *i.AuthorID, id); err != nil {
			return nil, err
		}
	}
	if d.AuthorProblem, err = authorProblem(ctx.Context, rd, i); err != nil {
		return nil, err
	}
	if d.History, err = audit.For(ctx.Context, rd, "moderation_item", id); err != nil {
		return nil, err
	}
	d.HistoryRows, err = db.QueryAll(ctx.Context, rd, func(sc db.Scanner) (HistoryRow, error) {
		var r HistoryRow
		return r, sc.Scan(&r.ID, &r.ActorName, &r.Result, &r.Note, &r.CreatedAt)
	}, `SELECT a.id,COALESCE(u.nickname,'—'),COALESCE(json_extract(a.data,'$.result'),a.action),COALESCE(json_extract(a.data,'$.note'),''),a.created_at FROM audit_log a LEFT JOIN users u ON u.id=a.actor_id WHERE a.object_type='moderation_item' AND a.object_id=? ORDER BY a.created_at,a.id`, id)
	return d, err
}

func (s *Service) Handle(ctx *app.Ctx, id int64, action, note string) (*Item, error) {
	return s.handle(ctx, id, action, note, false)
}

func (s *Service) handle(ctx *app.Ctx, id int64, action, note string, clearMotto bool) (*Item, error) {
	v, err := requireReviewer(ctx)
	if err != nil {
		return nil, err
	}
	status, ok := handleStatus[action]
	if !ok {
		return nil, api.InvalidFields(map[string][]string{"action": {"处置方式只能是 ok、handled 或 ignored。"}})
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > NoteMax {
		return nil, api.InvalidFields(map[string][]string{"note": {fmt.Sprintf("说明最多 %d 字。", NoteMax)}})
	}
	now := ctx.Now().UTC()
	var out *Item
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		i, err := getItem(txCtx, tx, id)
		if err != nil || i == nil {
			if err == nil {
				err = api.NotFound("记录不存在")
			}
			return err
		}
		if clearMotto {
			if i.TargetType != TargetMotto {
				return api.Invalid("只有个人宣言记录能清空宣言。")
			}
			if _, err := tx.ExecContext(txCtx, `UPDATE users SET motto='',version=version+1,updated_at=? WHERE id=?`, db.FormatUTC(now), i.TargetID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(txCtx, `UPDATE moderation_items SET status=?,reviewed_by=?,reviewed_at=?,handling_note=? WHERE id=?`, status, v.ID, db.FormatUTC(now), note, id); err != nil {
			return err
		}
		if err := audit.Record(txCtx, tx, v.ID, "moderation.handle", "moderation_item", id, map[string]any{"result": action, "note": note, "clear_motto": clearMotto}, now); err != nil {
			return err
		}
		out, err = getItem(txCtx, tx, id)
		return err
	})
	return out, err
}

func (s *Service) reviseURL(i *Item) string {
	switch i.TargetType {
	case TargetNickname, TargetMotto:
		return s.siteURL + "/me/"
	case TargetArticle:
		return fmt.Sprintf("%s/admin/articles/%d/", s.siteURL, i.TargetID)
	case TargetPage:
		return fmt.Sprintf("%s/admin/pages/%d/", s.siteURL, i.TargetID)
	case TargetTournamentDesc:
		return fmt.Sprintf("%s/admin/tournaments/%d/", s.siteURL, i.TargetID)
	case TargetComment:
		if strings.HasPrefix(i.URL, "/") {
			return s.siteURL + i.URL
		}
		return i.URL
	}
	return ""
}

func (s *Service) AskAuthor(ctx *app.Ctx, id int64, message string) (*Item, error) {
	v, err := requireReviewer(ctx)
	if err != nil {
		return nil, err
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return nil, api.InvalidFields(map[string][]string{"message": {"写一段说明，告诉作者要改什么。"}})
	}
	if utf8.RuneCountInString(message) > ReviseMaxChars {
		return nil, api.InvalidFields(map[string][]string{"message": {fmt.Sprintf("说明最多 %d 字。", ReviseMaxChars)}})
	}
	now := ctx.Now().UTC()
	var out *Item
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		i, err := getItem(txCtx, tx, id)
		if err != nil || i == nil {
			if err == nil {
				err = api.NotFound("记录不存在")
			}
			return err
		}
		if p, err := authorProblem(txCtx, tx, i); err != nil {
			return err
		} else if p != "" {
			return api.NewErr(http.StatusConflict, "refused", p)
		}
		before, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM audit_log WHERE object_type='moderation_item' AND object_id=? AND action='moderation.ask_author'`, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `UPDATE moderation_items SET status='handled',handling_note='已发信要求作者修改',reviewed_by=?,reviewed_at=? WHERE id=?`, v.ID, db.FormatUTC(now), id); err != nil {
			return err
		}
		if err := audit.Record(txCtx, tx, v.ID, "moderation.ask_author", "moderation_item", id, map[string]any{"result": "要求作者修改（已发信）", "note": message}, now); err != nil {
			return err
		}
		var nick, email string
		if err := tx.QueryRowContext(txCtx, `SELECT nickname, email FROM users WHERE id = ?`, *i.AuthorID).Scan(&nick, &email); err != nil {
			return err
		}
		kind, noun := targetLabels[i.TargetType], reviseNouns[i.TargetType]
		if noun == "" {
			noun = kind
		}
		quote := i.Quote
		if quote == "" {
			quote = i.Excerpt
		}
		notice := ""
		if before > 0 {
			notice = fmt.Sprintf("关于这条%s，之前已经发过 %d 次修改提醒，这次可能有修改，请以这封为准。", noun, before)
		}
		l := mail.Letter{
			Subject: "请修改你的" + noun, Lead: fmt.Sprintf("社区的管理员看过你发布的一条%s，请你按下面的说明修改。", noun),
			Facts:      [][2]string{{"内容类型", kind}, {"内容片段", truncate(quote, 200)}},
			Paragraphs: []string{"管理员的说明：" + message, "改完保存就行，不用回复这封邮件。"},
			Reason:     "你收到这封邮件，是因为你在社区发布的内容需要修改。", Notice: notice,
		}
		if link := s.reviseURL(i); link != "" {
			l.Action = []string{"去修改", link}
		}
		if _, err := outbox.Send(txCtx, tx, nil, s.siteURL, l, []mail.Person{{Address: email, Name: nick}}, now); err != nil {
			return err
		}
		out, err = getItem(txCtx, tx, id)
		return err
	})
	return out, err
}

func (s *Service) Cleanup(ctx context.Context, now time.Time) (int, error) {
	cutoff := db.FormatUTC(now.Add(-KeepDays * 24 * time.Hour))
	var n int64
	err := s.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		var err error
		n, err = db.ExecRows(txCtx, tx, `DELETE FROM moderation_items WHERE status <> 'pending' AND ((reviewed_at IS NOT NULL AND reviewed_at < ?) OR (reviewed_at IS NULL AND created_at < ?))`, cutoff, cutoff)
		return err
	})
	return int(n), err
}

func (m *Module) Routes(r *api.Registry) {
	gate, nav := api.Cap(accounts.CapModerationReview), api.Nav("review", "moderation")
	api.Get(r, "/api/admin/moderation", gate, func(ctx *app.Ctx, in ListIn) (*ListResult, error) {
		return m.svc.List(ctx, ListInput{All: in.All, Status: in.Status, Risk: in.Risk, TargetType: in.TargetType, SinceDays: in.Since, Page: in.Page})
	}, nav)
	api.Get(r, "/api/admin/moderation/{id}", gate, func(ctx *app.Ctx, in IDIn) (*Detail, error) {
		return m.svc.Get(ctx, int64(in.ID))
	}, nav)
	api.Post(r, "/api/admin/moderation/{id}/handle", gate, func(ctx *app.Ctx, in HandleIn) (ItemOut, error) {
		i, err := m.svc.handle(ctx, int64(in.ID), in.Action, in.Note, in.ClearMotto)
		return ItemOut{Item: i}, err
	}, nav, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/moderation/{id}/ask-author", gate, func(ctx *app.Ctx, in AskIn) (ItemOut, error) {
		i, err := m.svc.AskAuthor(ctx, int64(in.ID), in.Message)
		return ItemOut{Item: i}, err
	}, nav, api.NoLimit("后台，有能力的门"))
}
