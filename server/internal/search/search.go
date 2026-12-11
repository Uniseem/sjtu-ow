package search

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
)

const perTypeLimit = 20

var tags = regexp.MustCompile(`<[^>]*>`)

type (
	ArticleResult struct {
		ID               int64      `json:"id"`
		Slug             string     `json:"slug"`
		Title            string     `json:"title"`
		Summary          string     `json:"summary"`
		CategoryName     string     `json:"category_name"`
		FirstPublishedAt *time.Time `json:"first_published_at,omitempty"`
	}
	MemberResult struct {
		ID       int64  `json:"id"`
		Nickname string `json:"nickname"`
		Motto    string `json:"motto"`
	}
	TournamentResult struct {
		ID      int64  `json:"id"`
		Title   string `json:"title"`
		Summary string `json:"summary"`
	}
	Hit struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Excerpt string `json:"excerpt"`
		Meta    string `json:"meta"`
	}
	Group struct {
		Key       string `json:"key"`
		Label     string `json:"label"`
		Hits      []Hit  `json:"hits"`
		Truncated bool   `json:"truncated"`
	}
	Result struct {
		Query       string              `json:"query"`
		Groups      []Group             `json:"groups"`
		Articles    []*ArticleResult    `json:"articles"`
		Members     []*MemberResult     `json:"members"`
		Tournaments []*TournamentResult `json:"tournaments"`
	}
	Service  struct{ d *db.DB }
	Module   struct{ svc *Service }
	SearchIn struct {
		Q string `query:"q"`
	}
	SearchOut = Result
)

func NewService(d *db.DB) *Service   { return &Service{d: d} }
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

func queryWhitespace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

func parseQuery(raw string) (string, []string) {
	q := []rune(strings.TrimFunc(raw, queryWhitespace))
	if len(q) > 50 {
		q = q[:50]
	}
	terms := strings.FieldsFunc(caseFold(string(q)), queryWhitespace)
	if len(terms) > 5 {
		terms = terms[:5]
	}
	return string(q), terms
}

func matches(text string, terms []string) bool {
	if len(terms) == 0 {
		return false
	}
	folded := caseFold(text)
	for _, t := range terms {
		if !strings.Contains(folded, t) {
			return false
		}
	}
	return true
}

