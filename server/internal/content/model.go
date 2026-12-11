package content

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Uniseem/sjtu-ow/server/internal/agenda"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/comments"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/markdown"
)

const (
	KindArticle   = "article"
	KindSitePage  = "site_page"
	KindNewsIndex = "news_index"

	CapArticlesEditAny    app.Cap = "articles.edit_any"
	CapArticlesEditAuthor app.Cap = "articles.edit_author"
	CapArticlesPublishOwn app.Cap = "articles.publish_own"
	CapCategoriesManage   app.Cap = "article_categories.manage"
	CapSitePagesManage    app.Cap = "site_pages.manage"
)

type Store struct{ d *db.DB }

func NewStore(d *db.DB) *Store { return &Store{d: d} }

type Service struct {
	store           *Store
	siteURL         string
	mod             app.ModerationSink
	testEnvironment bool
}

func NewService(store *Store, siteURL string) *Service {
	return &Service{store: store, siteURL: strings.TrimRight(siteURL, "/")}
}
func (s *Service) SetModeration(m app.ModerationSink)   { s.mod = m }
func (s *Service) WithTestEnvironment(on bool) *Service { s.testEnvironment = on; return s }
func (s *Service) validViewer(v *app.Viewer) bool       { return v != nil && !v.Disabled && v.ID > 0 }
func (s *Service) canEditAuthor(v *app.Viewer) bool {
	return s.validViewer(v) && (v.Superuser || v.HasCap(CapArticlesEditAuthor))
}
func (s *Service) isPureSubmitter(v *app.Viewer) bool {
	return s.isPlainWriter(v) && !v.HasRole("tournament_admin")
}
func (s *Service) canEditArticle(v *app.Viewer, p *Page) bool {
	return s.validViewer(v) && (v.Superuser || v.HasCap(CapArticlesEditAny) || (p.OwnerID != nil && *p.OwnerID == v.ID))
}
func (s *Service) canEditScheduleAndSlug(v *app.Viewer) bool {
	return s.validViewer(v) && (v.Superuser || v.HasCap(CapArticlesEditAny) || v.HasRole("certified_author"))
}
func (s *Service) isPlainWriter(v *app.Viewer) bool {
	return s.validViewer(v) && !v.Superuser && !v.HasCap(CapArticlesEditAny) && !v.HasRole("content_editor") && !v.HasRole("certified_author")
}

type Category struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Slug            string    `json:"slug"`
	Description     string    `json:"description"`
	SortOrder       int       `json:"sort_order"`
	AllowSubmission bool      `json:"allow_submission"`
	Version         int64     `json:"version"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	ArticleCount    int       `json:"article_count"`
	CanDelete       bool      `json:"can_delete"`
}

type Page struct {
	Public                bool       `json:"-"`
	ID                    int64      `json:"id"`
	Kind                  string     `json:"kind"`
	Slug                  string     `json:"slug"`
	Title                 string     `json:"title"`
	Live                  bool       `json:"live"`
	HasUnpublishedChanges bool       `json:"has_unpublished_changes"`
	GoLiveAt              *time.Time `json:"go_live_at,omitempty"`
	ExpireAt              *time.Time `json:"expire_at,omitempty"`
	FirstPublishedAt      *time.Time `json:"first_published_at,omitempty"`
	LastPublishedAt       *time.Time `json:"last_published_at,omitempty"`
	LiveRevisionID        *int64     `json:"live_revision_id,omitempty"`
	LatestRevisionID      *int64     `json:"latest_revision_id,omitempty"`
	OwnerID               *int64     `json:"owner_id,omitempty"`
	SeoTitle              string     `json:"seo_title"`
	SearchDescription     string     `json:"search_description"`
	Version               int64      `json:"version"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

