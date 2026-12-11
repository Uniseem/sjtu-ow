package activity

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

var shLoc = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*3600)
}()

type (
	Event struct {
		When    time.Time `json:"when"`
		Kind    string    `json:"kind"`
		Title   string    `json:"title"`
		Status  string    `json:"status"`
		Entries int       `json:"entries"`
		Players int       `json:"players"`
		URL     string    `json:"url"`
	}
	Totals struct {
		Members           int `json:"members"`
		SJTUMembers       int `json:"sjtu_members"`
		Tournaments       int `json:"tournaments"`
		TournamentSignups int `json:"tournament_signups"`
		TournamentPeople  int `json:"tournament_people"`
		Articles          int `json:"articles"`
		Comments          int `json:"comments"`
	}
	Period struct {
		Start time.Time `json:"start"`
		End   time.Time `json:"end"`
	}
	Service struct {
		d       *db.DB
		siteURL string
	}
	Module struct {
		svc      *Service
		resolver api.ViewerResolver
	}
	GetActivityIn struct {
		Preset string `query:"preset"`
		Start  string `query:"start"`
		End    string `query:"end"`
	}
	GetActivityOut struct {
		ExportURL string   `json:"export_url"`
		Period    Period   `json:"period"`
		Notice    string   `json:"notice,omitempty"`
		Totals    Totals   `json:"totals"`
		Events    []Event  `json:"events"`
		Presets   []string `json:"presets"`
	}
)

func NewService(d *db.DB, siteURL string) *Service             { return &Service{d: d, siteURL: siteURL} }
func NewModule(svc *Service) *Module                           { return &Module{svc: svc} }
func (m *Module) SetViewerResolver(resolve api.ViewerResolver) { m.resolver = resolve }

func schoolYear(today time.Time) int {
	if today.Month() < time.September {
		return today.Year() - 1
	}
	return today.Year()
}

func DatesToPeriod(preset, startStr, endStr string, now time.Time) (Period, string) {
	today := now.In(shLoc)
	todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, shLoc)
	year := schoolYear(today)
	def := Period{Start: time.Date(year, time.September, 1, 0, 0, 0, 0, shLoc), End: todayDate.AddDate(0, 0, 1).Add(-time.Second)}
	switch preset {
	case "last_year":
		return Period{Start: time.Date(year-1, time.September, 1, 0, 0, 0, 0, shLoc), End: time.Date(year, time.September, 1, 0, 0, 0, 0, shLoc).Add(-time.Second)}, ""
	case "recent_30":
		return Period{Start: todayDate.AddDate(0, 0, -29), End: todayDate.AddDate(0, 0, 1).Add(-time.Second)}, ""
	}
	if startStr != "" || endStr != "" {
		s, err1 := time.ParseInLocation("2006-01-02", startStr, shLoc)
		e, err2 := time.ParseInLocation("2006-01-02", endStr, shLoc)
		if err1 != nil || err2 != nil {
			return def, "日期没填全或格式不对，下面是本学年的数据。"
		}
		if s.Year() < 2000 || e.Year() > 2100 {
			return def, "日期只能在 2000 年到 2100 年之间，下面是本学年的数据。"
		}
		if s.After(e) {
			return def, "开始日期晚于结束日期，下面是本学年的数据。"
		}
		return Period{
			Start: time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, shLoc),
			End:   time.Date(e.Year(), e.Month(), e.Day()+1, 0, 0, 0, 0, shLoc).Add(-time.Second),
		}, ""
	}
	return def, ""
}

func (s *Service) QueryEvents(ctx context.Context, p Period) ([]Event, error) {
	evs, err := db.QueryAll(ctx, s.d.ReadPool(), func(sc db.Scanner) (Event, error) {
		var id int64
		var title, status, dt string
		var signups int
		if err := sc.Scan(&id, &title, &status, &dt, &signups); err != nil {
			return Event{}, err
		}
		st := "已发布"
		if status == "finished" {
			st = "已结束"
		}
		return Event{When: db.MustTime(dt).In(shLoc), Kind: "活动", Title: title, Status: st, Entries: signups, Players: signups, URL: fmt.Sprintf("/admin/tournaments/edit/%d/", id)}, nil
	}, `SELECT t.id,t.title,t.status,COALESCE(t.starts_at,t.registration_closes_at) AS day_time,(SELECT COUNT(*) FROM individual_signups s WHERE s.tournament_id=t.id) FROM tournaments t WHERE t.status IN ('published','finished') AND COALESCE(t.starts_at,t.registration_closes_at)>=? AND COALESCE(t.starts_at,t.registration_closes_at)<? ORDER BY day_time ASC`, db.FormatUTC(p.Start), db.FormatUTC(p.End.Add(time.Second)))
	if err != nil {
		return nil, fmt.Errorf("查询活动失败: %w", err)
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].When.Before(evs[j].When) })
	return evs, nil
}

