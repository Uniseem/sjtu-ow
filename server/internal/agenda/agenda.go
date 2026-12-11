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
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
)

const (
	MaxItems     = 4
	CalendarSalt = "sjtu-ow.calendar"
)

var (
	eventLength = map[string]time.Duration{"活动": 3 * time.Hour, "赛事": 4 * time.Hour}
	icsEscape   = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`)
)

type (
	Item struct {
		Kind  string     `json:"kind"`
		Title string     `json:"title"`
		URL   string     `json:"url"`
		When  *time.Time `json:"when"`
		Note  string     `json:"note"`
	}
	Address struct {
		URL    string `json:"url"`
		Webcal string `json:"webcal"`
	}
	Service struct {
		d          *db.DB
		siteURL    string
		signingKey string
		clock      clock.Clock
	}
	Module  struct{ svc *Service }
	NoIn    struct{}
	MineOut struct {
		Items []Item `json:"items"`
	}
)

func NewService(d *db.DB, siteURL, signingKey string) *Service {
	return &Service{d: d, siteURL: strings.TrimRight(siteURL, "/"), signingKey: signingKey, clock: clock.System{}}
}

func (s *Service) WithClock(c clock.Clock) *Service { s.clock = c; return s }
func NewModule(svc *Service) *Module                { return &Module{svc: svc} }

func Items(ctx context.Context, q db.DBTX, userID int64, now time.Time, limit int) ([]Item, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.id,t.title,t.starts_at FROM individual_signups s JOIN tournaments t ON t.id=s.tournament_id WHERE s.user_id=? AND t.status='published'`, userID)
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
		when := db.NullTime(starts)
		if when != nil && when.Before(now) {
			continue
		}
		items = append(items, Item{Kind: "活动", Title: title, URL: "/tournaments/" + strconv.FormatInt(tid, 10) + "/", When: when, Note: "已报名"})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].When, items[j].When
		return a != nil && (b == nil || a.Before(*b))
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func requireMember(ctx *app.Ctx) (int64, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return 0, api.Unauthorized("要先登录")
	}
	return ctx.Viewer.ID, nil
}

func (s *Service) Mine(ctx *app.Ctx) ([]Item, error) {
	uid, err := requireMember(ctx)
	if err != nil {
		return nil, err
	}
	return Items(ctx.Context, s.d.ReadPool(), uid, ctx.Now(), MaxItems)
}

func (s *Service) Token(userID, version int64) string {
	var payload any = userID
	if version > 0 {
		payload = []int64{userID, version}
	}
	t, _ := djsign.SignObject(s.signingKey, CalendarSalt, payload)
	return t
}

func (s *Service) userFor(ctx context.Context, q db.DBTX, raw string) (int64, string, bool) {
	var payload any
	if err := djsign.UnsignObject(s.signingKey, CalendarSalt, raw, &payload); err != nil {
		if djsign.Loads(s.signingKey, CalendarSalt, raw, &payload) != nil {
			return 0, "", false
		}
	}
	var pk, ver int64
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
		pk, ver = int64(a), int64(b)
	default:
		return 0, "", false
	}
	var nick string
	if pk <= 0 || q.QueryRowContext(ctx, `SELECT nickname FROM users WHERE id=? AND is_active=1 AND calendar_version=?`, pk, ver).Scan(&nick) != nil {
		return 0, "", false
	}
	return pk, nick, true
}

func (s *Service) address(userID, version int64) *Address {
	u := s.siteURL + "/calendar/" + s.Token(userID, version) + ".ics"
	web := u
	if i := strings.Index(u, "://"); i >= 0 {
		web = "webcal://" + u[i+3:]
	}
	return &Address{URL: u, Webcal: web}
}

func (s *Service) MyAddress(ctx *app.Ctx) (*Address, error) {
	uid, err := requireMember(ctx)
	if err != nil {
		return nil, err
	}
	var ver int64
	if err := s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT calendar_version FROM users WHERE id=?`, uid).Scan(&ver); err != nil {
		return nil, err
	}
	return s.address(uid, ver), nil
}

func (s *Service) Renew(ctx *app.Ctx) (*Address, error) {
	uid, err := requireMember(ctx)
	if err != nil {
		return nil, err
	}
	var ver int64
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		return tx.QueryRowContext(txCtx, `UPDATE users SET calendar_version=calendar_version+1 WHERE id=? RETURNING calendar_version`, uid).Scan(&ver)
	})
	if err != nil {
		return nil, err
	}
	return s.address(uid, ver), nil
}

func fold(line string) string {
	var parts []string
	cur, size := "", 0
	for _, ch := range line {
		s := string(ch)
		if size+len(s) > 75 {
			parts, cur, size = append(parts, cur), " ", 1
		}
		cur += s
		size += len(s)
	}
	return strings.Join(append(parts, cur), "\r\n")
}

func (s *Service) ICS(nickname string, items []Item, now time.Time) string {
	host := s.siteURL
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	if host = strings.Trim(host, "/"); host == "" {
		host = "sjtu-ow"
	}
	stamp := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }
	lines := []string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//SJTU-OW//sjtu-ow//ZH",
		"CALSCALE:GREGORIAN", "X-WR-CALNAME:" + icsEscape.Replace(nickname+" 的社团安排"), "X-WR-TIMEZONE:Asia/Shanghai",
	}
	for _, it := range items {
		if it.When == nil {
			continue
		}
		dur := eventLength[it.Kind]
		if dur == 0 {
			dur = 3 * time.Hour
		}
		u := s.siteURL + it.URL
		lines = append(lines, "BEGIN:VEVENT",
			"UID:"+icsEscape.Replace(strings.ReplaceAll(strings.Trim(it.URL, "/"), "/", "-"))+"@"+host,
			"DTSTAMP:"+stamp(now), "DTSTART:"+stamp(*it.When), "DTEND:"+stamp(it.When.Add(dur)),
			"SUMMARY:"+icsEscape.Replace(it.Kind+"："+it.Title), "DESCRIPTION:"+icsEscape.Replace(it.Note+"\n"+u),
			"URL:"+u, "END:VEVENT")
	}
	lines = append(lines, "END:VCALENDAR")
	for i, l := range lines {
		lines[i] = fold(l)
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}

func (s *Service) Serve(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSuffix(r.PathValue("file"), ".ics")
	if raw == r.PathValue("file") {
		http.NotFound(w, r)
		return
	}
	id, nick, ok := s.userFor(r.Context(), s.d.ReadPool(), raw)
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
	_, _ = w.Write([]byte(s.ICS(nick, items, now)))
}

func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/me/agenda", api.Member, func(ctx *app.Ctx, _ NoIn) (MineOut, error) {
		items, err := m.svc.Mine(ctx)
		return MineOut{Items: items}, err
	})
	api.Get(r, "/api/me/calendar", api.Member, func(ctx *app.Ctx, _ NoIn) (*Address, error) { return m.svc.MyAddress(ctx) })
	api.Post(r, "/api/me/calendar/renew", api.Member, func(ctx *app.Ctx, _ NoIn) (*Address, error) { return m.svc.Renew(ctx) }, api.NoLimit("换一个地址，只改自己一个数"))
	api.Raw(r, http.MethodGet, "/calendar/{file}", []ratelimit.Decl{ratelimit.CalendarFeed}, m.svc.Serve)
}