type Article struct {
	DraftTitle              *string    `json:"draft_title,omitempty"`
	Expired                 bool       `json:"expired"`
	ApprovedSchedule        bool       `json:"approved_schedule"`
	LatestRevisionCreatedAt *time.Time `json:"latest_revision_created_at"`
	Announced               int        `json:"announced"`
	CanAnnounce             bool       `json:"can_announce"`
	Page
	CategoryID          *int64 `json:"category_id,omitempty"`
	CategoryName        string `json:"category_name,omitempty"`
	CoverImageID        *int64 `json:"cover_image_id,omitempty"`
	Summary             string `json:"summary"`
	BodyMD              string `json:"body_md"`
	BodyHTML            string `json:"body_html"`
	BodyPlain           string `json:"body_plain"`
	CharCount           int    `json:"char_count"`
	ReadingTime         int    `json:"reading_time"`
	AuthorID            *int64 `json:"author_id,omitempty"`
	AuthorName          string `json:"author_name,omitempty"`
	CommentsEnabled     bool   `json:"comments_enabled"`
	RelatedTournamentID *int64 `json:"related_tournament_id,omitempty"`
	SearchText          string `json:"search_text"`
	RendererVersion     int    `json:"renderer_version"`
}

type ArticleRevisionContent struct {
	Title               string     `json:"title"`
	Slug                string     `json:"slug"`
	CategoryID          *int64     `json:"category_id"`
	CoverImageID        *int64     `json:"cover_image_id"`
	Summary             string     `json:"summary"`
	BodyMD              string     `json:"body_md"`
	AuthorID            *int64     `json:"author_id"`
	CommentsEnabled     bool       `json:"comments_enabled"`
	RelatedTournamentID *int64     `json:"related_tournament_id"`
	SeoTitle            string     `json:"seo_title"`
	SearchDescription   string     `json:"search_description"`
	GoLiveAt            *time.Time `json:"go_live_at"`
	ExpireAt            *time.Time `json:"expire_at"`
}

type PageRevision struct {
	ID               int64      `json:"id"`
	PageID           int64      `json:"page_id"`
	AuthorID         *int64     `json:"author_id,omitempty"`
	Content          string     `json:"content"`
	CreatedAt        time.Time  `json:"created_at"`
	ApprovedGoLiveAt *time.Time `json:"approved_go_live_at,omitempty"`
}

type SitePage struct {
	Page
	BodyMD    string `json:"body_md"`
	BodyHTML  string `json:"body_html"`
	BodyPlain string `json:"body_plain"`
}