func excerpt(text string, terms []string) string {
	text = strings.Join(strings.FieldsFunc(tags.ReplaceAllString(text, ""), queryWhitespace), " ")
	runes, folded, first := []rune(text), caseFold(text), -1
	for _, term := range terms {
		if pos := strings.Index(folded, term); pos >= 0 {
			if rc := utf8.RuneCountInString(folded[:pos]); first < 0 || rc < first {
				first = rc
			}
		}
	}
	start, end := 0, 80
	if first >= 0 {
		start, end = max(first-40, 0), first+40
	}
	end = min(end, len(runes))
	start = min(start, end)
	out := string(runes[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
}

func (g *Group) add(hit Hit) {
	if len(g.Hits) < perTypeLimit {
		g.Hits = append(g.Hits, hit)
	} else {
		g.Truncated = true
	}
}

func (s *Service) walk(ctx context.Context, query string, read func(*sql.Rows) (bool, error)) error {
	rows, err := s.d.ReadPool().QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for count := 0; rows.Next(); {
		ok, err := read(rows)
		if err != nil {
			return err
		}
		if ok {
			if count++; count > perTypeLimit {
				break
			}
		}
	}
	return rows.Err()
}

func (s *Service) Search(ctx context.Context, rawQuery string) (*Result, error) {
	q, terms := parseQuery(rawQuery)
	res := &Result{
		Query:       q,
		Groups:      []Group{{Key: "articles", Label: "文章", Hits: []Hit{}}, {Key: "events", Label: "活动", Hits: []Hit{}}, {Key: "members", Label: "成员", Hits: []Hit{}}},
		Articles:    []*ArticleResult{},
		Members:     []*MemberResult{},
		Tournaments: []*TournamentResult{},
	}
	if len(terms) == 0 {
		return res, nil
	}
	if err := s.walk(ctx, `SELECT p.id,p.slug,p.title,a.summary,a.body_plain,IFNULL(c.name,''),p.first_published_at FROM pages p JOIN articles a ON a.page_id=p.id LEFT JOIN article_categories c ON c.id=a.category_id WHERE p.kind='article' AND p.live=1 AND p.is_public=1 AND p.search_public=1 ORDER BY p.last_published_at DESC,p.id DESC`, func(rows *sql.Rows) (bool, error) {
		it := &ArticleResult{}
		var body string
		var first sql.NullString
		if err := rows.Scan(&it.ID, &it.Slug, &it.Title, &it.Summary, &body, &it.CategoryName, &first); err != nil {
			return false, err
		}
		text := it.Title + "\n" + it.Summary + "\n" + body
		if !matches(text, terms) {
			return false, nil
		}
		it.FirstPublishedAt = db.NullTime(first)
		meta := it.CategoryName
		if meta == "" {
			meta = "文章"
		}
		res.Groups[0].add(Hit{it.Title, "/news/" + it.Slug + "/", excerpt(text, terms), meta})
		if len(res.Articles) < perTypeLimit {
			res.Articles = append(res.Articles, it)
		}
		return true, nil
	}); err != nil {
		return nil, fmt.Errorf("搜索文章: %w", err)
	}
	if err := s.walk(ctx, `SELECT id,title,summary,description_plain FROM tournaments WHERE status IN ('published','finished') ORDER BY updated_at DESC,id DESC`, func(rows *sql.Rows) (bool, error) {
		it := &TournamentResult{}
		var desc string
		if err := rows.Scan(&it.ID, &it.Title, &it.Summary, &desc); err != nil {
			return false, err
		}
		text := it.Title + "\n" + it.Summary + "\n" + desc
		if !matches(text, terms) {
			return false, nil
		}
		res.Groups[1].add(Hit{it.Title, fmt.Sprintf("/tournaments/%d/", it.ID), excerpt(text, terms), "活动"})
		if len(res.Tournaments) < perTypeLimit {
			res.Tournaments = append(res.Tournaments, it)
		}
		return true, nil
	}); err != nil {
		return nil, fmt.Errorf("搜索活动: %w", err)
	}
	if err := s.walk(ctx, `SELECT id,nickname,motto FROM users WHERE is_active=1 AND email_verified_at IS NOT NULL ORDER BY nickname,id`, func(rows *sql.Rows) (bool, error) {
		it := &MemberResult{}
		if err := rows.Scan(&it.ID, &it.Nickname, &it.Motto); err != nil || !matches(it.Nickname, terms) {
			return false, err
		}
		res.Groups[2].add(Hit{it.Nickname, fmt.Sprintf("/members/%d/", it.ID), it.Motto, "成员"})
		if len(res.Members) < perTypeLimit {
			res.Members = append(res.Members, it)
		}
		return true, nil
	}); err != nil {
		return nil, fmt.Errorf("搜索成员: %w", err)
	}
	return res, nil
}

func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/search", api.Public, func(ctx *app.Ctx, in SearchIn) (SearchOut, error) {
		res, err := m.svc.Search(ctx.Context, in.Q)
		if err != nil {
			return SearchOut{}, err
		}
		return *res, nil
	}, api.Limit(ratelimit.Search))
}

func caseFold(s string) string {
	var out strings.Builder
	for _, r := range s {
		if r >= 0x13A0 && r <= 0x13F5 {
			out.WriteRune(r)
		} else if r >= 0xAB70 && r <= 0xABBF {
			out.WriteRune(r - 0xAB70 + 0x13A0)
		} else if folded, ok := foldExceptions[r]; ok {
			out.WriteString(folded)
		} else {
			out.WriteRune(unicode.ToLower(r))
		}
	}
	return out.String()
}

