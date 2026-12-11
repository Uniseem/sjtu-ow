package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type (
	Entry struct {
		ID         int64           `json:"id"`
		ActorID    *int64          `json:"actor_id"`
		Action     string          `json:"action"`
		ObjectType string          `json:"object_type"`
		ObjectID   int64           `json:"object_id"`
		Data       json.RawMessage `json:"data"`
		CreatedAt  time.Time       `json:"created_at"`
	}
	EntryWithActor struct {
		Label string `json:"label"`
		Entry
		ActorNickname string `json:"actor_nickname"`
		ActorEmail    string `json:"actor_email"`
	}
	QueryInput struct {
		Action, ObjectType string
		ActorID            *int64
		Since, Until       *time.Time
		Page, PageSize     int
	}
	QueryResult struct {
		Actions  []string         `json:"actions"`
		Items    []EntryWithActor `json:"items"`
		Total    int              `json:"total"`
		Page     int              `json:"page"`
		PageSize int              `json:"page_size"`
	}
	Module    struct{ d *db.DB }
	ListLogIn struct {
		Action     string `query:"action"`
		ActorID    *int64 `query:"actor_id"`
		ObjectType string `query:"object_type"`
		Since      string `query:"since"`
		Until      string `query:"until"`
		Page       int    `query:"page"`
		PageSize   int    `query:"page_size"`
	}
	ListLogOut = QueryResult
)

var ActionCatalog = []string{
	"tournaments.publish", "tournaments.finish", "tournaments.cancel",
	"tournaments.announce", "articles.announce",
	"users.deactivate", "users.reactivate", "tournaments.notify_participants",
	"moderation.handle", "moderation.ask_author",
	"wagtail.create", "wagtail.edit", "wagtail.delete", "wagtail.apitoken.create", "wagtail.apitoken.revoke",
	"wagtail.publish", "wagtail.publish.scheduled", "wagtail.unpublish", "wagtail.unpublish.scheduled",
	"wagtail.lock", "wagtail.unlock", "wagtail.moderation.approve", "wagtail.moderation.reject",
	"wagtail.rename", "wagtail.revert", "wagtail.copy", "wagtail.copy_for_translation",
	"wagtail.create_alias", "wagtail.convert_alias", "wagtail.move", "wagtail.reorder",
	"wagtail.publish.schedule", "wagtail.schedule.cancel",
	"wagtail.view_restriction.create", "wagtail.view_restriction.edit", "wagtail.view_restriction.delete",
	"wagtail.comments.create", "wagtail.comments.edit", "wagtail.comments.delete", "wagtail.comments.resolve",
	"wagtail.comments.create_reply", "wagtail.comments.edit_reply", "wagtail.comments.delete_reply",
	"wagtail.workflow.start", "wagtail.workflow.approve", "wagtail.workflow.reject", "wagtail.workflow.resume", "wagtail.workflow.cancel",
}

func NewModule(d *db.DB) *Module { return &Module{d: d} }

func Record(ctx context.Context, tx *db.Tx, actor int64, action, objectType string, objectID int64, data any, at time.Time) error {
	raw := []byte("{}")
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return err
		}
		raw = b
	}
	var by any
	if actor > 0 {
		by = actor
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_log (actor_id, action, object_type, object_id, data, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		by, action, objectType, objectID, string(raw), db.FormatUTC(at))
	return err
}

func For(ctx context.Context, q db.DBTX, objectType string, objectID int64) ([]Entry, error) {
	return db.QueryAll(ctx, q, func(sc db.Scanner) (Entry, error) {
		var e Entry
		var data, at string
		err := sc.Scan(&e.ID, &e.ActorID, &e.Action, &e.ObjectType, &e.ObjectID, &data, &at)
		e.Data, e.CreatedAt = json.RawMessage(data), db.MustTime(at)
		return e, err
	}, `SELECT id, actor_id, action, object_type, object_id, data, created_at FROM audit_log WHERE object_type = ? AND object_id = ? ORDER BY id`, objectType, objectID)
}