type (
	NewsAuthorOut struct {
		ID            int64  `json:"id"`
		Nickname      string `json:"nickname"`
		AvatarImageID *int64 `json:"avatar_image_id"`
		IsActive      bool   `json:"is_active"`
	}
	NewsCategoryOut struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	}
	NewsItemOut struct {
		ID                  int64          `json:"id"`
		Slug                string         `json:"slug"`
		Title               string         `json:"title"`
		CategoryName        string         `json:"category_name"`
		CoverImageID        *int64         `json:"cover_image_id,omitempty"`
		DefaultCoverImageID *int64         `json:"default_cover_image_id"`
		Summary             string         `json:"summary"`
		ReadingTime         int            `json:"reading_time"`
		AuthorName          string         `json:"author_name"`
		Author              *NewsAuthorOut `json:"author"`
		FirstPublishedAt    *time.Time     `json:"first_published_at,omitempty"`
		Pinned              bool           `json:"pinned,omitempty"`
	}
	NewsListIn struct {
		Category string `query:"category"`
		Page     int    `query:"page"`
		PageSize int    `query:"page_size"`
	}
	NewsListOut struct {
		Total             int               `json:"total"`
		Page              int               `json:"page"`
		PageSize          int               `json:"page_size"`
		Items             []*NewsItemOut    `json:"items"`
		Categories        []NewsCategoryOut `json:"categories"`
		IntroHTML         string            `json:"intro_html"`
		Title             string            `json:"title"`
		SeoTitle          string            `json:"seo_title"`
		SearchDescription string            `json:"search_description"`
	}
	HeadingOut struct {
		Level int    `json:"level"`
		Text  string `json:"text"`
		ID    string `json:"id"`
	}
	ArticleAuthorOut struct {
		UserID        int64  `json:"user_id"`
		Nickname      string `json:"nickname"`
		AvatarImageID *int64 `json:"avatar_image_id"`
		IsActive      bool   `json:"is_active"`
		Motto         string `json:"motto"`
	}
	ArticleNeighbourOut struct {
		Slug  string `json:"slug"`
		Title string `json:"title"`
	}
	ArticleTournamentOut struct {
		ID                   int64      `json:"id"`
		Title                string     `json:"title"`
		Phase                string     `json:"phase"`
		StartsAt             *time.Time `json:"starts_at"`
		RegistrationOpensAt  *time.Time `json:"registration_opens_at"`
		RegistrationClosesAt *time.Time `json:"registration_closes_at"`
		CoverImageID         *int64     `json:"cover_image_id"`
		DefaultCoverImageID  *int64     `json:"default_cover_image_id"`
		SJTUOnly             bool       `json:"sjtu_only"`
	}
	NewsDetailOut struct {
		ID                  int64                        `json:"id"`
		Slug                string                       `json:"slug"`
		Title               string                       `json:"title"`
		CategoryName        string                       `json:"category_name"`
		CoverImageID        *int64                       `json:"cover_image_id,omitempty"`
		Summary             string                       `json:"summary"`
		BodyHTML            string                       `json:"body_html"`
		CharCount           int                          `json:"char_count"`
		ReadingTime         int                          `json:"reading_time"`
		AuthorName          string                       `json:"author_name"`
		CommentsEnabled     bool                         `json:"comments_enabled"`
		RelatedTournamentID *int64                       `json:"related_tournament_id,omitempty"`
		FirstPublishedAt    *time.Time                   `json:"first_published_at,omitempty"`
		Headings            []*HeadingOut                `json:"headings"`
		CategorySlug        string                       `json:"category_slug"`
		DefaultCoverImageID *int64                       `json:"default_cover_image_id"`
		Author              *ArticleAuthorOut            `json:"author"`
		AuthorArticleCount  int                          `json:"author_article_count"`
		LastPublishedAt     *time.Time                   `json:"last_published_at"`
		CommentTotal        int                          `json:"comment_total"`
		Older               *ArticleNeighbourOut         `json:"older"`
		Newer               *ArticleNeighbourOut         `json:"newer"`
		Related             []*NewsItemOut               `json:"related"`
		Tournament          *ArticleTournamentOut        `json:"tournament"`
		SeoTitle            string                       `json:"seo_title"`
		SearchDescription   string                       `json:"search_description"`
		Thread              *comments.ListCommentsResult `json:"thread,omitempty"`
	}
	HomePinsOut struct {
		Items []*NewsItemOut `json:"items"`
	}
	HomeAge struct {
		Years int `json:"years"`
		Days  int `json:"days"`
	}
	HomeStatsOut struct {
		MemberCount   int      `json:"member_count"`
		ActivityCount int      `json:"activity_count"`
		FoundedOn     string   `json:"founded_on,omitempty"`
		Age           *HomeAge `json:"age,omitempty"`
		HeroImageID   *int64   `json:"hero_image_id,omitempty"`
		QQGroupURL    string   `json:"qq_group_url,omitempty"`
	}
	HomeFeatureTournament struct {
		ID                   int64  `json:"id"`
		Title                string `json:"title"`
		Phase                string `json:"phase"`
		PhaseLabel           string `json:"phase_label"`
		SignupCount          int    `json:"signup_count"`
		StartsAt             string `json:"starts_at,omitempty"`
		RegistrationOpensAt  string `json:"registration_opens_at,omitempty"`
		RegistrationClosesAt string `json:"registration_closes_at,omitempty"`
		CoverImageID         *int64 `json:"cover_image_id,omitempty"`
		Facts                string `json:"facts"`
		DefaultCoverImageID  *int64 `json:"default_cover_image_id"`
	}
	HomeNoticeItem struct {
		ID             int64  `json:"id"`
		Slug           string `json:"slug"`
		Title          string `json:"title"`
		Month          int    `json:"month"`
		Day            int    `json:"day"`
		PublishedAtRaw string `json:"published_at_raw"`
	}
	HomePageOut struct {
		Stats             *HomeStatsOut          `json:"stats"`
		FeatureTournament *HomeFeatureTournament `json:"feature_tournament,omitempty"`
		News              []*NewsItemOut         `json:"news"`
		Notices           []*HomeNoticeItem      `json:"notices"`
		Agenda            []agenda.Item          `json:"agenda"`
	}
)