var foldExceptions = map[rune]string{
	0xB5: "\u03bc", 0xDF: "ss", 0x130: "i\u0307", 0x149: "\u02bcn", 0x17F: "s", 0x1F0: "j\u030c",
	0x345: "\u03b9", 0x390: "\u03b9\u0308\u0301", 0x3B0: "\u03c5\u0308\u0301", 0x3C2: "\u03c3", 0x3D0: "\u03b2", 0x3D1: "\u03b8",
	0x3D5: "\u03c6", 0x3D6: "\u03c0", 0x3F0: "\u03ba", 0x3F1: "\u03c1", 0x3F5: "\u03b5", 0x587: "\u0565\u0582",
	0x13F8: "\u13f0", 0x13F9: "\u13f1", 0x13FA: "\u13f2", 0x13FB: "\u13f3", 0x13FC: "\u13f4", 0x13FD: "\u13f5",
	0x1C80: "\u0432", 0x1C81: "\u0434", 0x1C82: "\u043e", 0x1C83: "\u0441", 0x1C84: "\u0442", 0x1C85: "\u0442",
	0x1C86: "\u044a", 0x1C87: "\u0463", 0x1C88: "\ua64b", 0x1E96: "h\u0331", 0x1E97: "t\u0308", 0x1E98: "w\u030a",
	0x1E99: "y\u030a", 0x1E9A: "a\u02be", 0x1E9B: "\u1e61", 0x1E9E: "ss", 0x1F50: "\u03c5\u0313", 0x1F52: "\u03c5\u0313\u0300",
	0x1F54: "\u03c5\u0313\u0301", 0x1F56: "\u03c5\u0313\u0342", 0x1F80: "\u1f00\u03b9", 0x1F81: "\u1f01\u03b9", 0x1F82: "\u1f02\u03b9", 0x1F83: "\u1f03\u03b9",
	0x1F84: "\u1f04\u03b9", 0x1F85: "\u1f05\u03b9", 0x1F86: "\u1f06\u03b9", 0x1F87: "\u1f07\u03b9", 0x1F88: "\u1f00\u03b9", 0x1F89: "\u1f01\u03b9",
	0x1F8A: "\u1f02\u03b9", 0x1F8B: "\u1f03\u03b9", 0x1F8C: "\u1f04\u03b9", 0x1F8D: "\u1f05\u03b9", 0x1F8E: "\u1f06\u03b9", 0x1F8F: "\u1f07\u03b9",
	0x1F90: "\u1f20\u03b9", 0x1F91: "\u1f21\u03b9", 0x1F92: "\u1f22\u03b9", 0x1F93: "\u1f23\u03b9", 0x1F94: "\u1f24\u03b9", 0x1F95: "\u1f25\u03b9",
	0x1F96: "\u1f26\u03b9", 0x1F97: "\u1f27\u03b9", 0x1F98: "\u1f20\u03b9", 0x1F99: "\u1f21\u03b9", 0x1F9A: "\u1f22\u03b9", 0x1F9B: "\u1f23\u03b9",
	0x1F9C: "\u1f24\u03b9", 0x1F9D: "\u1f25\u03b9", 0x1F9E: "\u1f26\u03b9", 0x1F9F: "\u1f27\u03b9", 0x1FA0: "\u1f60\u03b9", 0x1FA1: "\u1f61\u03b9",
	0x1FA2: "\u1f62\u03b9", 0x1FA3: "\u1f63\u03b9", 0x1FA4: "\u1f64\u03b9", 0x1FA5: "\u1f65\u03b9", 0x1FA6: "\u1f66\u03b9", 0x1FA7: "\u1f67\u03b9",
	0x1FA8: "\u1f60\u03b9", 0x1FA9: "\u1f61\u03b9", 0x1FAA: "\u1f62\u03b9", 0x1FAB: "\u1f63\u03b9", 0x1FAC: "\u1f64\u03b9", 0x1FAD: "\u1f65\u03b9",
	0x1FAE: "\u1f66\u03b9", 0x1FAF: "\u1f67\u03b9", 0x1FB2: "\u1f70\u03b9", 0x1FB3: "\u03b1\u03b9", 0x1FB4: "\u03ac\u03b9", 0x1FB6: "\u03b1\u0342",
	0x1FB7: "\u03b1\u0342\u03b9", 0x1FBC: "\u03b1\u03b9", 0x1FBE: "\u03b9", 0x1FC2: "\u1f74\u03b9", 0x1FC3: "\u03b7\u03b9", 0x1FC4: "\u03ae\u03b9",
	0x1FC6: "\u03b7\u0342", 0x1FC7: "\u03b7\u0342\u03b9", 0x1FCC: "\u03b7\u03b9", 0x1FD2: "\u03b9\u0308\u0300", 0x1FD3: "\u03b9\u0308\u0301", 0x1FD6: "\u03b9\u0342",
	0x1FD7: "\u03b9\u0308\u0342", 0x1FE2: "\u03c5\u0308\u0300", 0x1FE3: "\u03c5\u0308\u0301", 0x1FE4: "\u03c1\u0313", 0x1FE6: "\u03c5\u0342", 0x1FE7: "\u03c5\u0308\u0342",
	0x1FF2: "\u1f7c\u03b9", 0x1FF3: "\u03c9\u03b9", 0x1FF4: "\u03ce\u03b9", 0x1FF6: "\u03c9\u0342", 0x1FF7: "\u03c9\u0342\u03b9", 0x1FFC: "\u03c9\u03b9",
	0xFB00: "ff", 0xFB01: "fi", 0xFB02: "fl", 0xFB03: "ffi", 0xFB04: "ffl", 0xFB05: "st",
	0xFB06: "st", 0xFB13: "\u0574\u0576", 0xFB14: "\u0574\u0565", 0xFB15: "\u0574\u056b", 0xFB16: "\u057e\u0576", 0xFB17: "\u0574\u056d",
}