func Query(ctx context.Context, q db.DBTX, in QueryInput) (*QueryResult, error) {
	page, pageSize := max(in.Page, 1), in.PageSize
	if pageSize < 1 {
		pageSize = 50
	} else if pageSize > 100 {
		pageSize = 100
	}
	var where []string
	var args []any
	if in.Action != "" {
		where, args = append(where, "a.action = ?"), append(args, in.Action)
	}
	if in.ActorID != nil && *in.ActorID > 0 {
		where, args = append(where, "a.actor_id = ?"), append(args, *in.ActorID)
	}
	if in.ObjectType != "" {
		where, args = append(where, "a.object_type = ?"), append(args, in.ObjectType)
	}
	if in.Since != nil && !in.Since.IsZero() {
		where, args = append(where, "a.created_at >= ?"), append(args, db.FormatUTC(*in.Since))
	}
	if in.Until != nil && !in.Until.IsZero() {
		where, args = append(where, "a.created_at < ?"), append(args, db.FormatUTC(*in.Until))
	}
	wc := ""
	if len(where) > 0 {
		wc = "WHERE " + strings.Join(where, " AND ")
	}
	total, err := db.Count(ctx, q, "SELECT COUNT(*) FROM audit_log a "+wc, args...)
	if err != nil {
		return nil, fmt.Errorf("统计审计日志总数失败: %w", err)
	}
	items, err := db.QueryAll(ctx, q, func(sc db.Scanner) (EntryWithActor, error) {
		var it EntryWithActor
		var aid sql.NullInt64
		var dStr, atStr string
		err := sc.Scan(&it.ID, &aid, &it.Action, &it.ObjectType, &it.ObjectID, &dStr, &atStr, &it.ActorNickname, &it.ActorEmail, &it.Label)
		it.ActorID, it.Data, it.CreatedAt = db.NullInt64(aid), json.RawMessage(dStr), db.MustTime(atStr)
		return it, err
	}, `SELECT a.id,a.actor_id,a.action,a.object_type,a.object_id,a.data,a.created_at,COALESCE(u.nickname,''),COALESCE(u.email,''),
		COALESCE(json_extract(a.data,'$.label'),json_extract(a.data,'$.title'),json_extract(a.data,'$.name'),
		CASE a.object_type WHEN 'article' THEN (SELECT title FROM pages WHERE id=a.object_id) WHEN 'page' THEN (SELECT title FROM pages WHERE id=a.object_id) WHEN 'user' THEN (SELECT nickname FROM users WHERE id=a.object_id) WHEN 'tournament' THEN (SELECT title FROM tournaments WHERE id=a.object_id) WHEN 'member_group' THEN (SELECT name FROM member_groups WHERE id=a.object_id) WHEN 'font' THEN (SELECT display_name FROM font_families WHERE id=a.object_id) ELSE NULL END,a.object_type || ' #' || a.object_id)
		FROM audit_log a LEFT JOIN users u ON u.id=a.actor_id `+wc+`
		ORDER BY a.created_at DESC,COALESCE(json_extract(a.data,'$.legacy_id'),a.id) DESC,a.id DESC LIMIT ? OFFSET ?`,
		append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return nil, fmt.Errorf("查询审计日志列表失败: %w", err)
	}
	actions := append([]string{}, ActionCatalog...)
	known := map[string]bool{}
	for _, a := range actions {
		known[a] = true
	}
	extra, err := db.QueryAll(ctx, q, func(sc db.Scanner) (string, error) {
		var a string
		return a, sc.Scan(&a)
	}, `SELECT DISTINCT action FROM audit_log ORDER BY action`)
	if err != nil {
		return nil, err
	}
	for _, a := range extra {
		if !known[a] {
			actions, known[a] = append(actions, a), true
		}
	}
	return &QueryResult{Actions: actions, Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func parseDateBound(raw string, addDay bool) *time.Time {
	if raw == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return &t
	}
	if t, err := time.ParseInLocation("2006-01-02", raw, time.FixedZone("Asia/Shanghai", 8*3600)); err == nil {
		if addDay {
			t = t.Add(24 * time.Hour)
		}
		return &t
	}
	return nil
}

func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/admin/log", api.Superuser, func(ctx *app.Ctx, in ListLogIn) (ListLogOut, error) {
		res, err := Query(ctx.Context, m.d.ReadPool(), QueryInput{
			Action: in.Action, ActorID: in.ActorID, ObjectType: in.ObjectType,
			Since: parseDateBound(in.Since, false), Until: parseDateBound(in.Until, true),
			Page: in.Page, PageSize: in.PageSize,
		})
		if err != nil {
			return ListLogOut{}, err
		}
		return *res, nil
	}, api.Nav("settings", "log"))
}