var ReservedSlugs = map[string]struct{}{
	"admin": {}, "wagtail": {}, "accounts": {}, "comments": {}, "documents": {}, "me": {}, "api": {}, "auth": {},
	"scrims": {}, "tournaments": {}, "teams": {}, "members": {}, "news": {}, "search": {}, "static": {}, "media": {},
	"sitemap.xml": {}, "robots.txt": {},
}

var nonSlugChars = regexp.MustCompile(`[^\p{L}\p{N}\-_]+`)

func IsSafeRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_'
}

func Slugify(title string) string {
	slug := strings.Trim(nonSlugChars.ReplaceAllString(strings.TrimSpace(strings.ToLower(title)), "-"), "-_")
	if r := []rune(slug); len(r) > 60 {
		slug = strings.Trim(string(r[:60]), "-_")
	}
	if slug == "" {
		slug = "article"
	}
	if _, ok := ReservedSlugs[slug]; ok {
		slug += "-article"
	}
	return slug
}

func checkSlugAvailable(ctx context.Context, q db.DBTX, kind, slug string, excludePageID int64) (bool, error) {
	var count int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM pages WHERE kind=? AND slug=? AND id!=?`, kind, slug, excludePageID).Scan(&count)
	return count == 0, err
}

func resolveUniqueSlug(ctx context.Context, q db.DBTX, kind, base string, pageID int64) (string, error) {
	if _, ok := ReservedSlugs[base]; ok {
		base += "-article"
	}
	candidate := base
	for i := 1; i <= 1000; i++ {
		ok, err := checkSlugAvailable(ctx, q, kind, candidate, pageID)
		if err != nil || ok {
			return candidate, err
		}
		candidate = fmt.Sprintf("%s-%d", base, i+1)
	}
	return "", fmt.Errorf("无法为 %q 生成唯一的 slug", base)
}

func renderArticleBody(bodyMD, title, summary, siteURL string) (html, plain string, words, reading int, search string, err error) {
	rawHTML, stats, err := markdown.Render(bodyMD, siteURL, nil)
	if err != nil {
		return "", "", 0, 0, "", err
	}
	html = rawHTML
	if anchored, headings := markdown.AnchorHeadings(rawHTML); len(headings) >= 3 {
		html = anchored
	}
	plain = markdown.PlainHTML(html)
	words = markdown.WordCount(plain)
	reading = markdown.ReadingMinutes(words, stats.Images, stats.Videos)
	search = strings.ToLower(fmt.Sprintf("%s\n%s\n%s", title, summary, plain))
	return html, plain, words, reading, search, nil
}

func articleDraft(a *Article) ArticleRevisionContent {
	return ArticleRevisionContent{
		Title: a.Title, Slug: a.Slug, CategoryID: a.CategoryID, CoverImageID: a.CoverImageID,
		Summary: a.Summary, BodyMD: a.BodyMD, AuthorID: a.AuthorID, CommentsEnabled: a.CommentsEnabled,
		RelatedTournamentID: a.RelatedTournamentID, SeoTitle: a.SeoTitle, SearchDescription: a.SearchDescription,
		GoLiveAt: a.GoLiveAt, ExpireAt: a.ExpireAt,
	}
}

func revisionObject(content string) (map[string]json.RawMessage, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(content), &obj); err != nil || obj == nil {
		return nil, fmt.Errorf("修订不是有效JSON对象")
	}
	return obj, nil
}

func revisionField(obj map[string]json.RawMessage, names ...string) (json.RawMessage, bool) {
	for _, n := range names {
		if v, ok := obj[n]; ok {
			return v, true
		}
	}
	return nil, false
}

func revisionText(obj map[string]json.RawMessage, dst *string, names ...string) error {
	if raw, ok := revisionField(obj, names...); ok {
		if err := json.Unmarshal(raw, dst); err != nil {
			return fmt.Errorf("修订字段%s不是文本", names[0])
		}
	}
	return nil
}

func revisionID(obj map[string]json.RawMessage, dst **int64, names ...string) error {
	if raw, ok := revisionField(obj, names...); ok {
		if string(raw) == "null" {
			*dst = nil
			return nil
		}
		var id int64
		if err := json.Unmarshal(raw, &id); err != nil || id <= 0 {
			return fmt.Errorf("修订字段%s的编号无效", names[0])
		}
		*dst = &id
	}
	return nil
}

func revisionTime(obj map[string]json.RawMessage, dst **time.Time, name string) error {
	raw, ok := revisionField(obj, name)
	if !ok {
		return nil
	}
	if string(raw) == "null" {
		*dst = nil
		return nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return fmt.Errorf("修订字段%s的时间无效", name)
	}
	if strings.TrimSpace(text) == "" {
		*dst = nil
		return nil
	}
	parsed, err := db.ParseUTC(text)
	if err != nil {
		return fmt.Errorf("修订字段%s的时间无效: %w", name, err)
	}
	*dst = &parsed
	return nil
}

func readArticleRevisionContent(content string, fallback ArticleRevisionContent) (ArticleRevisionContent, error) {
	res := fallback
	obj, err := revisionObject(content)
	if err != nil {
		return res, err
	}
	for _, f := range []struct {
		t *string
		n []string
	}{
		{&res.Title, []string{"title"}}, {&res.Slug, []string{"slug"}}, {&res.Summary, []string{"summary"}},
		{&res.BodyMD, []string{"body_md", "body"}}, {&res.SeoTitle, []string{"seo_title"}}, {&res.SearchDescription, []string{"search_description"}},
	} {
		if err := revisionText(obj, f.t, f.n...); err != nil {
			return res, err
		}
	}
	for _, f := range []struct {
		t **int64
		n []string
	}{
		{&res.CategoryID, []string{"category_id", "category"}}, {&res.CoverImageID, []string{"cover_image_id", "cover_image"}},
		{&res.AuthorID, []string{"author_id", "author"}}, {&res.RelatedTournamentID, []string{"related_tournament_id", "related_tournament"}},
	} {
		if err := revisionID(obj, f.t, f.n...); err != nil {
			return res, err
		}
	}
	if raw, ok := revisionField(obj, "comments_enabled"); ok {
		if err := json.Unmarshal(raw, &res.CommentsEnabled); err != nil {
			return res, fmt.Errorf("修订字段comments_enabled不是布尔值")
		}
	}
	if err := revisionTime(obj, &res.GoLiveAt, "go_live_at"); err != nil {
		return res, err
	}
	return res, revisionTime(obj, &res.ExpireAt, "expire_at")
}

func toInt64(v any) (int64, bool) {
	switch val := v.(type) {
	case int:
		return int64(val), true
	case int64:
		return val, true
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) || val > 9007199254740991 || val < -9007199254740991 || math.Trunc(val) != val {
			return 0, false
		}
		return int64(val), true
	case json.Number:
		n, err := val.Int64()
		return n, err == nil
	default:
		return 0, false
	}
}
