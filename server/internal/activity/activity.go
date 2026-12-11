package activity

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type Event struct {
	When    time.Time `json:"when"`
	Kind    string    `json:"kind"`
	Title   string    `json:"title"`
	Status  string    `json:"status"`
	Entries int       `json:"entries"`
	Players int       `json:"players"`
	URL     string    `json:"url"`
}

type Totals struct {
	Members           int `json:"members"`
	SJTUMembers       int `json:"sjtu_members"`
	Tournaments       int `json:"tournaments"`
	TournamentSignups int `json:"tournament_signups"`
	TournamentPeople  int `json:"tournament_people"`
	Articles          int `json:"articles"`
	Comments          int `json:"comments"`
}

type Period struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type Service struct {
	d       *db.DB
	siteURL string
}

func NewService(d *db.DB, siteURL string) *Service {
	return &Service{d: d, siteURL: siteURL}
}

var shLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

func DatesToPeriod(preset, startStr, endStr string, now time.Time) (Period, string) {
	today := now.In(shLoc)
	todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, shLoc)
	switch preset {
	case "last_year":
		year := today.Year()
		if today.Month() < time.September {
			year--
		}
		since := time.Date(year-1, time.September, 1, 0, 0, 0, 0, shLoc)
		until := time.Date(year, time.September, 1, 0, 0, 0, 0, shLoc)
		return Period{Start: since, End: until.Add(-time.Second)}, ""
	case "recent_30":
		return Period{Start: todayDate.AddDate(0, 0, -29), End: todayDate.AddDate(0, 0, 1).Add(-time.Second)}, ""
	}
	if startStr != "" || endStr != "" {
		s, err1 := time.ParseInLocation("2006-01-02", startStr, shLoc)
		e, err2 := time.ParseInLocation("2006-01-02", endStr, shLoc)
		if err1 == nil && err2 == nil {
			if s.Year() < 2000 || e.Year() > 2100 {
				p, _ := DatesToPeriod("this_year", "", "", now)
				return p, "日期只能在 2000 年到 2100 年之间，下面是本学年的数据。"
			}
			if s.After(e) {
				p, _ := DatesToPeriod("this_year", "", "", now)
				return p, "开始日期晚于结束日期，下面是本学年的数据。"
			}
			since := time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, shLoc)
			until := time.Date(e.Year(), e.Month(), e.Day()+1, 0, 0, 0, 0, shLoc)
			return Period{Start: since, End: until.Add(-time.Second)}, ""
		}
		p, _ := DatesToPeriod("this_year", "", "", now)
		return p, "日期没填全或格式不对，下面是本学年的数据。"
	}
	year := today.Year()
	if today.Month() < time.September {
		year--
	}
	return Period{Start: time.Date(year, time.September, 1, 0, 0, 0, 0, shLoc), End: todayDate.AddDate(0, 0, 1).Add(-time.Second)}, ""
}

func (s *Service) QueryEvents(ctx context.Context, p Period) ([]Event, error) {
	sinceStr := db.FormatUTC(p.Start)
	untilStr := db.FormatUTC(p.End.Add(time.Second))
	rows, err := s.d.ReadPool().QueryContext(ctx, `
		SELECT t.id, t.title, t.status, COALESCE(t.starts_at, t.registration_closes_at) AS day_time,
		       (SELECT COUNT(*) FROM individual_signups s WHERE s.tournament_id = t.id) AS signups
		FROM tournaments t
		WHERE t.status IN ('published', 'finished')
		  AND COALESCE(t.starts_at, t.registration_closes_at) >= ?
		  AND COALESCE(t.starts_at, t.registration_closes_at) < ?
		ORDER BY day_time ASC`, sinceStr, untilStr)
	if err != nil {
		return nil, fmt.Errorf("查询活动失败: %w", err)
	}
	defer rows.Close()
	events := []Event{}
	for rows.Next() {
		var id int64
		var title, status, dayTimeStr string
		var signups int
		if err := rows.Scan(&id, &title, &status, &dayTimeStr, &signups); err != nil {
			return nil, err
		}
		when, _ := db.ParseUTC(dayTimeStr)
		stDisplay := "已发布"
		if status == "finished" {
			stDisplay = "已结束"
		}
		events = append(events, Event{
			When: when.In(shLoc), Kind: "活动", Title: title, Status: stDisplay,
			Entries: signups, Players: signups, URL: fmt.Sprintf("/admin/tournaments/edit/%d/", id),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].When.Before(events[j].When) })
	return events, nil
}

func (s *Service) QueryTotals(ctx context.Context, p Period, evs []Event) (Totals, error) {
	sinceStr := db.FormatUTC(p.Start)
	untilStr := db.FormatUTC(p.End.Add(time.Second))
	var t Totals
	for _, e := range evs {
		t.Tournaments++
		t.TournamentSignups += e.Entries
	}
	rd := s.d.ReadPool()
	if err := rd.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT s.user_id)
		FROM individual_signups s JOIN tournaments t ON t.id = s.tournament_id
		WHERE t.status IN ('published', 'finished')
		  AND COALESCE(t.starts_at, t.registration_closes_at) >= ?
		  AND COALESCE(t.starts_at, t.registration_closes_at) < ?`, sinceStr, untilStr).Scan(&t.TournamentPeople); err != nil {
		return Totals{}, err
	}
	if err := rd.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN is_sjtu = 1 THEN 1 ELSE 0 END), 0)
		FROM users
		WHERE is_active = 1 AND email_verified_at IS NOT NULL
		  AND created_at >= ? AND created_at < ?`, sinceStr, untilStr).Scan(&t.Members, &t.SJTUMembers); err != nil {
		return Totals{}, err
	}
	if err := rd.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM pages
		WHERE kind = 'article' AND live = 1
		  AND first_published_at >= ? AND first_published_at < ?`, sinceStr, untilStr).Scan(&t.Articles); err != nil {
		return Totals{}, err
	}
	if err := rd.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM comments
		WHERE is_deleted = 0 AND is_hidden = 0
		  AND created_at >= ? AND created_at < ?`, sinceStr, untilStr).Scan(&t.Comments); err != nil {
		return Totals{}, err
	}
	return t, nil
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
		if err := w.Write([]string{
			e.When.In(shLoc).Format("2006-01-02 15:04"),
			e.Kind,
			protectCSV(e.Title),
			e.Status,
			fmt.Sprintf("%d", e.Entries),
			fmt.Sprintf("%d", e.Players),
		}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func protectCSV(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}
