package content

import (
	"context"
	"encoding/xml"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type urlSet struct {
	XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []urlEntry
}

type urlEntry struct {
	XMLName xml.Name `xml:"url"`
	Loc     string   `xml:"loc"`
	LastMod string   `xml:"lastmod,omitempty"`
}

var shanghai = time.FixedZone("Asia/Shanghai", 8*3600)

func (s *Service) GenerateSitemap(ctx context.Context, _ time.Time) (string, error) {
	q := s.store.d.ReadPool()
	var urls []urlEntry
	add := func(query string, loc func(key string) string, args ...any) error {
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var key, mod string
			if err := rows.Scan(&key, &mod); err != nil {
				return err
			}
			urls = append(urls, urlEntry{Loc: s.siteURL + loc(key), LastMod: shanghaiDate(mod)})
		}
		return rows.Err()
	}
	steps := []struct {
		query string
		loc   func(string) string
		args  []any
	}{
		{`SELECT slug, IFNULL(last_published_at, '') FROM pages WHERE kind = ? AND live = 1 AND is_public = 1 ORDER BY id`,
			func(k string) string { return "/news/" + k + "/" }, []any{KindArticle}},
		{`SELECT slug, IFNULL(last_published_at, '') FROM pages WHERE kind = ? AND live = 1 AND is_public = 1 ORDER BY id`,
			func(k string) string { return "/" + k + "/" }, []any{KindSitePage}},
		{`SELECT id, updated_at FROM tournaments WHERE status IN ('published', 'finished') ORDER BY id`,
			func(k string) string { return "/tournaments/" + k + "/" }, nil},
	}
	for _, st := range steps {
		if err := add(st.query, st.loc, st.args...); err != nil {
			return "", err
		}
	}
	out, err := xml.MarshalIndent(urlSet{URLs: urls}, "", "  ")
	if err != nil {
		return "", err
	}
	return xml.Header + string(out) + "\n", nil
}

func shanghaiDate(raw string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.In(shanghai).Format("2006-01-02")
		}
	}
	return ""
}

func (s *Service) GenerateRobots() string {
	if s.testEnvironment {
		return "User-agent: *\nDisallow: /\n"
	}
	return strings.Join([]string{
		"User-agent: *",
		"Disallow: /admin/",
		"Disallow: /wagtail/",
		"Disallow: /me/",
		"Disallow: /accounts/",
		"Disallow: /_fragments/",
		"Disallow: /_styleguide/",
		"Disallow: /search/",
		"Sitemap: " + s.siteURL + "/sitemap.xml",
		"",
	}, "\n")
}

func (s *Service) WithTestEnvironment(on bool) *Service {
	s.testEnvironment = on
	return s
}

func (m *Module) ServeSitemap(w http.ResponseWriter, r *http.Request) {
	body, err := m.svc.GenerateSitemap(r.Context(), time.Now())
	if err != nil {
		http.Error(w, "服务器开小差了，稍后再试", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write([]byte(body))
}

func (m *Module) ServeRobots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(m.svc.GenerateRobots()))
}
