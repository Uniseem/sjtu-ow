package agenda

import (
	"context"
	"database/sql"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/djsign"
)

const MaxItems = 4
const CalendarSalt = "sjtu-ow.calendar"

type Item struct {
	Kind  string     `json:"kind"`
	Title string     `json:"title"`
	URL   string     `json:"url"`
	When  *time.Time `json:"when"`
	Note  string     `json:"note"`
}

type Service struct {
	d          *db.DB
	siteURL    string
	signingKey string
	clock      clock.Clock
}

func NewService(d *db.DB, siteURL, signingKey string) *Service {
	return &Service{d: d, siteURL: strings.TrimRight(siteURL, "/"), signingKey: signingKey, clock: clock.System{}}
}

func (s *Service) WithClock(c clock.Clock) *Service { s.clock = c; return s }

func Items(ctx context.Context, q db.DBTX, userID int64, now time.Time, limit int) ([]Item, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.title, t.starts_at
		FROM individual_signups s JOIN tournaments t ON t.id = s.tournament_id
		WHERE s.user_id = ? AND t.status = 'published'`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var tid int64
		var title string
		var starts sql.NullString
		if err := rows.Scan(&tid, &title, &starts); err != nil {
			return nil, err
		}
		var when *time.Time
		if starts.Valid && starts.String != "" {
			if parsed, err := db.ParseUTC(starts.String); err == nil {
				when = &parsed
			}
		}
		if when != nil && when.Before(now) {
			continue
		}
		items = append(items, Item{
			Kind:  "活动",
			Title: title,
			URL:   "/tournaments/" + strconv.FormatInt(tid, 10) + "/",
			When:  when,
			Note:  "已报名",
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].When, items[j].When
		if a == nil {
			return false
		}
		if b == nil {
			return true
		}
		return a.Before(*b)
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (s *Service) Mine(ctx *app.Ctx) ([]Item, error) {
	v := ctx.Viewer
	if v == nil || v.Disabled || v.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	return Items(ctx.Context, s.d.ReadPool(), v.ID, ctx.Now(), MaxItems)
}

func (s *Service) Token(userID, version int64) string {
	var payload any = userID
	if version > 0 {
		payload = []int64{userID, version}
	}
	t, _ := djsign.SignObject(s.signingKey, CalendarSalt, payload)
	return t
}

func (s *Service) userFor(ctx context.Context, q db.DBTX, raw string) (id int64, nickname string, ok bool) {
	var payload any
	if err := djsign.UnsignObject(s.signingKey, CalendarSalt, raw, &payload); err != nil {
		if err2 := djsign.Loads(s.signingKey, CalendarSalt, raw, &payload); err2 != nil {
			return 0, "", false
		}
	}
	var pk, version int64
	switch p := payload.(type) {
	case float64:
		pk = int64(p)
	case []any:
		if len(p) != 2 {
			return 0, "", false
		}
		a, ok1 := p[0].(float64)
		b, ok2 := p[1].(float64)
		if !ok1 || !ok2 {
			return 0, "", false
		}
		pk, version = int64(a), int64(b)
	default:
		return 0, "", false
	}
	if pk <= 0 {
		return 0, "", false
	}
	if err := q.QueryRowContext(ctx, `SELECT nickname FROM users WHERE id = ? AND is_active = 1 AND calendar_version = ?`, pk, version).Scan(&nickname); err != nil {
		return 0, "", false
	}
	return pk, nickname, true
}

type Address struct {
	URL    string `json:"url"`
	Webcal string `json:"webcal"`
}

func (s *Service) address(userID, version int64) Address {
	u := s.siteURL + "/calendar/" + s.Token(userID, version) + ".ics"
	web := u
	if i := strings.Index(u, "://"); i >= 0 {
		web = "webcal://" + u[i+3:]
	}
	return Address{URL: u, Webcal: web}
}

func (s *Service) MyAddress(ctx *app.Ctx) (*Address, error) {
	v := ctx.Viewer
	if v == nil || v.Disabled || v.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	var version int64
	if err := s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT calendar_version FROM users WHERE id = ?`, v.ID).Scan(&version); err != nil {
		return nil, err
	}
	a := s.address(v.ID, version)
	return &a, nil
}

func (s *Service) Renew(ctx *app.Ctx) (*Address, error) {
	v := ctx.Viewer
	if v == nil || v.Disabled || v.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	var version int64
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		return tx.QueryRowContext(txCtx, `UPDATE users SET calendar_version = calendar_version + 1 WHERE id = ? RETURNING calendar_version`, v.ID).Scan(&version)
	}); err != nil {
		return nil, err
	}
	a := s.address(v.ID, version)
	return &a, nil
}

func (s *Service) Serve(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSuffix(r.PathValue("file"), ".ics")
	if raw == r.PathValue("file") {
		http.NotFound(w, r)
		return
	}
	id, nickname, ok := s.userFor(r.Context(), s.d.ReadPool(), raw)
	if !ok {
		http.NotFound(w, r)
		return
	}
	now := s.clock.Now().UTC()
	items, err := Items(r.Context(), s.d.ReadPool(), id, now, 0)
	if err != nil {
		http.Error(w, "服务器开小差了，稍后再试", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=900")
	w.Header().Set("X-Robots-Tag", "noindex")
	_, _ = w.Write([]byte(s.ICS(nickname, items, now)))
}