func (s *Service) QueryTotals(ctx context.Context, p Period, evs []Event) (Totals, error) {
	since, until, rd := db.FormatUTC(p.Start), db.FormatUTC(p.End.Add(time.Second)), s.d.ReadPool()
	var t Totals
	for _, e := range evs {
		t.Tournaments++
		t.TournamentSignups += e.Entries
	}
	var err error
	if t.TournamentPeople, err = db.Count(ctx, rd, `SELECT COUNT(DISTINCT s.user_id) FROM individual_signups s JOIN tournaments t ON t.id=s.tournament_id WHERE t.status IN ('published','finished') AND COALESCE(t.starts_at,t.registration_closes_at)>=? AND COALESCE(t.starts_at,t.registration_closes_at)<?`, since, until); err != nil {
		return Totals{}, err
	}
	if err := rd.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(CASE WHEN is_sjtu=1 THEN 1 ELSE 0 END),0) FROM users WHERE is_active=1 AND email_verified_at IS NOT NULL AND created_at>=? AND created_at<?`, since, until).Scan(&t.Members, &t.SJTUMembers); err != nil {
		return Totals{}, err
	}
	if t.Articles, err = db.Count(ctx, rd, `SELECT COUNT(*) FROM pages WHERE kind='article' AND live=1 AND first_published_at>=? AND first_published_at<?`, since, until); err != nil {
		return Totals{}, err
	}
	t.Comments, err = db.Count(ctx, rd, `SELECT COUNT(*) FROM comments WHERE is_deleted=0 AND is_hidden=0 AND created_at>=? AND created_at<?`, since, until)
	return t, err
}

func GenerateCSV(events []Event) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\xef\xbb\xbf")
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	if err := w.Write([]string{"日期", "类型", "标题", "状态", "报名人次", "参与人数"}); err != nil {
		return nil, err
	}
	for _, e := range events {
		title := e.Title
		if tr := strings.TrimLeft(title, " \t\r\n"); tr != "" && strings.ContainsRune("=+-@", rune(tr[0])) {
			title = "'" + title
		}
		if err := w.Write([]string{e.When.In(shLoc).Format("2006-01-02 15:04"), e.Kind, title, e.Status, fmt.Sprintf("%d", e.Entries), fmt.Sprintf("%d", e.Players)}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func (m *Module) exportCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var v *app.Viewer
	if m.resolver != nil {
		v = m.resolver(r)
	}
	if v == nil || v.Disabled || v.ID <= 0 {
		http.Error(w, "要先登录", http.StatusUnauthorized)
		return
	}
	if !v.HasCap(accounts.CapActivityView) {
		http.Error(w, "没有权限", http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	period, _ := DatesToPeriod(q.Get("preset"), q.Get("start"), q.Get("end"), time.Now())
	events, err := m.svc.QueryEvents(r.Context(), period)
	if err != nil {
		http.Error(w, "暂时无法导出。", http.StatusInternalServerError)
		return
	}
	data, err := GenerateCSV(events)
	if err != nil {
		http.Error(w, "暂时无法导出。", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"activity-%s-%s.csv\"", period.Start.Format("2006-01-02"), period.End.Format("2006-01-02")))
	_, _ = w.Write(data)
}

func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/admin/activity", api.Cap(accounts.CapActivityView), func(ctx *app.Ctx, in GetActivityIn) (GetActivityOut, error) {
		period, notice := DatesToPeriod(in.Preset, in.Start, in.End, ctx.Now())
		events, err := m.svc.QueryEvents(ctx.Context, period)
		if err != nil {
			return GetActivityOut{}, err
		}
		totals, err := m.svc.QueryTotals(ctx.Context, period, events)
		if err != nil {
			return GetActivityOut{}, err
		}
		return GetActivityOut{
			ExportURL: "/admin/activity/?" + url.Values{"format": {"csv"}, "start": {period.Start.Format("2006-01-02")}, "end": {period.End.Format("2006-01-02")}}.Encode(),
			Period:    period, Notice: notice, Totals: totals, Events: events, Presets: []string{"this_year", "last_year", "recent_30"},
		}, nil
	}, api.Nav("data", "activity"))
	api.Raw(r, http.MethodGet, "/api/admin/activity/export", nil, m.exportCSV)
	api.Raw(r, http.MethodGet, "/admin/activity/{$}", nil, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Cookie")
		if r.URL.Query().Get("format") != "csv" {
			api.LegacyErrorPage(w, http.StatusNotFound)
			return
		}
		var v *app.Viewer
		if m.resolver != nil {
			v = m.resolver(r)
		}
		if v == nil || v.Disabled || v.ID <= 0 {
			http.Redirect(w, r, "/accounts/login/?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
			return
		}
		if !v.HasCap(accounts.CapActivityView) {
			api.LegacyErrorPage(w, http.StatusForbidden)
			return
		}
		m.exportCSV(w, r)
	})
}
