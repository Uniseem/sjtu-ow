package content

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/notify"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/markdown"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/Uniseem/sjtu-ow/server/internal/tournaments"
)

const (
	KindArticle, KindSitePage, KindNewsIndex = "article", "site_page", "news_index"
	CapArticlesEditAny                       = app.Cap("articles.edit_any")
	CapArticlesEditAuthor                    = app.Cap("articles.edit_author")
	CapArticlesPublishOwn                    = app.Cap("articles.publish_own")
	CapCategoriesManage                      = app.Cap("article_categories.manage")
	CapSitePagesManage                       = app.Cap("site_pages.manage")

	pageColumns    = `p.id,p.kind,p.slug,p.title,p.live,p.has_unpublished_changes,p.go_live_at,p.expire_at,p.first_published_at,p.last_published_at,p.live_revision_id,p.latest_revision_id,p.owner_id,p.seo_title,p.search_description,p.version,p.created_at,p.updated_at,p.is_public`
	articleColumns = pageColumns + `,a.category_id,IFNULL(c.name,''),a.cover_image_id,a.summary,a.body_md,a.body_html,a.body_plain,a.char_count,a.reading_time,a.author_id,IFNULL(u.nickname,''),a.comments_enabled,a.related_tournament_id,a.search_text,a.renderer_version,p.expired,EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL),(SELECT latest.created_at FROM page_revisions latest WHERE latest.id=p.latest_revision_id)`
	articleFromSQL = ` FROM pages p JOIN articles a ON a.page_id=p.id LEFT JOIN article_categories c ON c.id=a.category_id LEFT JOIN users u ON u.id=a.author_id `
)

var (
	shanghai      = time.FixedZone("Asia/Shanghai", 8*3600)
	nonSlugChars  = regexp.MustCompile(`[^\p{L}\p{N}\-_]+`)
	ReservedSlugs = map[string]struct{}{
		"admin": {}, "wagtail": {}, "accounts": {}, "comments": {}, "documents": {}, "me": {}, "api": {}, "auth": {},
		"tournaments": {}, "teams": {}, "members": {}, "news": {}, "search": {}, "static": {}, "media": {}, "sitemap.xml": {}, "robots.txt": {},
	}
	articleFields = map[string]bool{
		"title": true, "summary": true, "body_md": true, "category_id": true, "cover_image_id": true, "author_id": true,
		"comments_enabled": true, "related_tournament_id": true, "slug": true, "seo_title": true, "search_description": true, "go_live_at": true, "expire_at": true,
	}
	revAliases         = [][2]string{{"body", "body_md"}, {"category", "category_id"}, {"cover_image", "cover_image_id"}, {"author", "author_id"}, {"related_tournament", "related_tournament_id"}, {"intro", "intro_md"}}
	articlePreviewTmpl = template.Must(template.New("article-preview").Parse(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>{{.Title}} · 草稿预览</title>{{if .Description}}<meta name="description" content="{{.Description}}">{{end}}{{if .Stylesheet}}<link rel="stylesheet" href="{{.Stylesheet}}">{{end}}</head><body><main id="main" class="flex-1"><header class="c-cover">{{if .CoverURL}}<img src="{{.CoverURL}}" alt="" width="2400" height="1200">{{end}}<div class="c-cover__body"><nav class="c-crumbs" aria-label="位置"><a href="/">首页</a><span class="c-crumbs__sep">/</span><a href="/news/">资讯</a><span class="c-crumbs__sep">/</span><a href="{{.CategoryURL}}">{{.Category}}</a></nav><p><a href="{{.CategoryURL}}" class="c-tag c-tag--accent">{{.Category}}</a></p><h1 class="c-cover__title">{{.Title}}</h1>{{if .Summary}}<p class="c-cover__summary">{{.Summary}}</p>{{end}}<ul class="c-cover__facts c-article__meta" aria-label="文章信息">{{if .Author}}<li><span class="c-article__author">{{.Author.Nickname}}</span></li>{{end}}{{if .Published}}<li><time class="font-numeric" datetime="{{.PublishedISO}}">{{.Published}}</time></li>{{end}}<li>约 <span class="font-numeric">{{.ReadingTime}}</span> 分钟</li><li><span class="font-numeric">{{.CharCount}}</span> 字</li></ul></div></header><div class="c-reading{{if .Headings}} c-reading--toc{{end}}">{{if .Headings}}<details class="c-toc c-toc--fold"><summary>目录</summary><ol class="c-toc__list">{{range .Headings}}<li class="c-toc__item c-toc__item--h{{.Level}}"><a href="#{{.ID}}">{{.Text}}</a></li>{{end}}</ol></details><nav class="c-toc c-toc--side" aria-label="目录"><p class="c-toc__head">目录</p><ol class="c-toc__list">{{range .Headings}}<li class="c-toc__item c-toc__item--h{{.Level}}"><a href="#{{.ID}}">{{.Text}}</a></li>{{end}}</ol></nav>{{end}}<article class="c-article"><div class="c-prose">{{.Body}}</div>{{if .Author}}<aside class="c-author" aria-label="作者">{{if .AuthorAvatarURL}}<img src="{{.AuthorAvatarURL}}" alt="" width="88" height="88" loading="lazy">{{end}}<div class="min-w-0"><p class="c-author__name"><a href="/members/{{.Author.UserID}}/">{{.Author.Nickname}}</a></p>{{if .Author.Motto}}<p class="c-author__motto">“{{.Author.Motto}}”</p>{{end}}<p class="c-author__meta">在本站发表了 <span class="font-numeric">{{.AuthorCount}}</span> 篇文章</p></div></aside>{{end}}</article></div></main></body></html>`))
)

type (
	Store   struct{ d *db.DB }
	Service struct {
		store           *Store
		siteURL         string
		mod             app.ModerationSink
		testEnvironment bool
	}
	Module struct {
		svc               *Service
		previewResolver   api.ViewerResolver
		previewStylesheet string
		previews          struct {
			mu        sync.Mutex
			documents map[string]contentPreview
		}
	}
	contentPreview struct {
		OwnerID int64
		HTML    string
		Expires time.Time
	}
	categoryFields struct {
		Name            string `json:"name"`
		Slug            string `json:"slug"`
		Description     string `json:"description"`
		SortOrder       int    `json:"sort_order"`
		AllowSubmission bool   `json:"allow_submission"`
	}
	Category struct {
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
	RevMeta struct {
		Expired                 bool       `json:"expired"`
		ApprovedSchedule        bool       `json:"approved_schedule"`
		LatestRevisionCreatedAt *time.Time `json:"latest_revision_created_at"`
	}
	Page struct {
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
	Article struct {
		DraftTitle *string `json:"draft_title,omitempty"`
		RevMeta
		Announced   int  `json:"announced"`
		CanAnnounce bool `json:"can_announce"`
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
	ArticleRevisionContent struct {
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
	PageRevision struct {
		ID, PageID       int64
		AuthorID         *int64
		Content          string
		CreatedAt        time.Time
		ApprovedGoLiveAt *time.Time
	}
	SitePage struct {
		Page
		BodyMD, BodyHTML, BodyPlain string
	}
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
	NewsItemCore struct {
		ID                  int64      `json:"id"`
		Slug                string     `json:"slug"`
		Title               string     `json:"title"`
		CategoryName        string     `json:"category_name"`
		CoverImageID        *int64     `json:"cover_image_id,omitempty"`
		DefaultCoverImageID *int64     `json:"default_cover_image_id"`
		Summary             string     `json:"summary"`
		ReadingTime         int        `json:"reading_time"`
		AuthorName          string     `json:"author_name"`
		FirstPublishedAt    *time.Time `json:"first_published_at,omitempty"`
	}
	NewsItemOut struct {
		NewsItemCore
		Author *NewsAuthorOut `json:"author"`
		Pinned bool           `json:"pinned,omitempty"`
	}
	NewsListIn struct {
		Category string `query:"category"`
		Page     int    `query:"page"`
		PageSize int    `query:"page_size"`
	}
	NewsListOut struct {
		api.PageOut[*NewsItemOut]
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
		NewsItemCore
		BodyHTML            string                `json:"body_html"`
		CharCount           int                   `json:"char_count"`
		CommentsEnabled     bool                  `json:"comments_enabled"`
		RelatedTournamentID *int64                `json:"related_tournament_id,omitempty"`
		Headings            []*HeadingOut         `json:"headings"`
		CategorySlug        string                `json:"category_slug"`
		Author              *ArticleAuthorOut     `json:"author"`
		AuthorArticleCount  int                   `json:"author_article_count"`
		LastPublishedAt     *time.Time            `json:"last_published_at"`
		CommentTotal        int                   `json:"comment_total"`
		Older               *ArticleNeighbourOut  `json:"older"`
		Newer               *ArticleNeighbourOut  `json:"newer"`
		Related             []*NewsItemOut        `json:"related"`
		Tournament          *ArticleTournamentOut `json:"tournament"`
		SeoTitle            string                `json:"seo_title"`
		SearchDescription   string                `json:"search_description"`
		Thread              *ListCommentsResult   `json:"thread,omitempty"`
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
		Stats             *HomeStatsOut            `json:"stats"`
		FeatureTournament *HomeFeatureTournament   `json:"feature_tournament,omitempty"`
		News              []*NewsItemOut           `json:"news"`
		Notices           []*HomeNoticeItem        `json:"notices"`
		Agenda            []tournaments.AgendaItem `json:"agenda"`
	}
	CreateDraftInput struct {
		Title      string `json:"title"`
		CategoryID *int64 `json:"category_id"`
		Summary    string `json:"summary"`
		BodyMD     string `json:"body_md"`
	}
	CreateDraftResult struct {
		ID       int64  `json:"id"`
		Location string `json:"location"`
		Version  int64  `json:"version"`
	}
	SaveDraftInput  = api.BodyPatchIn
	SaveDraftResult struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		Values  map[string]any      `json:"values,omitempty"`
		SavedAt time.Time           `json:"saved_at"`
	}
	SiteDraftPatchIn    = api.BodyPatchIn
	SiteDraftPublishIn  = api.BaseVersionIn
	PublishInput        = api.BaseVersionIn
	SiteDraftPublishOut struct {
		Version         int64     `json:"version"`
		Live            bool      `json:"live"`
		LastPublishedAt time.Time `json:"last_published_at"`
	}
	ArticleCapabilities struct {
		Edit         bool `json:"edit"`
		Publish      bool `json:"publish"`
		Unpublish    bool `json:"unpublish"`
		Delete       bool `json:"delete"`
		Announce     bool `json:"announce"`
		EditAuthor   bool `json:"edit_author"`
		EditComments bool `json:"edit_comments"`
		EditSchedule bool `json:"edit_schedule"`
	}
	ArticleCategoryChoice struct {
		ID              int64  `json:"id"`
		Name            string `json:"name"`
		AllowSubmission bool   `json:"allow_submission"`
	}
	ArticleAuthorChoice struct {
		ID       int64  `json:"id"`
		Nickname string `json:"nickname"`
		Label    string `json:"label"`
	}
	ArticleTournamentChoice struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	}
	ArticleVerdict struct {
		ID        int64   `json:"id"`
		Risk      string  `json:"risk"`
		Reason    string  `json:"reason"`
		Quote     string  `json:"quote"`
		CheckedAt *string `json:"checked_at"`
	}
	AdminArticleDetailOut struct {
		Capabilities ArticleCapabilities       `json:"capabilities"`
		Guide        bool                      `json:"guide"`
		Categories   []ArticleCategoryChoice   `json:"categories"`
		Authors      []ArticleAuthorChoice     `json:"authors"`
		Tournaments  []ArticleTournamentChoice `json:"tournaments"`
		PreviewURL   *string                   `json:"preview_url"`
		Announced    int                       `json:"announced"`
		Verdict      *ArticleVerdict           `json:"verdict"`
		Article      *Article                  `json:"article"`
		Revision     *ArticleRevisionContent   `json:"revision,omitempty"`
		Version      int64                     `json:"version"`
	}
	AdminListArticlesIn struct {
		Q        string `query:"q"`
		Status   string `query:"status"`
		Mine     bool   `query:"mine"`
		Category string `query:"category"`
		Page     int    `query:"page"`
		PageSize int    `query:"page_size"`
	}
	AdminListArticlesOut struct {
		Categories []ArticleCategoryChoice `json:"categories,omitempty"`
		api.PageOut[*Article]
	}
	ArticleRevisionItem struct {
		ID        int64     `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UserID    *int64    `json:"user_id"`
		UserName  string    `json:"user_name"`
		Title     string    `json:"title"`
		Live      bool      `json:"live"`
		Latest    bool      `json:"latest"`
		Scheduled bool      `json:"scheduled"`
	}
	ArticleRevisionListOut struct {
		Items                 []ArticleRevisionItem `json:"items"`
		CurrentVersion        int64                 `json:"current_version"`
		HasUnpublishedChanges bool                  `json:"has_unpublished_changes"`
	}
	ArticleRevisionIn struct {
		ID       api.ID `path:"id"`
		Revision api.ID `path:"revision"`
	}
	ArticleRevisionOut struct {
		Revision   ArticleRevisionItem    `json:"revision"`
		Draft      ArticleRevisionContent `json:"draft"`
		PreviewURL *string                `json:"preview_url"`
		CanRestore bool                   `json:"can_restore"`
		Version    int64                  `json:"version"`
	}
	PlainPageDraft struct {
		Title             string `json:"title"`
		BodyMD            string `json:"body_md"`
		SeoTitle          string `json:"seo_title"`
		SearchDescription string `json:"search_description"`
	}
	PlainPageItem struct {
		RevMeta
		LastPublishedAt       *time.Time `json:"last_published_at"`
		ID                    int64      `json:"id"`
		Slug                  string     `json:"slug"`
		Title                 string     `json:"title"`
		DraftTitle            *string    `json:"draft_title"`
		Live                  bool       `json:"live"`
		HasUnpublishedChanges bool       `json:"has_unpublished_changes"`
		UpdatedAt             time.Time  `json:"updated_at"`
		Version               int64      `json:"version"`
	}
	PlainPageDetail struct {
		BodyHTML   string         `json:"body_html"`
		Page       PlainPageItem  `json:"page"`
		Draft      PlainPageDraft `json:"draft"`
		Version    int64          `json:"version"`
		PreviewURL *string        `json:"preview_url"`
		CanPublish bool           `json:"can_publish"`
	}
	PlainPagePatchOut = api.PatchOut[PlainPageDraft]
	HomeDraft         struct {
		ArticleIDs []int64 `json:"article_ids"`
	}
	NewsDraft struct {
		IntroMD string `json:"intro_md"`
	}
	scopeDraftBody[T any] struct {
		Live                  bool       `json:"live"`
		LastPublishedAt       *time.Time `json:"last_published_at"`
		ID                    int64      `json:"id"`
		Version               int64      `json:"version"`
		Draft                 T          `json:"draft"`
		HasUnpublishedChanges bool       `json:"has_unpublished_changes"`
		PreviewURL            *string    `json:"preview_url"`
		CanPublish            bool       `json:"can_publish"`
	}
	HomeDraftOut = scopeDraftBody[HomeDraft]
	NewsDraftOut struct {
		IntroMD string `json:"intro_md"`
		scopeDraftBody[NewsDraft]
	}
	PinnedArticleItem struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
		Live  bool   `json:"live"`
	}
	SitePartsOut struct {
		Pinned []PinnedArticleItem `json:"pinned"`
		Items  []PlainPageItem     `json:"items"`
		Home   HomeDraftOut        `json:"home"`
		News   NewsDraftOut        `json:"news"`
	}
	catWrap struct {
		Category *Category `json:"category"`
	}
	articleWrap struct {
		Article *Article `json:"article"`
	}
	wrapScan struct {
		row  db.Scanner
		tail []any
	}
	urlSet struct {
		XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []urlEntry
	}
	urlEntry struct {
		XMLName xml.Name `xml:"url"`
		Loc     string   `xml:"loc"`
		LastMod string   `xml:"lastmod,omitempty"`
	}
	SitePageOut struct {
		Slug              string     `json:"slug"`
		Title             string     `json:"title"`
		BodyHTML          string     `json:"body_html"`
		SeoTitle          string     `json:"seo_title"`
		SearchDescription string     `json:"search_description"`
		LastPublishedAt   *time.Time `json:"last_published_at"`
	}
)

func (w wrapScan) Scan(args ...any) error { return w.row.Scan(append(args, w.tail...)...) }
func NewStore(d *db.DB) *Store            { return &Store{d: d} }
func NewService(store *Store, siteURL string) *Service {
	return &Service{store: store, siteURL: strings.TrimRight(siteURL, "/")}
}
func (s *Service) SetModeration(m app.ModerationSink)           { s.mod = m }
func (s *Service) WithTestEnvironment(on bool) *Service         { s.testEnvironment = on; return s }
func NewModule(svc *Service) *Module                            { return &Module{svc: svc} }
func (m *Module) SetPreviewResolver(resolve api.ViewerResolver) { m.previewResolver = resolve }
func (m *Module) SetPreviewStylesheet(path string) {
	if strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") && !strings.ContainsAny(path, "\\\r\n") {
		m.previewStylesheet = path
	}
}
func (s *Service) validViewer(v *app.Viewer) bool { return v != nil && !v.Disabled && v.ID > 0 }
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
func IsSafeRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_'
}
func Slugify(title string) string {
	slug := strings.Trim(nonSlugChars.ReplaceAllString(strings.TrimSpace(strings.ToLower(title)), "-"), "-_")
	if r := []rune(slug); len(r) > 60 {
		slug = strings.Trim(string(r[:60]), "-_")
	}
	slug = api.If(slug == "", "article", slug)
	if _, ok := ReservedSlugs[slug]; ok {
		slug += "-article"
	}
	return slug
}
func checkSlugAvailable(ctx context.Context, q db.DBTX, kind, slug string, excludePageID int64) (bool, error) {
	n, err := db.Count(ctx, q, "SELECT COUNT(*) FROM pages WHERE kind=? AND slug=? AND id!=?", kind, slug, excludePageID)
	return n == 0, err
}
func resolveUniqueSlug(ctx context.Context, q db.DBTX, kind, base string, pageID int64) (string, error) {
	if _, ok := ReservedSlugs[base]; ok {
		base += "-article"
	}
	for i, cand := 1, base; i <= 1000; i, cand = i+1, fmt.Sprintf("%s-%d", base, i+1) {
		if ok, err := checkSlugAvailable(ctx, q, kind, cand, pageID); err != nil || ok {
			return cand, err
		}
	}
	return "", fmt.Errorf("无法为 %q 生成唯一的 slug", base)
}
func fillRenderedArticle(a *Article, siteURL string, anchorMin int) ([]markdown.Heading, error) {
	rawHTML, stats, err := markdown.Render(a.BodyMD, siteURL, nil)
	if err != nil {
		return nil, err
	}
	anchored, headings := markdown.AnchorHeadings(rawHTML)
	a.BodyHTML = api.If(len(headings) >= anchorMin, anchored, rawHTML)
	a.BodyPlain = markdown.PlainHTML(a.BodyHTML)
	a.CharCount, a.SearchText = markdown.WordCount(a.BodyPlain), strings.ToLower(fmt.Sprintf("%s\n%s\n%s", a.Title, a.Summary, a.BodyPlain))
	a.ReadingTime = markdown.ReadingMinutes(a.CharCount, stats.Images, stats.Videos)
	return headings, nil
}
func articleDraft(a *Article) ArticleRevisionContent {
	return ArticleRevisionContent{
		Title: a.Title, Slug: a.Slug, CategoryID: a.CategoryID, CoverImageID: a.CoverImageID, Summary: a.Summary, BodyMD: a.BodyMD,
		AuthorID: a.AuthorID, CommentsEnabled: a.CommentsEnabled, RelatedTournamentID: a.RelatedTournamentID,
		SeoTitle: a.SeoTitle, SearchDescription: a.SearchDescription, GoLiveAt: a.GoLiveAt, ExpireAt: a.ExpireAt,
	}
}
func unmarshalRevisionJSON[T any](content string, fallback T) (T, error) {
	res := fallback
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(content), &obj); err != nil || obj == nil {
		return res, fmt.Errorf("修订不是有效JSON对象")
	}
	for _, pair := range revAliases {
		if _, hasNew := obj[pair[1]]; !hasNew {
			if raw, hasOld := obj[pair[0]]; hasOld {
				obj[pair[1]] = raw
			}
		}
	}
	for _, k := range []string{"category_id", "cover_image_id", "author_id", "related_tournament_id"} {
		if raw, ok := obj[k]; ok && string(raw) != "null" {
			var id int64
			if err := json.Unmarshal(raw, &id); err != nil || id <= 0 {
				return res, fmt.Errorf("修订字段%s的编号无效", k)
			}
		}
	}
	for _, k := range []string{"go_live_at", "expire_at"} {
		if raw, ok := obj[k]; ok && string(raw) != "null" {
			var s string
			if json.Unmarshal(raw, &s) != nil {
				return res, fmt.Errorf("修订字段%s的时间无效", k)
			}
			if strings.TrimSpace(s) == "" {
				obj[k] = json.RawMessage("null")
			} else if t, err := db.ParseUTC(s); err != nil {
				return res, fmt.Errorf("修订字段%s的时间无效: %w", k, err)
			} else {
				obj[k], _ = json.Marshal(t.UTC().Format(time.RFC3339Nano))
			}
		}
	}
	norm, _ := json.Marshal(obj)
	return res, json.Unmarshal(norm, &res)
}
func toInt64(v any) (int64, bool) {
	switch val := v.(type) {
	case int:
		return int64(val), true
	case int64:
		return val, true
	case float64:
		ok := !math.IsNaN(val) && !math.IsInf(val, 0) && val <= 9007199254740991 && val >= -9007199254740991 && math.Trunc(val) == val
		return api.If(ok, int64(val), 0), ok
	case json.Number:
		n, err := val.Int64()
		return n, err == nil
	}
	return 0, false
}
func scanArticle(row db.Scanner) (*Article, error) {
	var a Article
	var live, unpub, comm, rendVer, pub, exp, sched int
	var goLive, expire, firstPub, lastPub, created, updated, revised sql.NullString
	var catID, coverID, authorID, tourID sql.NullInt64
	if err := row.Scan(
		&a.ID, &a.Kind, &a.Slug, &a.Title, &live, &unpub, &goLive, &expire, &firstPub, &lastPub,
		&a.LiveRevisionID, &a.LatestRevisionID, &a.OwnerID, &a.SeoTitle, &a.SearchDescription, &a.Version, &created, &updated, &pub,
		&catID, &a.CategoryName, &coverID, &a.Summary, &a.BodyMD, &a.BodyHTML, &a.BodyPlain, &a.CharCount, &a.ReadingTime,
		&authorID, &a.AuthorName, &comm, &tourID, &a.SearchText, &rendVer, &exp, &sched, &revised,
	); err != nil {
		return nil, err
	}
	a.Live, a.Public, a.HasUnpublishedChanges, a.Expired, a.ApprovedSchedule, a.CommentsEnabled, a.RendererVersion = live == 1, pub == 1, unpub == 1, exp == 1, sched == 1, comm == 1, rendVer
	a.LatestRevisionCreatedAt, a.GoLiveAt, a.ExpireAt, a.FirstPublishedAt, a.LastPublishedAt = db.NullTime(revised), db.NullTime(goLive), db.NullTime(expire), db.NullTime(firstPub), db.NullTime(lastPub)
	a.CreatedAt, a.UpdatedAt = db.MustTime(created.String), db.MustTime(updated.String)
	a.CategoryID, a.CoverImageID, a.AuthorID, a.RelatedTournamentID = db.NullInt64(catID), db.NullInt64(coverID), db.NullInt64(authorID), db.NullInt64(tourID)
	return &a, nil
}
func getArticleBy(ctx context.Context, q db.DBTX, col string, val any) (*Article, error) {
	a, err := scanArticle(q.QueryRowContext(ctx, `SELECT `+articleColumns+articleFromSQL+`WHERE p.`+col+`=? AND p.kind='article'`, val))
	return api.If(errors.Is(err, sql.ErrNoRows), nil, a), api.If(errors.Is(err, sql.ErrNoRows), nil, err)
}
func getArticleByID(ctx context.Context, q db.DBTX, pageID int64) (*Article, error) {
	return getArticleBy(ctx, q, "id", pageID)
}
func getLatestRevision(ctx context.Context, q db.DBTX, pageID int64) (*PageRevision, error) {
	return db.QueryOpt(ctx, q, func(r db.Scanner) (rev PageRevision, err error) {
		authID, appGoLive, created := sql.NullInt64{}, sql.NullString{}, ""
		err = r.Scan(&rev.ID, &rev.PageID, &authID, &rev.Content, &created, &appGoLive)
		rev.AuthorID, rev.ApprovedGoLiveAt, rev.CreatedAt = db.NullInt64(authID), db.NullTime(appGoLive), db.MustTime(created)
		return rev, err
	}, "SELECT id,page_id,author_id,content,created_at,approved_go_live_at FROM page_revisions WHERE page_id=? ORDER BY id DESC LIMIT 1", pageID)
}
func scanCategory(r db.Scanner) (c Category, err error) {
	var created, updated string
	var allow int
	err = r.Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.SortOrder, &allow, &c.Version, &created, &updated)
	c.AllowSubmission, c.CreatedAt, c.UpdatedAt = allow == 1, db.MustTime(created), db.MustTime(updated)
	return c, err
}
func getCategoryByID(ctx context.Context, q db.DBTX, id int64) (*Category, error) {
	return db.QueryOpt(ctx, q, scanCategory, "SELECT id,name,slug,description,sort_order,allow_submission,version,created_at,updated_at FROM article_categories WHERE id=?", id)
}
func getSitePageBySlug(ctx context.Context, q db.DBTX, slug string) (*SitePage, error) {
	var sp SitePage
	var live, unpub, pub int
	var goLive, expire, firstPub, lastPub, created, updated sql.NullString
	err := q.QueryRowContext(ctx, `SELECT `+pageColumns+`,sp.body_md,sp.body_html,sp.body_plain FROM pages p JOIN site_pages sp ON sp.page_id=p.id WHERE p.slug=? AND p.kind='site_page'`, slug).Scan(
		&sp.ID, &sp.Kind, &sp.Slug, &sp.Title, &live, &unpub, &goLive, &expire, &firstPub, &lastPub,
		&sp.LiveRevisionID, &sp.LatestRevisionID, &sp.OwnerID, &sp.SeoTitle, &sp.SearchDescription, &sp.Version, &created, &updated, &pub, &sp.BodyMD, &sp.BodyHTML, &sp.BodyPlain,
	)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return nil, api.If(errors.Is(err, sql.ErrNoRows), nil, err)
	}
	sp.FirstPublishedAt, sp.LastPublishedAt, sp.Live, sp.Public, sp.HasUnpublishedChanges = db.NullTime(firstPub), db.NullTime(lastPub), live == 1, pub == 1, unpub == 1
	sp.CreatedAt, sp.UpdatedAt = db.MustTime(created.String), db.MustTime(updated.String)
	return &sp, nil
}
func utcTimeOrder(col string) string {
	return "substr(" + col + ",1,19) || '.' || substr(rtrim(substr(" + col + ",21),'Z') || '000000000',1,9)"
}
func newsCoreOf(a *Article, covers []media.PoolImage) NewsItemCore {
	return NewsItemCore{
		ID: a.ID, Slug: a.Slug, Title: a.Title, CategoryName: a.CategoryName, CoverImageID: a.CoverImageID,
		DefaultCoverImageID: media.PickCover(covers, a.ID, 0), Summary: a.Summary, ReadingTime: a.ReadingTime,
		AuthorName: a.AuthorName, FirstPublishedAt: a.FirstPublishedAt,
	}
}
func loadNewsItems(ctx context.Context, q db.DBTX, articles []*Article, covers []media.PoolImage) ([]*NewsItemOut, error) {
	var uids []int64
	seen := map[int64]bool{}
	for _, a := range articles {
		if a.AuthorID != nil && !seen[*a.AuthorID] {
			seen[*a.AuthorID], uids = true, append(uids, *a.AuthorID)
		}
	}
	authors := map[int64]*NewsAuthorOut{}
	if ph, args := db.InClause(uids); ph != "" {
		roles := map[int64]string{}
		if _, err := db.QueryAll(ctx, q, func(r db.Scanner) (int64, error) {
			var a NewsAuthorOut
			var active int
			var main, flex string
			err := r.Scan(&a.ID, &a.Nickname, &a.AvatarImageID, &active, &main, &flex)
			if a.IsActive = active == 1; !a.IsActive {
				a.AvatarImageID = nil
			} else if a.AvatarImageID == nil {
				roles[a.ID] = accounts.AvatarRole(main, flex)
			}
			authors[a.ID] = &a
			return a.ID, err
		}, "SELECT id,nickname,avatar_image_id,is_active,main_role,flex_roles FROM users WHERE id IN ("+ph+")", args...); err != nil {
			return nil, err
		}
		if len(roles) > 0 {
			avatars, err := media.LoadPool(ctx, q, "default_avatar")
			if err != nil {
				return nil, err
			}
			for id, role := range roles {
				authors[id].AvatarImageID = media.PickAvatar(avatars, id, role)
			}
		}
	}
	out := make([]*NewsItemOut, len(articles))
	for i, a := range articles {
		out[i] = &NewsItemOut{NewsItemCore: newsCoreOf(a, covers)}
		if a.AuthorID != nil {
			out[i].Author = authors[*a.AuthorID]
		}
	}
	return out, nil
}
func loadArticleAuthor(ctx context.Context, q db.DBTX, id *int64) (*ArticleAuthorOut, error) {
	if id == nil {
		return nil, nil
	}
	out, active, main, flex := ArticleAuthorOut{}, 0, "", ""
	err := q.QueryRowContext(ctx, "SELECT id,nickname,avatar_image_id,is_active,motto,main_role,flex_roles FROM users WHERE id=?", *id).Scan(&out.UserID, &out.Nickname, &out.AvatarImageID, &active, &out.Motto, &main, &flex)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return nil, api.If(errors.Is(err, sql.ErrNoRows), nil, err)
	}
	if out.IsActive = active == 1; !out.IsActive {
		out.AvatarImageID = nil
	} else if out.AvatarImageID == nil {
		pool, err := media.LoadPool(ctx, q, "default_avatar")
		if err != nil {
			return nil, err
		}
		out.AvatarImageID = media.PickAvatar(pool, out.UserID, accounts.AvatarRole(main, flex))
	}
	return &out, nil
}
func (s *Service) HomePage(ctx *app.Ctx) (*HomePageOut, error) {
	now, pool := ctx.Now(), s.store.d.ReadPool()
	var pub HomePageOut
	agenda := []tournaments.AgendaItem{}
	err := db.Parallel(
		func() (e error) {
			pub, e = db.Cached(s.store.d, fmt.Sprintf("home:%d", now.Unix()/2), func() (HomePageOut, error) {
				res := HomePageOut{Stats: &HomeStatsOut{}, News: []*NewsItemOut{}, Notices: []*HomeNoticeItem{}}
				covers, chosen, signups, articles, pins := []media.PoolImage(nil), (*tournaments.Tournament)(nil), 0, []*Article(nil), map[int64]bool{}
				if err := db.Parallel(
					func() error {
						st, founded, qq, hero := db.NewStep(ctx.Context, pool), sql.NullString{}, sql.NullString{}, sql.NullInt64{}
						st.Scan("SELECT (SELECT COUNT(*) FROM users WHERE is_active=1 AND email_verified_at IS NOT NULL),(SELECT COUNT(*) FROM tournaments WHERE status IN ('published','finished'))", nil, &res.Stats.MemberCount, &res.Stats.ActivityCount)
						st.ScanOpt("SELECT founded_on,hero_image_id,qq_group_url FROM site_settings WHERE id=1", nil, &founded, &hero, &qq)
						res.Stats.FoundedOn, res.Stats.QQGroupURL, res.Stats.HeroImageID = founded.String, qq.String, db.NullInt64(hero)
						e := st.Err
						db.Assign(&e, &res.Stats.Age, func() (*HomeAge, error) { return communityAge(founded.String, now, shanghai) })
						return e
					},
					func() (e error) { covers, e = media.LoadPool(ctx.Context, pool, "default_cover"); return },
					func() error {
						cands, e := tournaments.HomeCandidates(ctx.Context, pool)
						if e == nil {
							if chosen = homeFeature(cands, now); chosen != nil {
								signups, e = db.Count(ctx.Context, pool, "SELECT COUNT(*) FROM individual_signups WHERE tournament_id=?", chosen.ID)
							}
						}
						return e
					},
					func() (e error) {
						articles, e = db.QueryAll(ctx.Context, pool, func(r db.Scanner) (*Article, error) {
							var pin sql.NullInt64
							item, err := scanArticle(wrapScan{row: r, tail: []any{&pin}})
							if err == nil {
								pins[item.ID] = pin.Valid
							}
							return item, err
						}, "SELECT "+articleColumns+",hp.article_page_id"+articleFromSQL+"LEFT JOIN (SELECT hp.article_page_id,hp.sort_order FROM home_pins hp JOIN pages pp ON pp.id=hp.article_page_id WHERE pp.live=1 AND pp.is_public=1 ORDER BY hp.sort_order LIMIT 3) hp ON hp.article_page_id=p.id WHERE p.live=1 AND p.is_public=1 ORDER BY CASE WHEN hp.article_page_id IS NULL THEN 1 ELSE 0 END,hp.sort_order,"+utcTimeOrder("p.first_published_at")+" DESC,"+utcTimeOrder("p.last_published_at")+" DESC,p.id ASC LIMIT 4")
						return
					},
					func() (e error) {
						res.Notices, e = db.QueryAll(ctx.Context, pool, func(r db.Scanner) (*HomeNoticeItem, error) {
							var item HomeNoticeItem
							var at sql.NullString
							if err := r.Scan(&item.ID, &item.Slug, &item.Title, &at); err != nil {
								return nil, err
							}
							if at.Valid && at.String != "" {
								t, err := db.ParseUTC(at.String)
								if err != nil {
									return nil, err
								}
								item.PublishedAtRaw, t = db.FormatUTC(t), t.In(shanghai)
								item.Month, item.Day = int(t.Month()), t.Day()
							}
							return &item, nil
						}, "SELECT p.id,p.slug,p.title,p.first_published_at FROM pages p JOIN articles a ON a.page_id=p.id JOIN article_categories c ON c.id=a.category_id WHERE p.live=1 AND p.is_public=1 AND c.slug IN ('notice','event-notice') ORDER BY "+utcTimeOrder("p.first_published_at")+" DESC,"+utcTimeOrder("p.last_published_at")+" DESC,p.id ASC LIMIT 5")
						return
					},
				); err != nil {
					return res, err
				}
				if chosen != nil {
					res.FeatureTournament = featureOut(chosen, signups, now, shanghai, media.PickCover(covers, chosen.ID, 13))
				}
				news, err := loadNewsItems(ctx.Context, pool, articles, covers)
				for _, item := range news {
					item.Pinned = pins[item.ID]
				}
				res.News = news
				return res, err
			})
			return
		},
		func() (e error) {
			if s.validViewer(ctx.Viewer) {
				agenda, e = tournaments.AgendaItems(ctx.Context, pool, ctx.Viewer.ID, now, tournaments.AgendaMaxItems)
			}
			return
		},
	)
	return &HomePageOut{Stats: pub.Stats, FeatureTournament: pub.FeatureTournament, News: pub.News, Notices: pub.Notices, Agenda: agenda}, err
}
func communityAge(raw string, now time.Time, loc *time.Location) (*HomeAge, error) {
	if raw == "" {
		return nil, nil
	}
	founded, err := time.Parse("2006-01-02", raw)
	if err != nil {
		if founded, err = db.ParseUTC(raw); err != nil {
			return nil, fmt.Errorf("社区成立日期: %w", err)
		}
		founded = founded.In(loc)
	}
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	today, founded := day(now.In(loc)), day(founded)
	if founded.After(today) {
		return nil, nil
	}
	anniv := func(y int) time.Time {
		return time.Date(y, founded.Month(), min(founded.Day(), time.Date(y, founded.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()), 0, 0, 0, 0, time.UTC)
	}
	years := today.Year() - founded.Year() - api.If(anniv(today.Year()).After(today), 1, 0)
	return &HomeAge{Years: years, Days: int(today.Sub(anniv(founded.Year()+years)).Hours() / 24)}, nil
}
func homeFeature(candidates []*tournaments.Tournament, now time.Time) *tournaments.Tournament {
	var open, ahead, finished *tournaments.Tournament
	when := func(t *tournaments.Tournament) *time.Time {
		return api.If(t.StartsAt != nil, t.StartsAt, t.RegistrationOpensAt)
	}
	earlier := func(a, b *time.Time) bool { return a != nil && (b == nil || a.Before(*b)) }
	for _, t := range candidates {
		switch p := t.Phase(now); {
		case p == "open" && (open == nil || earlier(t.RegistrationClosesAt, open.RegistrationClosesAt)):
			open = t
		case (p == "upcoming" || p == "closed") && (ahead == nil || earlier(when(t), when(ahead))):
			ahead = t
		case p == "finished" && finished == nil:
			finished = t
		}
	}
	return api.If(open != nil, open, api.If(ahead != nil, ahead, finished))
}
func featureOut(t *tournaments.Tournament, signups int, now time.Time, loc *time.Location, cover *int64) *HomeFeatureTournament {
	phase, facts := t.Phase(now), "个人报名"
	labels := map[string]string{"open": "报名中", "upcoming": "即将开始报名", "closed": "报名已截止", "finished": "已结束"}
	if phase == "open" && t.RegistrationClosesAt != nil {
		facts += " · 报名截止 " + t.RegistrationClosesAt.In(loc).Format("01.02 15:04")
	} else if phase == "upcoming" && t.RegistrationOpensAt != nil {
		facts += " · " + t.RegistrationOpensAt.In(loc).Format("01.02 15:04") + " 开放报名"
	}
	if t.StartsAt != nil {
		facts += api.If(phase == "finished", " · "+t.StartsAt.In(loc).Format("2006.01.02"), " · "+t.StartsAt.In(loc).Format("01.02")+" 活动")
	}
	if phase != "upcoming" && signups > 0 {
		facts += fmt.Sprintf(" · 已报名 %d 人", signups)
	}
	fmtOpt := func(p *time.Time) string {
		if p == nil {
			return ""
		}
		return db.FormatUTC(*p)
	}
	return &HomeFeatureTournament{
		ID: t.ID, Title: t.Title, Phase: phase, PhaseLabel: labels[phase], SignupCount: signups,
		StartsAt: fmtOpt(t.StartsAt), RegistrationOpensAt: fmtOpt(t.RegistrationOpensAt), RegistrationClosesAt: fmtOpt(t.RegistrationClosesAt),
		CoverImageID: t.CoverImageID, DefaultCoverImageID: cover, Facts: facts,
	}
}
func (s *Service) NewsPage(ctx *app.Ctx, in NewsListIn) (NewsListOut, error) {
	pool, indexID, intro, title, seo, desc := s.store.d.ReadPool(), int64(0), "", "", "", ""
	if err := api.Found(pool.QueryRowContext(ctx.Context, "SELECT p.id,n.intro,p.title,p.seo_title,p.search_description FROM pages p JOIN news_index n ON n.page_id=p.id WHERE p.kind='news_index' AND p.slug='news' AND p.live=1 AND p.is_public=1").Scan(&indexID, &intro, &title, &seo, &desc), "页面不存在"); err != nil {
		return NewsListOut{}, err
	}
	pageSize := api.If(in.PageSize < 1 || in.PageSize > 50, 12, in.PageSize)
	where, args := "p.kind='article' AND p.live=1 AND p.is_public=1 AND p.parent_id=?", []any{indexID}
	if cat := strings.TrimSpace(in.Category); cat != "" {
		where, args = where+" AND c.slug=?", append(args, cat)
	}
	categories, introHTML, total, covers := []NewsCategoryOut(nil), "", 0, []media.PoolImage(nil)
	err := db.Parallel(
		func() (e error) {
			categories, e = db.QueryAll(ctx.Context, pool, func(r db.Scanner) (item NewsCategoryOut, err error) { return item, r.Scan(&item.Slug, &item.Name) }, "SELECT slug,name FROM article_categories WHERE name<>'' AND slug<>'' ORDER BY sort_order,name")
			return
		},
		func() (e error) { introHTML, _, e = markdown.Render(intro, s.siteURL, nil); return },
		func() (e error) {
			total, e = db.Count(ctx.Context, pool, "SELECT COUNT(*) FROM pages p JOIN articles a ON a.page_id=p.id LEFT JOIN article_categories c ON c.id=a.category_id WHERE "+where, args...)
			return
		},
		func() (e error) { covers, e = media.LoadPool(ctx.Context, pool, "default_cover"); return },
	)
	lastPage := max(1, (total+pageSize-1)/pageSize)
	page := api.If(in.Page == 0, 1, api.If(in.Page < 1 || in.Page > lastPage, lastPage, in.Page))
	articles, items := []*Article(nil), []*NewsItemOut(nil)
	db.Assign(&err, &articles, func() ([]*Article, error) {
		return db.QueryAll(ctx.Context, pool, scanArticle, "SELECT "+articleColumns+articleFromSQL+"WHERE "+where+" ORDER BY "+utcTimeOrder("p.first_published_at")+" DESC,"+utcTimeOrder("p.last_published_at")+" DESC,p.id ASC LIMIT ? OFFSET ?", append(args, pageSize, (page-1)*pageSize)...)
	})
	db.Assign(&err, &items, func() ([]*NewsItemOut, error) { return loadNewsItems(ctx.Context, pool, articles, covers) })
	return NewsListOut{PageOut: api.PageOut[*NewsItemOut]{Total: total, Page: page, PageSize: pageSize, Items: items}, Categories: categories, IntroHTML: introHTML, Title: title, SeoTitle: seo, SearchDescription: desc}, err
}
func (s *Service) ArticlePage(ctx *app.Ctx, slug string) (NewsDetailOut, error) {
	article, err := getArticleBy(ctx.Context, s.store.d.ReadPool(), "slug", slug)
	if err != nil || article == nil || !article.Live || !article.Public {
		return NewsDetailOut{}, api.ErrOr(err, api.NotFound("文章不存在"))
	}
	return s.articleProjection(ctx, article)
}
func (s *Service) articleProjection(ctx *app.Ctx, article *Article) (NewsDetailOut, error) {
	pool := s.store.d.ReadPool()
	_, headings := markdown.AnchorHeadings(article.BodyHTML)
	headingOuts := make([]*HeadingOut, len(headings))
	for i, h := range headings {
		headingOuts[i] = &HeadingOut{Level: h.Level, Text: h.Text, ID: h.Anchor}
	}
	covers, err := media.LoadPool(ctx.Context, pool, "default_cover")
	if err != nil {
		return NewsDetailOut{}, err
	}
	out := NewsDetailOut{
		NewsItemCore: newsCoreOf(article, covers), BodyHTML: article.BodyHTML, CharCount: article.CharCount,
		CommentsEnabled: article.CommentsEnabled, RelatedTournamentID: article.RelatedTournamentID, Headings: headingOuts,
		LastPublishedAt: article.LastPublishedAt, SeoTitle: article.SeoTitle, SearchDescription: article.SearchDescription, Related: []*NewsItemOut{},
	}
	isMod := s.validViewer(ctx.Viewer) && ctx.Viewer.HasCap(CapCommentsModerate)
	neighbour := func(cmp, ord string, dst **ArticleNeighbourOut) func() error {
		return func() (e error) {
			if article.FirstPublishedAt != nil {
				stamp := article.FirstPublishedAt.UTC().Format("2006-01-02T15:04:05.000000000")
				*dst, e = db.QueryOpt(ctx.Context, pool, func(r db.Scanner) (n ArticleNeighbourOut, err error) { return n, r.Scan(&n.Slug, &n.Title) }, "SELECT p.slug,p.title FROM pages p WHERE p.kind='article' AND p.live=1 AND p.is_public=1 AND p.parent_id IS NOT NULL AND p.parent_id IS (SELECT parent_id FROM pages WHERE id=?) AND "+utcTimeOrder("p.first_published_at")+" "+cmp+" ? ORDER BY "+utcTimeOrder("p.first_published_at")+" "+ord+",p.id ASC LIMIT 1", article.ID, stamp)
			}
			return
		}
	}
	err = db.Parallel(
		func() error {
			if article.CategoryID == nil {
				return nil
			}
			cat, e := getCategoryByID(ctx.Context, pool, *article.CategoryID)
			if cat != nil {
				out.CategorySlug = cat.Slug
			}
			return e
		},
		func() (e error) { out.Author, e = loadArticleAuthor(ctx.Context, pool, article.AuthorID); return },
		func() (e error) {
			if article.AuthorID != nil {
				out.AuthorArticleCount, e = db.Count(ctx.Context, pool, "SELECT COUNT(*) FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.live=1 AND p.is_public=1 AND a.author_id=?", *article.AuthorID)
			}
			return
		},
		func() (e error) { out.CommentTotal, e = s.store.CountRoots(ctx.Context, article.ID, isMod); return },
		neighbour("<", "DESC", &out.Older),
		neighbour(">", "ASC", &out.Newer),
		func() error {
			related, e := db.QueryAll(ctx.Context, pool, scanArticle, "SELECT "+articleColumns+articleFromSQL+"WHERE p.live=1 AND p.is_public=1 AND a.category_id IS ? AND p.id<>? ORDER BY "+utcTimeOrder("p.first_published_at")+" DESC,"+utcTimeOrder("p.last_published_at")+" DESC,p.id ASC LIMIT 3", article.CategoryID, article.ID)
			if e == nil {
				out.Related, e = loadNewsItems(ctx.Context, pool, related, covers)
			}
			return e
		},
		func() error {
			if article.RelatedTournamentID == nil {
				return nil
			}
			t, e := tournaments.GetTournament(ctx.Context, pool, *article.RelatedTournamentID)
			if e == nil && t != nil && t.IsPublic() {
				out.Tournament = &ArticleTournamentOut{ID: t.ID, Title: t.Title, Phase: t.Phase(ctx.Now()), StartsAt: t.StartsAt, RegistrationOpensAt: t.RegistrationOpensAt, RegistrationClosesAt: t.RegistrationClosesAt, CoverImageID: t.CoverImageID, DefaultCoverImageID: media.PickCover(covers, t.ID, 13), SJTUOnly: t.SjtuOnly}
			}
			return e
		},
	)
	return out, err
}
func (s *Service) GenerateSitemap(ctx context.Context, _ time.Time) (string, error) {
	q, urls := s.store.d.ReadPool(), []urlEntry(nil)
	for _, st := range []struct {
		q, p string
		a    []any
	}{{"SELECT slug,IFNULL(last_published_at,'') FROM pages WHERE kind=? AND live=1 AND is_public=1 ORDER BY id", "/news/", []any{KindArticle}}, {"SELECT slug,IFNULL(last_published_at,'') FROM pages WHERE kind=? AND live=1 AND is_public=1 ORDER BY id", "/", []any{KindSitePage}}, {"SELECT id,updated_at FROM tournaments WHERE status IN ('published','finished') ORDER BY id", "/tournaments/", nil}} {
		entries, err := db.QueryAll(ctx, q, func(r db.Scanner) (urlEntry, error) {
			var key, mod, lastMod string
			err := r.Scan(&key, &mod)
			for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
				if t, e := time.Parse(layout, mod); e == nil {
					lastMod = t.In(shanghai).Format("2006-01-02")
					break
				}
			}
			return urlEntry{Loc: s.siteURL + st.p + key + "/", LastMod: lastMod}, err
		}, st.q, st.a...)
		if err != nil {
			return "", err
		}
		urls = append(urls, entries...)
	}
	out, err := xml.MarshalIndent(urlSet{URLs: urls}, "", "  ")
	return xml.Header + string(out) + "\n", err
}
func (s *Service) GenerateRobots() string {
	return api.If(s.testEnvironment, "User-agent: *\nDisallow: /\n",
		"User-agent: *\nDisallow: /admin/\nDisallow: /wagtail/\nDisallow: /me/\nDisallow: /accounts/\nDisallow: /_fragments/\nDisallow: /_styleguide/\nDisallow: /search/\nSitemap: "+s.siteURL+"/sitemap.xml\n")
}
func (s *Service) AnnounceKind() notify.Kind {
	return notify.Kind{
		Key: notify.KindArticle, Noun: "这篇文章", CanSend: s.canEditAuthor,
		Load: func(ctx context.Context, q db.DBTX, id int64) (*notify.Subject, error) {
			title, live, scheduled, goLive := "", 0, 0, sql.NullString{}
			err := q.QueryRowContext(ctx, "SELECT title,live,(SELECT schedule.approved_go_live_at FROM page_revisions schedule WHERE schedule.page_id=pages.id AND schedule.approved_go_live_at IS NOT NULL ORDER BY schedule.id DESC LIMIT 1),EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=pages.id AND schedule.approved_go_live_at IS NOT NULL) FROM pages WHERE id=? AND kind='article'", id).Scan(&title, &live, &goLive, &scheduled)
			if errors.Is(err, sql.ErrNoRows) || err != nil {
				return nil, api.If(errors.Is(err, sql.ErrNoRows), nil, err)
			}
			return &notify.Subject{Title: title, Live: live == 1, GoLiveAt: api.If(live == 0 && scheduled == 1, db.NullTime(goLive), nil)}, nil
		},
		Letter: func(ctx context.Context, q db.DBTX, id int64, unsubscribe string, _ time.Time) (mail.Letter, error) {
			title, slug, summary, category := "", "", "", sql.NullString{}
			if err := q.QueryRowContext(ctx, "SELECT p.title,p.slug,a.summary,c.name FROM pages p JOIN articles a ON a.page_id=p.id LEFT JOIN article_categories c ON c.id=a.category_id WHERE p.id=?", id).Scan(&title, &slug, &summary, &category); err != nil {
				return mail.Letter{}, err
			}
			kind := api.If(category.Valid && category.String != "", category.String, "文章")
			return mail.Letter{Subject: kind + "：" + title, Lead: "社团发布了一篇" + kind + "「" + title + "」。", Paragraphs: api.If(summary != "", []string{summary}, nil), Action: []string{"阅读全文", s.siteURL + "/news/" + slug + "/"}, Reason: "你收到这封邮件，是因为你在社区开着「活动通知」。", Unsubscribe: unsubscribe}, nil
		},
	}
}
func (s *Service) requireEditableArticle(ctx *app.Ctx, pageID int64) (*Article, error) {
	if !s.validViewer(ctx.Viewer) {
		return nil, api.Unauthorized("要先登录")
	}
	raw, err := getArticleByID(ctx.Context, s.store.d.ReadPool(), pageID)
	cur, err := api.Require(raw, err, "文章不存在")
	if err == nil && !s.canEditArticle(ctx.Viewer, &cur.Page) {
		return nil, api.Forbidden()
	}
	return cur, err
}
func (s *Service) validateArticleChanges(ctx *app.Ctx, changes map[string]any, currentCover *int64) (map[string][]string, error) {
	f, pool := api.FieldErrors{}, s.store.d.ReadPool()
	for key, value := range changes {
		if f.AddIf(!articleFields[key], key, "这个字段不能修改") {
			continue
		}
		switch key {
		case "title", "summary", "body_md", "slug", "seo_title", "search_description":
			text, ok := value.(string)
			limit := api.If(key == "title" || key == "slug" || key == "seo_title", 255, api.If(key == "body_md", 1024*1024, 1000))
			if f.AddIf(!ok, key, "格式无效") || f.AddIf((key == "body_md" && len(text) > limit) || (key != "body_md" && utf8.RuneCountInString(text) > limit), key, fmt.Sprintf("内容不超过%d字", limit)) {
				continue
			}
			if key == "slug" {
				f.AddIf(strings.IndexFunc(strings.TrimSpace(text), func(r rune) bool { return !IsSafeRune(r) }) >= 0, key, "网址片段只能包含文字、数字、连字符和下划线")
			}
			f.AddIf((key == "slug" || key == "seo_title" || key == "search_description") && !s.canEditScheduleAndSlug(ctx.Viewer), key, "没有权限修改这个字段")
		case "author_id", "cover_image_id", "related_tournament_id":
			if key == "author_id" && f.AddIf(!s.canEditAuthor(ctx.Viewer), key, "没有权限修改这个字段") || value == nil {
				continue
			}
			id, ok := toInt64(value)
			if f.AddIf(!ok || id <= 0, key, api.If(key == "author_id", "作者编号无效", "编号无效")) {
				continue
			}
			switch key {
			case "author_id":
				n, err := db.Count(ctx.Context, pool, "SELECT COUNT(*) FROM users WHERE id=? AND is_active=1", id)
				if err != nil {
					return nil, err
				}
				f.AddIf(n != 1, key, "作者不存在或已停用")
			case "cover_image_id":
				allowed, err := media.CanChooseImage(ctx.Context, pool, ctx.Viewer, id)
				if err != nil {
					return nil, err
				}
				f.AddIf(!allowed && (currentCover == nil || *currentCover != id), key, "请选择有权限使用的图片")
			default:
				n, err := db.Count(ctx.Context, pool, "SELECT COUNT(*) FROM tournaments WHERE id=?", id)
				if err != nil {
					return nil, err
				}
				f.AddIf(n != 1, key, "关联对象不存在")
			}
		case "category_id":
			if value != nil {
				if id, ok := toInt64(value); !f.AddIf(!ok || id <= 0, key, "分类编号无效") {
					var exists, allowed int
					if err := pool.QueryRowContext(ctx.Context, "SELECT COUNT(*),COALESCE(MAX(allow_submission),0) FROM article_categories WHERE id=?", id).Scan(&exists, &allowed); err != nil {
						return nil, err
					}
					_ = f.AddIf(exists != 1, key, "分类不存在") || f.AddIf(s.isPureSubmitter(ctx.Viewer) && allowed != 1, key, "请选择开放投稿的分类")
				}
			}
		case "comments_enabled":
			_, ok := value.(bool)
			f.AddIf(!ok, key, "评论开关格式无效")
			f.AddIf(s.isPureSubmitter(ctx.Viewer), key, "没有权限修改这个字段")
		case "go_live_at", "expire_at":
			if !f.AddIf(!s.canEditScheduleAndSlug(ctx.Viewer), key, "没有权限修改这个字段") && value != nil {
				_, ok := value.(string)
				f.AddIf(!ok, key, "时间格式无效")
			}
		}
	}
	return f, nil
}
func coverWriteCheck(viewer *app.Viewer, chosen, previous *int64) func(context.Context, *db.Tx) error {
	return func(ctx context.Context, tx *db.Tx) error {
		if chosen == nil || (previous != nil && *chosen == *previous) {
			return nil
		}
		allowed, err := media.CanChooseImage(ctx, tx, viewer, *chosen)
		return api.If[error](err == nil && !allowed, api.Forbidden(), err)
	}
}
func articleStale(ctx context.Context, q db.DBTX, id int64) error {
	var version int64
	var content sql.NullString
	if err := api.Found(q.QueryRowContext(ctx, "SELECT p.version,r.content FROM pages p LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.id=? AND p.kind='article'", id).Scan(&version, &content), "文章不存在"); err != nil {
		return err
	}
	article, err := getArticleByID(ctx, q, id)
	if err != nil || article == nil {
		return err
	}
	draft := articleDraft(article)
	if content.Valid {
		if draft, err = unmarshalRevisionJSON(content.String, draft); err != nil {
			return err
		}
	}
	return api.Stale(map[string]any{"version": version, "values": draft})
}
func upsertPageRevisionTx(ctx context.Context, tx *db.Tx, pageID, authorID int64, content string, now time.Time) (int64, error) {
	var latest, live *int64
	if err := tx.QueryRowContext(ctx, "SELECT latest_revision_id,live_revision_id FROM pages WHERE id=?", pageID).Scan(&latest, &live); err != nil {
		return 0, err
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	if latest != nil && (live == nil || *live != *latest) {
		var revAuthor *int64
		var created string
		var sched sql.NullString
		if err := tx.QueryRowContext(ctx, "SELECT author_id,created_at,approved_go_live_at FROM page_revisions WHERE id=? AND page_id=?", *latest, pageID).Scan(&revAuthor, &created, &sched); err != nil {
			return 0, err
		}
		if at, err := db.ParseUTC(created); err == nil && revAuthor != nil && *revAuthor == authorID && !sched.Valid && now.Sub(at) >= 0 && now.Sub(at) < 30*time.Minute {
			_, err = tx.ExecContext(ctx, "UPDATE page_revisions SET content=?,created_at=? WHERE id=? AND page_id=?", content, stamp, *latest, pageID)
			return *latest, err
		}
	}
	return db.InsertID(ctx, tx, "INSERT INTO page_revisions (page_id,author_id,content,created_at) VALUES (?,?,?,?)", pageID, authorID, content, stamp)
}
func saveArticleDraftTx(ctx context.Context, d *db.DB, pageID, baseVersion int64, revContent string, authorID int64, reuse bool, nowT time.Time, check func(context.Context, *db.Tx) error) (int64, error) {
	now, newVer := nowT.UTC().Format(time.RFC3339Nano), int64(0)
	return newVer, d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		var curVer, revID int64
		if err := api.Found(tx.QueryRowContext(c, "SELECT version FROM pages WHERE id=? AND kind='article'", pageID).Scan(&curVer), "文章不存在"); err != nil || curVer != baseVersion {
			return api.ErrOr(err, articleStale(c, tx, pageID))
		}
		if check != nil {
			if err := check(c, tx); err != nil {
				return err
			}
		}
		var err error
		if reuse {
			revID, err = upsertPageRevisionTx(c, tx, pageID, authorID, revContent, nowT)
		} else {
			revID, err = db.InsertID(c, tx, "INSERT INTO page_revisions (page_id,author_id,content,created_at) VALUES (?,?,?,?)", pageID, authorID, revContent, now)
		}
		if err == nil {
			newVer, err = curVer+1, db.Exec(c, tx, "UPDATE pages SET version=version+1,latest_revision_id=?,has_unpublished_changes=1,updated_at=? WHERE id=?", revID, now, pageID)
		}
		return err
	})
}
func (s *Service) CreateDraft(ctx *app.Ctx, in CreateDraftInput) (*CreateDraftResult, error) {
	if !s.validViewer(ctx.Viewer) {
		return nil, api.Unauthorized("要先登录")
	}
	if !ctx.Viewer.CanUse("article_submit") {
		return nil, api.Forbidden()
	}
	checks := map[string]any{"title": in.Title, "summary": in.Summary, "body_md": in.BodyMD}
	if in.CategoryID != nil {
		checks["category_id"] = *in.CategoryID
	}
	if fields, err := s.validateArticleChanges(ctx, checks, nil); err != nil || len(fields) > 0 {
		return nil, api.ErrOr(err, api.InvalidFields(fields))
	}
	title := strings.TrimSpace(in.Title)
	slug, err := resolveUniqueSlug(ctx.Context, s.store.d.ReadPool(), KindArticle, Slugify(title), 0)
	if err != nil {
		return nil, err
	}
	ownerID, now := ctx.Viewer.ID, ctx.Now().UTC().Format(time.RFC3339Nano)
	revBytes, _ := json.Marshal(ArticleRevisionContent{Title: title, Slug: slug, CategoryID: in.CategoryID, Summary: in.Summary, BodyMD: in.BodyMD, AuthorID: &ownerID, CommentsEnabled: true})
	var pageID, revID int64
	err = s.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		st := tx.Step(c)
		st.InsertID(&pageID, "INSERT INTO pages (kind,slug,title,live,has_unpublished_changes,owner_id,seo_title,search_description,version,created_at,updated_at,parent_id) VALUES ('article',?,?,0,1,?,'','',1,?,?,(SELECT id FROM pages WHERE kind='news_index' AND slug='news' LIMIT 1))", slug, title, ownerID, now, now)
		st.Exec("INSERT INTO articles (page_id,category_id,summary,body_md,body_html,body_plain,char_count,reading_time,author_id,comments_enabled,search_text,renderer_version) VALUES (?,?,?,?,'','',0,0,?,1,'',1)", pageID, in.CategoryID, in.Summary, in.BodyMD, ownerID)
		st.InsertID(&revID, "INSERT INTO page_revisions (page_id,author_id,content,created_at) VALUES (?,?,?,?)", pageID, ownerID, string(revBytes), now)
		st.Exec("UPDATE pages SET latest_revision_id=? WHERE id=?", revID, pageID)
		return st.Err
	})
	return &CreateDraftResult{ID: pageID, Location: fmt.Sprintf("/admin/articles/%d", pageID), Version: 1}, err
}
func (s *Service) SaveDraft(ctx *app.Ctx, pageID int64, in SaveDraftInput) (*SaveDraftResult, error) {
	curArticle, err := s.requireEditableArticle(ctx, pageID)
	if err != nil {
		return nil, err
	}
	pool := s.store.d.ReadPool()
	revContent, err := loadLatestDraft(ctx.Context, pool, curArticle)
	if err != nil {
		return nil, api.Invalid("修订内容无法读取")
	}
	prevCover, prevExpire := revContent.CoverImageID, revContent.ExpireAt
	fieldErrors, err := s.validateArticleChanges(ctx, in.Changes, prevCover)
	if err != nil {
		return nil, err
	}
	savedFields, retValues := []string{}, map[string]any{}
	idPtr := func(v any) *int64 {
		if v == nil {
			return nil
		}
		n, _ := toInt64(v)
		return &n
	}
	strTargets := map[string]*string{"title": &revContent.Title, "summary": &revContent.Summary, "body_md": &revContent.BodyMD, "seo_title": &revContent.SeoTitle, "search_description": &revContent.SearchDescription}
	idTargets := map[string]**int64{"category_id": &revContent.CategoryID, "cover_image_id": &revContent.CoverImageID, "related_tournament_id": &revContent.RelatedTournamentID}
	for k, v := range in.Changes {
		if len(fieldErrors[k]) > 0 {
			continue
		}
		switch {
		case strTargets[k] != nil:
			*strTargets[k], savedFields = v.(string), append(savedFields, k)
		case idTargets[k] != nil:
			*idTargets[k], savedFields = idPtr(v), append(savedFields, k)
		case k == "comments_enabled":
			revContent.CommentsEnabled, savedFields = v.(bool), append(savedFields, k)
		case k == "author_id":
			if v == nil {
				owner := ctx.Viewer.ID
				if curArticle.OwnerID != nil {
					owner = *curArticle.OwnerID
				}
				revContent.AuthorID, retValues["author_id"] = &owner, owner
			} else {
				revContent.AuthorID = idPtr(v)
			}
			savedFields = append(savedFields, k)
		case k == "slug":
			str := strings.TrimSpace(v.(string))
			if str != "" {
				if ok, err := checkSlugAvailable(ctx.Context, pool, KindArticle, str, pageID); err != nil || !ok {
					fieldErrors["slug"] = []string{"该网址片段已被使用"}
					continue
				}
			}
			revContent.Slug, savedFields = str, append(savedFields, k)
		case k == "go_live_at" || k == "expire_at":
			var tp *time.Time
			if v != nil {
				parsed, err := time.Parse(time.RFC3339, v.(string))
				if err != nil {
					fieldErrors[k] = []string{"时间格式无效"}
					continue
				}
				tp = &parsed
			}
			*api.If(k == "go_live_at", &revContent.GoLiveAt, &revContent.ExpireAt), savedFields = tp, append(savedFields, k)
		}
	}
	if revContent.ExpireAt != nil {
		if _, changed := in.Changes["expire_at"]; changed && !revContent.ExpireAt.After(ctx.Now()) {
			fieldErrors["expire_at"] = []string{"到期时间必须在未来"}
		}
		if revContent.GoLiveAt != nil && !revContent.ExpireAt.After(*revContent.GoLiveAt) {
			fieldErrors["expire_at"] = []string{"到期时间必须晚于上线时间"}
		}
	}
	if len(fieldErrors["expire_at"]) > 0 {
		revContent.ExpireAt, savedFields = prevExpire, slices.DeleteFunc(savedFields, func(f string) bool { return len(fieldErrors[f]) > 0 })
	}
	if len(savedFields) == 0 {
		return &SaveDraftResult{Version: curArticle.Version, Saved: []string{}, Fields: fieldErrors, Values: map[string]any{}, SavedAt: ctx.Now()}, nil
	}
	newBytes, _ := json.Marshal(revContent)
	newVer, err := saveArticleDraftTx(ctx.Context, s.store.d, pageID, in.BaseVersion, string(newBytes), ctx.Viewer.ID, true, ctx.Now(), coverWriteCheck(ctx.Viewer, revContent.CoverImageID, prevCover))
	return &SaveDraftResult{Version: newVer, Saved: savedFields, Fields: fieldErrors, Values: retValues, SavedAt: ctx.Now()}, err
}
func (s *Service) submitArticleModeration(ctx context.Context, id int64, title, summary, bodyMD, slug string, authorID *int64) {
	if s.mod == nil {
		return
	}
	var author int64
	if authorID != nil {
		author = *authorID
	}
	if err := s.mod.Submit(ctx, "article", id, "content", strings.TrimSpace(strings.Join([]string{title, summary, bodyMD}, "\n\n")), "/news/"+slug+"/", author); err != nil {
		slog.Warn("文章送审失败", "id", id, "err", err.Error())
	}
}
func applyPublishedArticleTx(ctx context.Context, tx *db.Tx, pageID, revID int64, title, slug string, draft ArticleRevisionContent, a *Article, goLiveArg, expireArg any, nowStr string, now time.Time) error {
	st := tx.Step(ctx)
	st.Exec("UPDATE pages SET title=?,slug=?,seo_title=?,search_description=?,go_live_at=?,expire_at=?,live=1,expired=0,live_revision_id=?,has_unpublished_changes=CASE WHEN latest_revision_id=? THEN 0 ELSE 1 END,first_published_at=COALESCE(NULLIF(first_published_at,''),?),last_published_at=?,updated_at=?,version=version+1 WHERE id=?",
		title, slug, draft.SeoTitle, draft.SearchDescription, goLiveArg, expireArg, revID, revID, nowStr, nowStr, nowStr, pageID)
	st.Exec("UPDATE articles SET category_id=?,cover_image_id=?,summary=?,body_md=?,body_html=?,body_plain=?,char_count=?,reading_time=?,author_id=?,comments_enabled=?,related_tournament_id=?,search_text=?,renderer_version=1 WHERE page_id=?",
		draft.CategoryID, draft.CoverImageID, draft.Summary, draft.BodyMD, a.BodyHTML, a.BodyPlain, a.CharCount, a.ReadingTime, draft.AuthorID, db.BoolInt(draft.CommentsEnabled), draft.RelatedTournamentID, a.SearchText, pageID)
	st.Exec("UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=?", pageID)
	st.Do(func() error { _, err := notify.SendWaiting(ctx, tx, notify.KindArticle, pageID, now.UTC()); return err })
	return st.Err
}
func (s *Service) Publish(ctx *app.Ctx, pageID int64, in PublishInput) (*Article, error) {
	curArticle, err := s.requireEditableArticle(ctx, pageID)
	if err != nil {
		return nil, err
	}
	pool := s.store.d.ReadPool()
	if curArticle.Version != in.BaseVersion {
		return nil, articleStale(ctx.Context, pool, pageID)
	}
	latestRev, err := getLatestRevision(ctx.Context, pool, pageID)
	if err != nil || latestRev == nil {
		return nil, api.ErrOr(err, api.Invalid("没有可发布的修订版本"))
	}
	revContent, err := unmarshalRevisionJSON(latestRev.Content, articleDraft(curArticle))
	if err != nil {
		return nil, api.Invalid("修订内容损坏")
	}
	if revContent.AuthorID == nil {
		owner := ctx.Viewer.ID
		if curArticle.OwnerID != nil {
			owner = *curArticle.OwnerID
		}
		revContent.AuthorID = &owner
	}
	title := strings.TrimSpace(revContent.Title)
	var ck api.Check
	if ck.Bad(title == "" || title == "(无标题)", "文章标题不能为空") || ck.Bad(revContent.CategoryID == nil, "必须选择文章分类") {
		return nil, ck.Err
	}
	if fields, err := s.validateArticleChanges(ctx, map[string]any{"category_id": *revContent.CategoryID}, nil); err != nil || len(fields) > 0 {
		return nil, api.ErrOr(err, api.InvalidFields(fields))
	}
	if ck.Bad(strings.TrimSpace(revContent.BodyMD) == "", "文章正文不能为空") {
		return nil, ck.Err
	}
	uniqueSlug, err := resolveUniqueSlug(ctx.Context, pool, KindArticle, api.If(strings.TrimSpace(revContent.Slug) != "", strings.TrimSpace(revContent.Slug), Slugify(title)), pageID)
	if err != nil {
		return nil, err
	}
	scheduledOnly := revContent.GoLiveAt != nil && revContent.GoLiveAt.After(ctx.Now())
	rendered := Article{Page: Page{Title: title}, Summary: revContent.Summary, BodyMD: revContent.BodyMD}
	if !scheduledOnly {
		if _, err := fillRenderedArticle(&rendered, s.siteURL, 3); err != nil {
			return nil, api.Invalid("Markdown 渲染失败")
		}
	}
	nowStr, goLiveStr, expireStr := ctx.Now().UTC().Format(time.RFC3339Nano), db.TimeArg(revContent.GoLiveAt), db.TimeArg(revContent.ExpireAt)
	if err := s.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		var ver int64
		var latest *int64
		if err := tx.QueryRowContext(c, "SELECT version,latest_revision_id FROM pages WHERE id=? AND kind='article'", pageID).Scan(&ver, &latest); err != nil || ver != curArticle.Version || latest == nil || *latest != latestRev.ID {
			return api.ErrOr(err, articleStale(c, tx, pageID))
		}
		if scheduledOnly {
			st := tx.Step(c)
			st.Exec("UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=? AND approved_go_live_at IS NOT NULL", pageID)
			st.Exec("UPDATE page_revisions SET approved_go_live_at=? WHERE id=? AND page_id=?", goLiveStr, latestRev.ID, pageID)
			st.Exec("UPDATE pages SET version=version+1,has_unpublished_changes=1,expired=0,updated_at=?,go_live_at=CASE WHEN live=0 THEN ? ELSE go_live_at END WHERE id=?", nowStr, goLiveStr, pageID)
			return st.Err
		}
		return applyPublishedArticleTx(c, tx, pageID, latestRev.ID, title, uniqueSlug, revContent, &rendered, goLiveStr, expireStr, nowStr, ctx.Now())
	}); err != nil {
		return nil, err
	}
	if !scheduledOnly {
		s.submitArticleModeration(ctx.Context, pageID, title, revContent.Summary, revContent.BodyMD, uniqueSlug, revContent.AuthorID)
	}
	return getArticleByID(ctx.Context, pool, pageID)
}
func (s *Service) Unpublish(ctx *app.Ctx, pageID int64) error {
	if _, err := s.requireEditableArticle(ctx, pageID); err != nil {
		return err
	}
	return s.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		if err := api.ExecOne(c, tx, "文章不存在", "UPDATE pages SET live=0,live_revision_id=NULL,expired=0,go_live_at=NULL,has_unpublished_changes=1,version=version+1,updated_at=? WHERE id=? AND kind='article'", ctx.Now().UTC().Format(time.RFC3339Nano), pageID); err != nil {
			return err
		}
		return db.Exec(c, tx, "UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=? AND approved_go_live_at IS NOT NULL", pageID)
	})
}
func (s *Service) Delete(ctx *app.Ctx, pageID int64) error {
	if _, err := s.requireEditableArticle(ctx, pageID); err != nil {
		return err
	}
	return s.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		return api.ExecOne(c, tx, "文章不存在", "DELETE FROM pages WHERE id=? AND kind='article'", pageID)
	})
}
func (s *Service) CheckScheduledWorker(ctx context.Context, now time.Time) error {
	type cand struct {
		pageID, aux int64
		at          string
	}
	pool := s.store.d.ReadPool()
	var failures []error
	runDue := func(query, label string, handle func(cand) error) error {
		rows, err := db.QueryAll(ctx, pool, func(r db.Scanner) (c cand, err error) { return c, r.Scan(&c.pageID, &c.aux, &c.at) }, query)
		if err != nil {
			return err
		}
		for _, c := range rows {
			at, err := db.ParseUTC(c.at)
			if err != nil {
				return err
			}
			if at.Before(now) {
				if err := handle(c); err != nil {
					failures = append(failures, fmt.Errorf("文章%d%s: %w", c.pageID, label, err))
				}
			}
		}
		return nil
	}
	if err := runDue("SELECT id,version,expire_at FROM pages WHERE kind='article' AND live=1 AND expire_at IS NOT NULL", "到期撤下", func(c cand) error {
		return s.store.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
			live, ver, expiry := 0, int64(0), sql.NullString{}
			err := tx.QueryRowContext(txCtx, "SELECT live,version,expire_at FROM pages WHERE id=? AND kind='article'", c.pageID).Scan(&live, &ver, &expiry)
			if errors.Is(err, sql.ErrNoRows) || live != 1 || ver != c.aux || !expiry.Valid || expiry.String != c.at || err != nil {
				return api.If(errors.Is(err, sql.ErrNoRows), nil, err)
			}
			if t, err := db.ParseUTC(expiry.String); err != nil || !t.Before(now) {
				return err
			}
			st := tx.Step(txCtx)
			st.Exec("UPDATE pages SET live=0,expired=1,live_revision_id=NULL,has_unpublished_changes=1,version=version+1,updated_at=? WHERE id=?", db.FormatUTC(now), c.pageID)
			st.Exec("UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=?", c.pageID)
			st.Do(func() error {
				return api.Audit(txCtx, tx, 0, "wagtail.unpublish.scheduled", "page", c.pageID, nil, now)
			})
			return st.Err
		})
	}); err != nil {
		return err
	}
	err := runDue("SELECT p.id,r.id,r.approved_go_live_at FROM page_revisions r JOIN pages p ON p.id=r.page_id WHERE p.kind='article' AND r.approved_go_live_at IS NOT NULL ORDER BY r.approved_go_live_at,r.id", "定时发布", func(c cand) error {
		var published *Article
		err := s.store.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
			var content string
			var approval sql.NullString
			err := tx.QueryRowContext(txCtx, "SELECT content,approved_go_live_at FROM page_revisions WHERE id=? AND page_id=?", c.aux, c.pageID).Scan(&content, &approval)
			if errors.Is(err, sql.ErrNoRows) || !approval.Valid || approval.String != c.at || err != nil {
				return api.If(errors.Is(err, sql.ErrNoRows), nil, err)
			}
			due, err := db.ParseUTC(approval.String)
			if err != nil || !due.Before(now) {
				return err
			}
			article, err := getArticleByID(txCtx, tx, c.pageID)
			if err != nil || article == nil {
				return err
			}
			draft, err := unmarshalRevisionJSON(content, articleDraft(article))
			if err != nil {
				return err
			}
			if draft.AuthorID == nil {
				draft.AuthorID = article.OwnerID
			}
			title := strings.TrimSpace(draft.Title)
			if title == "" || draft.CategoryID == nil || strings.TrimSpace(draft.BodyMD) == "" {
				return fmt.Errorf("已批准修订缺少标题、分类或正文")
			}
			slug, err := resolveUniqueSlug(txCtx, tx, KindArticle, api.If(strings.TrimSpace(draft.Slug) != "", strings.TrimSpace(draft.Slug), Slugify(title)), article.ID)
			if err != nil {
				return err
			}
			rendered := Article{Page: Page{Title: title}, Summary: draft.Summary, BodyMD: draft.BodyMD}
			if _, err := fillRenderedArticle(&rendered, s.siteURL, 3); err != nil {
				return err
			}
			if err := errors.Join(applyPublishedArticleTx(txCtx, tx, article.ID, c.aux, title, slug, draft, &rendered, db.FormatUTC(due), db.TimeArg(draft.ExpireAt), db.FormatUTC(now), now), api.Audit(txCtx, tx, 0, "wagtail.publish.scheduled", "page", article.ID, map[string]any{"revision_id": c.aux}, now)); err != nil {
				return err
			}
			article.Title, article.Slug, article.Summary, article.BodyMD, article.AuthorID = title, slug, draft.Summary, draft.BodyMD, draft.AuthorID
			published = article
			return nil
		})
		if err == nil && published != nil {
			s.submitArticleModeration(ctx, published.ID, published.Title, published.Summary, published.BodyMD, published.Slug, published.AuthorID)
		}
		return err
	})
	return errors.Join(append(failures, err)...)
}
func categoryUses(ctx context.Context, q db.DBTX) (counts, refs map[int64]int, err error) {
	counts, refs = map[int64]int{}, map[int64]int{}
	byPage, refSet := map[int64]*int64{}, map[int64]map[int64]bool{}
	mark := func(page, cat int64) {
		if refSet[cat] == nil {
			refSet[cat] = map[int64]bool{}
		}
		refSet[cat][page] = true
	}
	_, err = db.QueryAll(ctx, q, func(r db.Scanner) (page int64, err error) {
		var cat *int64
		err = r.Scan(&page, &cat)
		byPage[page] = cat
		if cat != nil {
			mark(page, *cat)
		}
		return page, err
	}, "SELECT page_id,category_id FROM articles")
	db.Run(&err, func() error {
		_, err := db.QueryAll(ctx, q, func(r db.Scanner) (page int64, err error) {
			var content string
			if err = r.Scan(&page, &content); err == nil {
				if rev, rerr := unmarshalRevisionJSON(content, ArticleRevisionContent{}); rerr == nil && rev.CategoryID != nil {
					byPage[page] = rev.CategoryID
					mark(page, *rev.CategoryID)
				}
			}
			return page, err
		}, "SELECT r.page_id,r.content FROM page_revisions r JOIN pages p ON p.id=r.page_id JOIN articles a ON a.page_id=p.id WHERE r.id=p.latest_revision_id OR r.approved_go_live_at IS NOT NULL ORDER BY CASE WHEN r.id=p.latest_revision_id THEN 1 ELSE 0 END,r.created_at,r.id")
		return err
	})
	for _, cat := range byPage {
		if cat != nil {
			counts[*cat]++
		}
	}
	for cat, pages := range refSet {
		refs[cat] = len(pages)
	}
	return counts, refs, err
}
func validateCategory(ctx context.Context, q db.DBTX, c *Category) error {
	f := api.FieldErrors{}
	f.AddIf(utf8.RuneCountInString(c.Name) > 255, "name", "名称不超过255字")
	_ = f.AddIf(utf8.RuneCountInString(c.Slug) > 255, "slug", "网址片段不超过255字") || f.AddIf(strings.ContainsAny(c.Slug, "/?#\\\r\n"), "slug", "网址片段不能包含路径或查询字符")
	f.AddIf(utf8.RuneCountInString(c.Description) > 10000, "description", "说明不超过10000字")
	if err := f.Err(); err != nil {
		return err
	}
	var sameName, sameSlug int
	if err := q.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM article_categories WHERE name=? AND id<>?),(SELECT COUNT(*) FROM article_categories WHERE slug=? AND id<>?)", c.Name, c.ID, c.Slug, c.ID).Scan(&sameName, &sameSlug); err != nil {
		return err
	}
	f.AddIf(sameName > 0, "name", "已经有这个名称的分类")
	f.AddIf(sameSlug > 0, "slug", "这个网址片段已被使用")
	return f.Err()
}
func listCategories(ctx context.Context, q db.DBTX) ([]*Category, error) {
	counts, refs, err := categoryUses(ctx, q)
	if err != nil {
		return nil, err
	}
	return db.QueryAll(ctx, q, func(r db.Scanner) (*Category, error) {
		c, err := scanCategory(r)
		c.ArticleCount, c.CanDelete = counts[c.ID], refs[c.ID] == 0
		return &c, err
	}, "SELECT id,name,slug,description,sort_order,allow_submission,version,created_at,updated_at FROM article_categories ORDER BY sort_order ASC,name ASC,id ASC")
}
func createCategory(ctx context.Context, d *db.DB, c *Category) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) (err error) {
		if err = validateCategory(txCtx, tx, c); err != nil {
			return err
		}
		c.ID, err = db.InsertID(txCtx, tx, "INSERT INTO article_categories (name,slug,description,sort_order,allow_submission,version,created_at,updated_at) VALUES (?,?,?,?,?,1,?,?)", c.Name, c.Slug, c.Description, c.SortOrder, db.BoolInt(c.AllowSubmission), now, now)
		c.CanDelete, c.Version, c.CreatedAt = true, 1, db.MustTime(now)
		c.UpdatedAt = c.CreatedAt
		return err
	})
}
func updateCategory(ctx context.Context, d *db.DB, c *Category) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		if err := validateCategory(txCtx, tx, c); err != nil {
			return err
		}
		n, err := db.ExecRows(txCtx, tx, "UPDATE article_categories SET name=?,slug=?,description=?,sort_order=?,allow_submission=?,version=version+1,updated_at=? WHERE id=? AND version=?", c.Name, c.Slug, c.Description, c.SortOrder, db.BoolInt(c.AllowSubmission), now, c.ID, c.Version)
		if err != nil {
			return err
		}
		if n == 0 {
			var cur Category
			var allow int
			if err := api.Found(tx.QueryRowContext(txCtx, "SELECT name,slug,description,sort_order,allow_submission,version FROM article_categories WHERE id=?", c.ID).Scan(&cur.Name, &cur.Slug, &cur.Description, &cur.SortOrder, &allow, &cur.Version), "分类不存在"); err != nil {
				return err
			}
			return api.Stale(map[string]any{"version": cur.Version, "values": map[string]any{"name": cur.Name, "slug": cur.Slug, "description": cur.Description, "sort_order": cur.SortOrder, "allow_submission": allow == 1}})
		}
		counts, refs, err := categoryUses(txCtx, tx)
		c.ArticleCount, c.CanDelete, c.Version, c.UpdatedAt = counts[c.ID], refs[c.ID] == 0, c.Version+1, db.MustTime(now)
		return err
	})
}
func deleteCategory(ctx context.Context, d *db.DB, id int64) error {
	return d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		_, refs, err := categoryUses(txCtx, tx)
		if err != nil || refs[id] > 0 {
			return api.ErrOr(err, api.FieldErr("__all__", fmt.Sprintf("该分类下有%d篇文章，无法删除", refs[id])))
		}
		return api.ExecOne(txCtx, tx, "分类不存在", "DELETE FROM article_categories WHERE id=?", id)
	})
}
func (m *Module) Routes(r *api.Registry) {
	adminEnter, pagesCap, catsCap := api.Cap("admin.enter"), api.Cap(CapSitePagesManage), api.Cap(CapCategoriesManage)
	navArt, navPages := api.Nav("content", "articles"), api.Nav("content", "pages")
	api.Get(r, "/api/admin/articles/new", adminEnter, func(ctx *app.Ctx, _ struct{}) (AdminArticleDetailOut, error) {
		if !ctx.Viewer.CanUse("article_submit") {
			return AdminArticleDetailOut{}, api.Forbidden()
		}
		return m.editorProjection(ctx, nil)
	}, navArt)
	api.Get(r, "/api/admin/articles/{id}/revisions", adminEnter, func(ctx *app.Ctx, in api.IDIn) (ArticleRevisionListOut, error) {
		return m.articleRevisions(ctx, int64(in.ID))
	}, navArt)
	api.Get(r, "/api/admin/articles/{id}/revisions/{revision}", adminEnter, m.articleRevision, navArt)
	api.Post(r, "/api/admin/articles/{id}/revisions/{revision}/restore", adminEnter, func(ctx *app.Ctx, in struct {
		ArticleRevisionIn
		BaseVersion int64 `json:"base_version"`
	}) (out struct {
		Version int64 `json:"version"`
	}, err error) {
		out.Version, err = m.restoreRevision(ctx, in.ID, in.Revision, in.BaseVersion)
		return
	}, navArt, api.NoLimit("恢复已有修订为草稿"))
	api.Post(r, "/api/admin/markdown/preview", adminEnter, func(ctx *app.Ctx, in struct {
		BodyMD string `json:"body_md"`
	}) (out struct {
		PreviewURL string `json:"preview_url"`
	}, err error) {
		out.PreviewURL, err = m.markdownPreview(ctx, in.BodyMD)
		return
	}, navArt, api.NoLimit("预览缓存有总量和正文大小限制"))
	api.Raw(r, http.MethodGet, "/api/admin/previews/{token}", nil, m.serveMarkdownPreview)
	api.Raw(r, http.MethodGet, "/api/admin/articles/{id}/preview", nil, m.serveArticlePreview)
	api.Get(r, "/api/admin/articles/{id}/preview-page", adminEnter, func(ctx *app.Ctx, in struct {
		api.IDIn
		Sort     string `query:"sort"`
		Comments int    `query:"comments"`
	}) (NewsDetailOut, error) {
		return m.articlePreviewPage(ctx, in.ID, in.Sort, in.Comments)
	}, navArt)
	api.Get(r, "/api/admin/pages", pagesCap, m.listSiteParts, navPages)
	api.Get(r, "/api/admin/pages/{id}", pagesCap, func(ctx *app.Ctx, in api.IDIn) (PlainPageDetail, error) {
		out, err := readPlainPageRow(ctx.Context, m.svc.store.d.ReadPool(), int64(in.ID))
		if err == nil {
			out.BodyHTML, _, err = markdown.Render(out.Draft.BodyMD, m.svc.siteURL, nil)
		}
		return out, err
	}, navPages)
	api.Patch(r, "/api/admin/pages/{id}", pagesCap, func(ctx *app.Ctx, in api.PatchIn) (PlainPagePatchOut, error) {
		return m.patchPlainPage(ctx, int64(in.ID), in.BaseVersion, in.Changes)
	}, navPages, api.NoLimit("普通页自动保存由客户端防抖"))
	api.Post(r, "/api/admin/pages/{id}/publish", pagesCap, func(ctx *app.Ctx, in api.IDVersionIn) (out struct {
		Page    PlainPageItem `json:"page"`
		Version int64         `json:"version"`
	}, err error) {
		out.Page, out.Version, err = m.publishPlainPage(ctx, int64(in.ID), in.BaseVersion)
		return
	}, navPages, api.NoLimit("发布网站页面"))
	api.Raw(r, http.MethodGet, "/api/admin/pages/{id}/preview", nil, m.servePlainPagePreview)
	api.Get(r, "/api/admin/home-pins/draft", pagesCap, m.readHomeDraft, navPages)
	api.Patch(r, "/api/admin/home-pins/draft", pagesCap, m.patchHomeDraft, navPages, api.NoLimit("首页置顶自动保存由客户端防抖"))
	api.Post(r, "/api/admin/home-pins/publish", pagesCap, m.publishHomeDraft, navPages, api.NoLimit("发布首页置顶"))
	api.Raw(r, http.MethodGet, "/api/admin/home-pins/preview", nil, m.serveHomePreview)
	api.Get(r, "/api/admin/news-intro", pagesCap, m.readNewsDraft, navPages)
	api.Patch(r, "/api/admin/news-intro", pagesCap, m.patchNewsDraft, navPages, api.NoLimit("资讯栏目介绍自动保存由客户端防抖"))
	api.Post(r, "/api/admin/news-intro/publish", pagesCap, m.publishNewsDraft, navPages, api.NoLimit("发布资讯栏目介绍"))
	api.Raw(r, http.MethodGet, "/api/admin/news-intro/preview", nil, m.serveNewsPreview)
	api.Raw(r, http.MethodGet, "/sitemap.xml", nil, m.ServeSitemap)
	api.Raw(r, http.MethodGet, "/robots.txt", nil, m.ServeRobots)
	api.Get(r, "/api/search", api.Public, func(ctx *app.Ctx, in SearchIn) (*SearchResult, error) { return m.svc.Search(ctx.Context, in.Q) }, api.Limit(api.RLSearch))
	api.Get(r, "/api/page/home", api.Public, func(ctx *app.Ctx, _ struct{}) (*HomePageOut, error) { return m.svc.HomePage(ctx) })
	api.Get(r, "/api/page/styleguide", adminEnter, func(ctx *app.Ctx, _ struct{}) (out struct {
		ImageID *int64 `json:"image_id"`
	}, err error) {
		var id int64
		if err = m.svc.store.d.ReadPool().QueryRowContext(ctx.Context, "SELECT a.cover_image_id FROM articles a JOIN pages p ON p.id=a.page_id WHERE p.live=1 AND p.is_public=1 AND a.cover_image_id IS NOT NULL ORDER BY p.id LIMIT 1").Scan(&id); err == nil {
			out.ImageID = &id
		} else if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return out, err
	})
	api.Get(r, "/api/page/news", api.Public, func(ctx *app.Ctx, in NewsListIn) (NewsListOut, error) { return m.svc.NewsPage(ctx, in) })
	api.Get(r, "/api/page/news/{slug}", api.Public, func(ctx *app.Ctx, in struct {
		Slug     string `path:"slug"`
		Sort     string `query:"sort"`
		Comments int    `query:"comments"`
	}) (NewsDetailOut, error) {
		out, err := m.svc.ArticlePage(ctx, in.Slug)
		if err == nil {
			out.Thread, err = m.svc.ListComments(ctx, out.ID, ListCommentsInput{SortBy: in.Sort, Page: in.Comments, PageSize: 20})
		}
		return out, err
	})
	api.Get(r, "/api/page/{slug}", api.Public, func(ctx *app.Ctx, in struct {
		Slug string `path:"slug"`
	}) (SitePageOut, error) {
		sp, err := getSitePageBySlug(ctx.Context, m.svc.store.d.ReadPool(), in.Slug)
		if err != nil || sp == nil || !sp.Live || !sp.Public {
			return SitePageOut{}, api.ErrOr(err, api.NotFound("页面不存在"))
		}
		return SitePageOut{Slug: sp.Slug, Title: sp.Title, BodyHTML: sp.BodyHTML, SeoTitle: sp.SeoTitle, SearchDescription: sp.SearchDescription, LastPublishedAt: sp.LastPublishedAt}, nil
	})
	api.Post(r, "/api/articles", api.Member, m.svc.CreateDraft, api.NoLimit("创建草稿无需限流"))
	api.Patch(r, "/api/articles/{id}", api.Member, func(ctx *app.Ctx, in api.PatchIn) (*SaveDraftResult, error) {
		return m.svc.SaveDraft(ctx, int64(in.ID), SaveDraftInput{BaseVersion: in.BaseVersion, Changes: in.Changes})
	}, api.NoLimit("自动保存由防抖控制"))
	api.Post(r, "/api/articles/{id}/publish", api.Member, func(ctx *app.Ctx, in api.IDVersionIn) (articleWrap, error) {
		a, err := m.svc.Publish(ctx, int64(in.ID), PublishInput{BaseVersion: in.BaseVersion})
		return articleWrap{Article: a}, err
	}, api.NoLimit("发布文章无需限流"))
	api.Post(r, "/api/articles/{id}/unpublish", api.Member, func(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) {
		return api.OK(m.svc.Unpublish(ctx, int64(in.ID)))
	}, api.NoLimit("撤下文章无需限流"))
	api.Delete(r, "/api/articles/{id}", api.Member, func(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) { return api.OK(m.svc.Delete(ctx, int64(in.ID))) }, api.NoLimit("删除文章无需限流"))
	api.Get(r, "/api/admin/articles", adminEnter, m.listEditableArticles, navArt)
	api.Get(r, "/api/admin/articles/{id}", adminEnter, func(ctx *app.Ctx, in api.IDIn) (AdminArticleDetailOut, error) {
		a, err := m.authorizedArticle(ctx, int64(in.ID))
		if err != nil {
			return AdminArticleDetailOut{}, err
		}
		return m.editorProjection(ctx, a)
	}, api.Nav("content", "article_edit"))
	api.Get(r, "/api/admin/categories", catsCap, func(ctx *app.Ctx, _ struct{}) (out struct {
		Items []*Category `json:"items"`
	}, err error) {
		out.Items, err = listCategories(ctx.Context, m.svc.store.d.ReadPool())
		return
	}, api.Nav("content", "categories"))
	api.Post(r, "/api/admin/categories", catsCap, func(ctx *app.Ctx, in categoryFields) (catWrap, error) {
		c := &Category{Name: in.Name, Slug: in.Slug, Description: in.Description, SortOrder: in.SortOrder, AllowSubmission: in.AllowSubmission}
		return catWrap{Category: c}, createCategory(ctx.Context, m.svc.store.d, c)
	}, api.NoLimit("创建分类无需限流"))
	api.Patch(r, "/api/admin/categories/{id}", catsCap, func(ctx *app.Ctx, in struct {
		api.IDIn
		categoryFields
		Version int64 `json:"version"`
	}) (catWrap, error) {
		c := &Category{ID: int64(in.ID), Name: in.Name, Slug: in.Slug, Description: in.Description, SortOrder: in.SortOrder, AllowSubmission: in.AllowSubmission, Version: in.Version}
		return catWrap{Category: c}, updateCategory(ctx.Context, m.svc.store.d, c)
	}, api.NoLimit("修改分类无需限流"))
	api.Delete(r, "/api/admin/categories/{id}", catsCap, func(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) {
		return api.OK(deleteCategory(ctx.Context, m.svc.store.d, int64(in.ID)))
	}, api.NoLimit("删除分类无需限流"))
	m.commentRoutes(r)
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
func (m *Module) enrichAdminArticles(ctx *app.Ctx, articles []*Article, withDraftTitle bool) error {
	if len(articles) == 0 {
		return nil
	}
	ids, byID := make([]int64, len(articles)), make(map[int64]*Article, len(articles))
	for i, a := range articles {
		ids[i], byID[a.ID] = a.ID, a
	}
	ph, args := db.InClause(ids)
	_, err := db.QueryAll(ctx.Context, m.svc.store.d.ReadPool(), func(r db.Scanner) (id int64, err error) {
		var ann, wait int
		var plan, content sql.NullString
		err = r.Scan(&id, &plan, &ann, &wait, &content)
		if a := byID[id]; err == nil && a != nil {
			if t := db.NullTime(plan); !a.Live && t != nil {
				a.GoLiveAt = t
			}
			if m.svc.canEditAuthor(ctx.Viewer) {
				a.Announced, a.CanAnnounce = ann, wait == 0 && (a.Live || (a.ApprovedSchedule && a.GoLiveAt != nil && a.GoLiveAt.After(ctx.Now())))
			}
			if withDraftTitle && content.Valid {
				var draft struct {
					Title string `json:"title"`
				}
				if json.Unmarshal([]byte(content.String), &draft) == nil {
					a.DraftTitle = &draft.Title
				}
			}
		}
		return id, err
	}, "SELECT p.id,(SELECT schedule.approved_go_live_at FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL ORDER BY schedule.id DESC LIMIT 1),(SELECT COUNT(*) FROM broadcasts b WHERE b.kind='article' AND b.object_id=p.id AND b.waits_for_publish=0),EXISTS(SELECT 1 FROM broadcasts b WHERE b.kind='article' AND b.object_id=p.id AND b.waits_for_publish=1),latest.content FROM pages p LEFT JOIN page_revisions latest ON latest.id=p.latest_revision_id WHERE p.id IN ("+ph+")", args...)
	return err
}
func (m *Module) authorizedArticle(ctx *app.Ctx, id int64) (*Article, error) {
	a, err := getArticleByID(ctx.Context, m.svc.store.d.ReadPool(), id)
	if err != nil || a == nil || !m.svc.canEditArticle(ctx.Viewer, &a.Page) {
		return nil, api.ErrOr(err, api.NotFound("文章不存在"))
	}
	return a, nil
}
func loadLatestDraft(ctx context.Context, q db.DBTX, a *Article) (ArticleRevisionContent, error) {
	draft := articleDraft(a)
	latest, err := getLatestRevision(ctx, q, a.ID)
	if err != nil || latest == nil || latest.Content == "" {
		return draft, err
	}
	return unmarshalRevisionJSON(latest.Content, draft)
}
func (m *Module) editorProjection(ctx *app.Ctx, article *Article) (AdminArticleDetailOut, error) {
	out := AdminArticleDetailOut{Article: article, Categories: []ArticleCategoryChoice{}, Authors: []ArticleAuthorChoice{}, Tournaments: []ArticleTournamentChoice{}, Guide: m.svc.isPlainWriter(ctx.Viewer)}
	if ctx.Viewer == nil || ctx.Viewer.Disabled {
		return out, api.Unauthorized("要先登录")
	}
	if article != nil && !m.svc.canEditArticle(ctx.Viewer, &article.Page) {
		return out, api.NotFound("文章不存在")
	}
	pool, edit := m.svc.store.d.ReadPool(), article != nil || ctx.Viewer.CanUse("article_submit")
	out.Capabilities = ArticleCapabilities{
		Edit: edit, Publish: edit, Delete: article != nil && edit, Unpublish: article != nil && article.Live && edit,
		Announce: ctx.Viewer.HasCap(CapArticlesEditAny), EditAuthor: m.svc.canEditAuthor(ctx.Viewer),
		EditSchedule: m.svc.canEditScheduleAndSlug(ctx.Viewer), EditComments: !m.svc.isPureSubmitter(ctx.Viewer),
	}
	var err error
	if article != nil {
		db.Run(&err, func() error { return m.enrichAdminArticles(ctx, []*Article{article}, false) })
		out.Version = article.Version
		var draft ArticleRevisionContent
		db.Assign(&err, &draft, func() (ArticleRevisionContent, error) { return loadLatestDraft(ctx.Context, pool, article) })
		preview := fmt.Sprintf("/api/admin/articles/%d/preview", article.ID)
		out.Revision, out.PreviewURL, out.Announced, out.Capabilities.Announce = &draft, &preview, article.Announced, article.CanAnnounce
		if ctx.Viewer.HasCap("moderation.review") {
			db.Assign(&err, &out.Verdict, func() (*ArticleVerdict, error) {
				return db.QueryOpt(ctx.Context, pool, func(r db.Scanner) (v ArticleVerdict, err error) {
					var checked sql.NullString
					err = r.Scan(&v.ID, &v.Risk, &v.Reason, &v.Quote, &checked)
					if checked.Valid {
						v.CheckedAt = &checked.String
					}
					return v, err
				}, "SELECT id,risk,reason,quote,checked_at FROM moderation_items WHERE target_type='article' AND target_id=? ORDER BY id DESC LIMIT 1", article.ID)
			})
		}
	} else {
		author := ctx.Viewer.ID
		out.Revision = &ArticleRevisionContent{AuthorID: &author, CommentsEnabled: true}
	}
	var categories []*Category
	db.Assign(&err, &categories, func() ([]*Category, error) { return listCategories(ctx.Context, pool) })
	for _, cat := range categories {
		if strings.TrimSpace(cat.Name) != "" && (!m.svc.isPureSubmitter(ctx.Viewer) || cat.AllowSubmission) {
			out.Categories = append(out.Categories, ArticleCategoryChoice{ID: cat.ID, Name: cat.Name, AllowSubmission: cat.AllowSubmission})
		}
	}
	if out.Capabilities.EditAuthor {
		db.Assign(&err, &out.Authors, func() ([]ArticleAuthorChoice, error) {
			return db.QueryAll(ctx.Context, pool, func(r db.Scanner) (c ArticleAuthorChoice, err error) {
				var email string
				err = r.Scan(&c.ID, &c.Nickname, &email)
				c.Label = api.If(ctx.Viewer.Superuser, fmt.Sprintf("%s（%s）", c.Nickname, email), fmt.Sprintf("%s（#%d）", c.Nickname, c.ID))
				return c, err
			}, "SELECT id,nickname,email FROM users WHERE is_active=1 ORDER BY nickname,id")
		})
	}
	db.Assign(&err, &out.Tournaments, func() ([]ArticleTournamentChoice, error) {
		return db.QueryAll(ctx.Context, pool, func(r db.Scanner) (c ArticleTournamentChoice, err error) { return c, r.Scan(&c.ID, &c.Title) }, "SELECT id,title FROM tournaments ORDER BY id DESC")
	})
	return out, err
}
func (m *Module) listEditableArticles(ctx *app.Ctx, in AdminListArticlesIn) (AdminListArticlesOut, error) {
	out := AdminListArticlesOut{PageOut: api.PageOut[*Article]{Items: []*Article{}}}
	if ctx.Viewer == nil {
		return out, api.Unauthorized("要先登录")
	}
	where, args := "p.kind='article'", []any{}
	if !ctx.Viewer.HasCap(CapArticlesEditAny) || in.Mine {
		where, args = where+" AND p.owner_id=?", append(args, ctx.Viewer.ID)
	}
	if in.Category != "" {
		id, err := strconv.ParseInt(in.Category, 10, 64)
		where, args = where+api.If(err == nil && id > 0, " AND a.category_id=?", " AND c.slug=?"), append(args, api.If[any](err == nil && id > 0, id, in.Category))
	}
	cond, ok := map[string]string{
		"draft":     " AND p.live=0 AND p.expired=0 AND NOT EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL)",
		"live":      " AND p.live=1",
		"changed":   " AND p.live=1 AND p.has_unpublished_changes=1",
		"scheduled": " AND p.live=0 AND EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL)",
		"":          "",
	}[in.Status]
	if !ok {
		return out, api.FieldErr("status", "状态无效")
	}
	pool := m.svc.store.d.ReadPool()
	all, err := db.QueryAll(ctx.Context, pool, scanArticle, "SELECT "+articleColumns+articleFromSQL+"LEFT JOIN page_revisions latest ON latest.id=p.latest_revision_id WHERE "+where+cond+" ORDER BY COALESCE(latest.created_at,p.updated_at) DESC,p.id DESC", args...)
	db.Run(&err, func() error { return m.enrichAdminArticles(ctx, all, true) })
	var choices []*Category
	db.Assign(&err, &choices, func() ([]*Category, error) { return listCategories(ctx.Context, pool) })
	if err != nil {
		return out, err
	}
	for _, c := range choices {
		out.Categories = append(out.Categories, ArticleCategoryChoice{ID: c.ID, Name: c.Name, AllowSubmission: c.AllowSubmission})
	}
	q := strings.ToLower(strings.TrimSpace(in.Q))
	filtered := slices.DeleteFunc(all, func(a *Article) bool {
		var dt string
		if a.DraftTitle != nil {
			dt = *a.DraftTitle
		}
		return q != "" && !strings.Contains(strings.ToLower(dt+" "+a.Title), q)
	})
	out.PageSize, out.Total = api.If(in.PageSize < 1 || in.PageSize > 100, 30, in.PageSize), len(filtered)
	out.Page = min(max(in.Page, 1), max(1, (out.Total+out.PageSize-1)/out.PageSize))
	if start := (out.Page - 1) * out.PageSize; start < len(filtered) {
		out.Items = filtered[start:min(len(filtered), start+out.PageSize)]
	}
	return out, nil
}
func revisionItem(a *Article, rev *PageRevision, name, title string) ArticleRevisionItem {
	return ArticleRevisionItem{
		ID: rev.ID, CreatedAt: rev.CreatedAt, UserID: rev.AuthorID, UserName: name, Title: title,
		Live: a.LiveRevisionID != nil && *a.LiveRevisionID == rev.ID, Latest: a.LatestRevisionID != nil && *a.LatestRevisionID == rev.ID, Scheduled: rev.ApprovedGoLiveAt != nil,
	}
}
func (m *Module) articleRevisions(ctx *app.Ctx, id int64) (ArticleRevisionListOut, error) {
	out := ArticleRevisionListOut{Items: []ArticleRevisionItem{}}
	article, err := m.authorizedArticle(ctx, id)
	if err != nil {
		return out, err
	}
	out.CurrentVersion, out.HasUnpublishedChanges = article.Version, article.HasUnpublishedChanges
	out.Items, err = db.QueryAll(ctx.Context, m.svc.store.d.ReadPool(), func(r db.Scanner) (ArticleRevisionItem, error) {
		rev, created, name, approved := PageRevision{PageID: article.ID}, "", "", sql.NullString{}
		if err := r.Scan(&rev.ID, &rev.AuthorID, &rev.Content, &created, &approved, &name); err != nil {
			return ArticleRevisionItem{}, err
		}
		rev.CreatedAt, rev.ApprovedGoLiveAt = db.MustTime(created), db.NullTime(approved)
		var parsed struct {
			Title string `json:"title"`
		}
		if err := json.Unmarshal([]byte(rev.Content), &parsed); err != nil {
			return ArticleRevisionItem{}, fmt.Errorf("修订%d内容损坏: %w", rev.ID, err)
		}
		return revisionItem(article, &rev, name, parsed.Title), nil
	}, "SELECT r.id,r.author_id,r.content,r.created_at,r.approved_go_live_at,COALESCE(u.nickname,'') FROM page_revisions r LEFT JOIN users u ON u.id=r.author_id WHERE r.page_id=? ORDER BY r.id DESC", article.ID)
	return out, err
}
func (m *Module) articleRevision(ctx *app.Ctx, in ArticleRevisionIn) (out ArticleRevisionOut, err error) {
	article, err := m.authorizedArticle(ctx, int64(in.ID))
	if err != nil {
		return out, err
	}
	rev, created, name, approved := PageRevision{PageID: article.ID}, "", "", sql.NullString{}
	if err = api.Found(m.svc.store.d.ReadPool().QueryRowContext(ctx.Context, "SELECT r.id,r.author_id,r.content,r.created_at,r.approved_go_live_at,COALESCE(u.nickname,'') FROM page_revisions r LEFT JOIN users u ON u.id=r.author_id WHERE r.page_id=? AND r.id=?", article.ID, int64(in.Revision)).Scan(&rev.ID, &rev.AuthorID, &rev.Content, &created, &approved, &name), "修订不存在"); err != nil {
		return out, err
	}
	rev.CreatedAt, rev.ApprovedGoLiveAt = db.MustTime(created), db.NullTime(approved)
	if out.Draft, err = unmarshalRevisionJSON(rev.Content, articleDraft(article)); err != nil {
		return out, fmt.Errorf("修订内容损坏: %w", err)
	}
	preview := fmt.Sprintf("/api/admin/articles/%d/preview?revision=%d", article.ID, rev.ID)
	out.Revision, out.Version, out.CanRestore, out.PreviewURL = revisionItem(article, &rev, name, out.Draft.Title), article.Version, true, &preview
	return out, nil
}
func (m *Module) restoreRevision(ctx *app.Ctx, id, revID api.ID, baseVersion int64) (int64, error) {
	detail, err := m.articleRevision(ctx, ArticleRevisionIn{ID: id, Revision: revID})
	pool := m.svc.store.d.ReadPool()
	var article *Article
	db.Assign(&err, &article, func() (*Article, error) { return m.authorizedArticle(ctx, int64(id)) })
	if err != nil {
		return 0, err
	}
	if article.Version != baseVersion {
		return 0, articleStale(ctx.Context, pool, article.ID)
	}
	current, err := loadLatestDraft(ctx.Context, pool, article)
	if err != nil {
		return 0, err
	}
	raw, _ := json.Marshal(detail.Draft)
	var checks map[string]any
	_ = json.Unmarshal(raw, &checks)
	if !m.svc.canEditAuthor(ctx.Viewer) {
		detail.Draft.AuthorID = current.AuthorID
		delete(checks, "author_id")
	}
	if m.svc.isPureSubmitter(ctx.Viewer) {
		detail.Draft.CommentsEnabled = current.CommentsEnabled
		delete(checks, "comments_enabled")
	}
	if !m.svc.canEditScheduleAndSlug(ctx.Viewer) {
		detail.Draft.Slug, detail.Draft.SeoTitle, detail.Draft.SearchDescription, detail.Draft.GoLiveAt, detail.Draft.ExpireAt = current.Slug, current.SeoTitle, current.SearchDescription, current.GoLiveAt, current.ExpireAt
		for _, k := range []string{"slug", "seo_title", "search_description", "go_live_at", "expire_at"} {
			delete(checks, k)
		}
	}
	raw, _ = json.Marshal(detail.Draft)
	if fields, err := m.svc.validateArticleChanges(ctx, checks, current.CoverImageID); err != nil || len(fields) > 0 {
		return 0, api.ErrOr(err, api.InvalidFields(fields))
	}
	return saveArticleDraftTx(ctx.Context, m.svc.store.d, int64(id), baseVersion, string(raw), ctx.Viewer.ID, false, ctx.Now(), coverWriteCheck(ctx.Viewer, detail.Draft.CoverImageID, current.CoverImageID))
}
func scanPlainPage(r db.Scanner, extra ...any) (item PlainPageItem, rev sql.NullString, err error) {
	var live, unpub, exp, sched int
	var updated string
	var pub, revised sql.NullString
	dest := append([]any{&item.ID, &item.Slug, &item.Title, &live, &unpub, &updated, &item.Version, &rev, &pub, &revised, &exp, &sched}, extra...)
	if err = r.Scan(dest...); err == nil {
		item.Expired, item.ApprovedSchedule, item.Live, item.HasUnpublishedChanges = exp == 1, sched == 1, live == 1, unpub == 1
		item.UpdatedAt, item.LastPublishedAt, item.LatestRevisionCreatedAt = db.MustTime(updated), db.NullTime(pub), db.NullTime(revised)
	}
	return
}
func readPlainPageRow(ctx context.Context, q db.DBTX, id int64) (PlainPageDetail, error) {
	out := PlainPageDetail{CanPublish: true}
	item, rev, err := scanPlainPage(q.QueryRowContext(ctx, "SELECT p.id,p.slug,p.title,p.live,p.has_unpublished_changes,p.updated_at,p.version,r.content,p.last_published_at,r.created_at,p.expired,EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL),sp.body_md,p.seo_title,p.search_description FROM pages p JOIN site_pages sp ON sp.page_id=p.id LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.kind='site_page' AND p.id=?", id), &out.Draft.BodyMD, &out.Draft.SeoTitle, &out.Draft.SearchDescription)
	if err = api.Found(err, "页面不存在"); err != nil {
		return out, err
	}
	out.Page, out.Draft.Title, out.Version = item, item.Title, item.Version
	if rev.Valid {
		if out.Draft, err = unmarshalRevisionJSON(rev.String, out.Draft); err != nil {
			return out, fmt.Errorf("页面草稿内容损坏: %w", err)
		}
	}
	u := fmt.Sprintf("/api/admin/pages/%d/preview", id)
	out.Page.DraftTitle, out.PreviewURL = &out.Draft.Title, &u
	return out, nil
}
func (m *Module) patchPlainPage(ctx *app.Ctx, pageID, baseVersion int64, changes map[string]any) (PlainPagePatchOut, error) {
	out := PlainPagePatchOut{Saved: []string{}, Fields: map[string][]string{}, SavedAt: ctx.Now().UTC()}
	return out, m.svc.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		cur, err := readPlainPageRow(c, tx, pageID)
		if err != nil {
			return err
		}
		out.Values, out.Version = cur.Draft, cur.Version
		if cur.Version != baseVersion {
			return api.Stale(map[string]any{"version": cur.Version, "values": cur.Draft})
		}
		targets := map[string]*string{"title": &out.Values.Title, "body_md": &out.Values.BodyMD, "seo_title": &out.Values.SeoTitle, "search_description": &out.Values.SearchDescription}
		for k, v := range changes {
			text, ok := v.(string)
			dst := targets[k]
			switch {
			case dst == nil:
				out.Fields[k] = []string{"这个字段不能修改"}
			case !ok:
				out.Fields[k] = []string{"格式无效"}
			case (k == "title" || k == "seo_title") && utf8.RuneCountInString(text) > 255:
				out.Fields[k] = []string{"不超过255字"}
			case k == "search_description" && utf8.RuneCountInString(text) > 1000:
				out.Fields[k] = []string{"不超过1000字"}
			case k == "body_md" && len(text) > 1024*1024:
				out.Fields[k] = []string{"正文不超过1 MB"}
			default:
				*dst, out.Saved = text, append(out.Saved, k)
			}
		}
		if len(out.Saved) == 0 {
			return nil
		}
		raw, _ := json.Marshal(out.Values)
		revID, err := upsertPageRevisionTx(c, tx, pageID, ctx.Viewer.ID, string(raw), out.SavedAt)
		if err != nil {
			return err
		}
		if err := db.Exec(c, tx, "UPDATE pages SET version=version+1,latest_revision_id=?,has_unpublished_changes=1,updated_at=? WHERE id=? AND version=?", revID, out.SavedAt.Format(time.RFC3339Nano), pageID, baseVersion); err != nil {
			return err
		}
		out.Version++
		return api.Audit(c, tx, ctx.Viewer.ID, "page.save_draft", "page", pageID, map[string]any{"saved": out.Saved}, out.SavedAt)
	})
}
func (m *Module) publishPlainPage(ctx *app.Ctx, pageID, baseVersion int64) (page PlainPageItem, ver int64, err error) {
	return page, ver, m.svc.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		cur, err := readPlainPageRow(c, tx, pageID)
		if err != nil || cur.Version != baseVersion {
			return api.ErrOr(err, api.Stale(map[string]any{"version": cur.Version, "values": cur.Draft}))
		}
		if strings.TrimSpace(cur.Draft.Title) == "" {
			return api.FieldErr("title", "标题不能为空")
		}
		rendered, _, err := markdown.Render(cur.Draft.BodyMD, m.svc.siteURL, nil)
		if err != nil {
			return err
		}
		now, stamp, st := ctx.Now().UTC().Format(time.RFC3339Nano), ctx.Now().UTC(), tx.Step(c)
		st.Exec("UPDATE site_pages SET body_md=?,body_html=?,body_plain=? WHERE page_id=?", cur.Draft.BodyMD, rendered, markdown.PlainHTML(rendered), pageID)
		st.Exec("UPDATE pages SET title=?,seo_title=?,search_description=?,live=1,expired=0,has_unpublished_changes=0,live_revision_id=latest_revision_id,version=version+1,last_published_at=?,first_published_at=COALESCE(first_published_at,?),updated_at=? WHERE id=? AND version=?", cur.Draft.Title, cur.Draft.SeoTitle, cur.Draft.SearchDescription, now, now, now, pageID, baseVersion)
		st.Exec("UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=?", pageID)
		ver, page = cur.Version+1, cur.Page
		page.Version, page.Title, page.Live, page.Expired, page.ApprovedSchedule, page.LastPublishedAt, page.HasUnpublishedChanges, page.UpdatedAt = ver, cur.Draft.Title, true, false, false, &stamp, false, stamp
		st.Do(func() error { return api.Audit(c, tx, ctx.Viewer.ID, "page.publish", "page", pageID, nil, ctx.Now()) })
		return st.Err
	})
}
func readScope(ctx context.Context, q db.DBTX, scope string) (ver int64, content, live string, err error) {
	if err = q.QueryRowContext(ctx, "SELECT version,content,live_content FROM content_editor_drafts WHERE scope=?", scope).Scan(&ver, &content, &live); !errors.Is(err, sql.ErrNoRows) {
		return ver, content, live, err
	}
	if scope == "home_pins" {
		ids, err := db.QueryCol[int64](ctx, q, "SELECT article_page_id FROM home_pins ORDER BY sort_order,article_page_id")
		raw, _ := json.Marshal(HomeDraft{ArticleIDs: ids})
		return 0, string(raw), string(raw), err
	}
	var intro string
	if err := api.Found(q.QueryRowContext(ctx, "SELECT n.intro FROM news_index n JOIN pages p ON p.id=n.page_id WHERE p.slug='news' AND p.kind='news_index' LIMIT 1").Scan(&intro), "资讯栏目不存在"); err != nil {
		return 0, "", "", err
	}
	liveRaw, _ := json.Marshal(NewsDraft{IntroMD: intro})
	draft, rev := NewsDraft{IntroMD: intro}, sql.NullString{}
	_ = q.QueryRowContext(ctx, "SELECT r.content FROM pages p LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.kind='news_index' AND p.slug='news' AND p.has_unpublished_changes=1 LIMIT 1").Scan(&rev)
	if rev.Valid {
		if draft, err = unmarshalRevisionJSON(rev.String, draft); err != nil {
			return 0, "", "", err
		}
	}
	raw, _ := json.Marshal(draft)
	return 0, string(raw), string(liveRaw), nil
}
func writeScope(ctx context.Context, tx *db.Tx, scope string, version int64, content, live string, actor int64, now time.Time) error {
	stamp := now.UTC().Format(time.RFC3339Nano)
	if version == 0 {
		return db.Exec(ctx, tx, "INSERT INTO content_editor_drafts(scope,version,content,live_content,updated_at,author_id) VALUES(?,1,?,?,?,?)", scope, content, live, stamp, actor)
	}
	n, err := db.ExecRows(ctx, tx, "UPDATE content_editor_drafts SET version=version+1,content=?,live_content=?,updated_at=?,author_id=? WHERE scope=? AND version=?", content, live, stamp, actor, scope, version)
	return api.If[error](err == nil && n != 1, api.NewErr(409, "stale", "内容刚被修改，请重新加载"), err)
}
func equivalentScopeDraft(left, right string) bool {
	var a, b any
	return json.Unmarshal([]byte(left), &a) == nil && json.Unmarshal([]byte(right), &b) == nil && reflect.DeepEqual(a, b)
}
func (m *Module) readHomeDraft(ctx *app.Ctx, _ struct{}) (HomeDraftOut, error) {
	pool, urlStr := m.svc.store.d.ReadPool(), "/api/admin/home-pins/preview"
	out := HomeDraftOut{CanPublish: true, PreviewURL: &urlStr, Draft: HomeDraft{ArticleIDs: []int64{}}}
	ver, content, live, err := readScope(ctx.Context, pool, "home_pins")
	if err != nil || json.Unmarshal([]byte(content), &out.Draft) != nil {
		return out, api.ErrOr(err, fmt.Errorf("草稿解析失败"))
	}
	out.Version, out.HasUnpublishedChanges = ver, !equivalentScopeDraft(content, live)
	var liveInt, unpub int
	var pub sql.NullString
	if err := pool.QueryRowContext(ctx.Context, "SELECT id,live,has_unpublished_changes,last_published_at FROM content_home_state ORDER BY id LIMIT 1").Scan(&out.ID, &liveInt, &unpub, &pub); errors.Is(err, sql.ErrNoRows) {
		out.Live = true
	} else if err != nil {
		return out, err
	} else {
		out.Live, out.HasUnpublishedChanges, out.LastPublishedAt = liveInt == 1, out.HasUnpublishedChanges || unpub == 1, db.NullTime(pub)
	}
	return out, nil
}
func (m *Module) readNewsDraft(ctx *app.Ctx, _ struct{}) (NewsDraftOut, error) {
	pool, urlStr := m.svc.store.d.ReadPool(), "/api/admin/news-intro/preview"
	out := NewsDraftOut{scopeDraftBody: scopeDraftBody[NewsDraft]{CanPublish: true, PreviewURL: &urlStr}}
	ver, content, live, err := readScope(ctx.Context, pool, "news_intro")
	if err != nil {
		return out, err
	}
	var pubDraft NewsDraft
	if json.Unmarshal([]byte(content), &out.Draft) != nil || json.Unmarshal([]byte(live), &pubDraft) != nil {
		return out, fmt.Errorf("草稿解析失败")
	}
	out.IntroMD, out.Version, out.HasUnpublishedChanges = pubDraft.IntroMD, ver, !equivalentScopeDraft(content, live)
	var active int
	var stamp sql.NullString
	err = pool.QueryRowContext(ctx.Context, "SELECT id,live,last_published_at FROM pages WHERE kind='news_index' AND slug='news' LIMIT 1").Scan(&out.ID, &active, &stamp)
	out.Live, out.LastPublishedAt = active == 1, db.NullTime(stamp)
	return out, err
}
func patchScopeDraft[T any](ctx *app.Ctx, d *db.DB, scope, auditAct, auditKind string, in SiteDraftPatchIn, apply func(context.Context, *db.Tx, *api.PatchOut[T]) error) (api.PatchOut[T], error) {
	out := api.PatchOut[T]{Saved: []string{}, Fields: map[string][]string{}, SavedAt: ctx.Now().UTC()}
	return out, d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		ver, content, live, err := readScope(c, tx, scope)
		if err != nil || json.Unmarshal([]byte(content), &out.Values) != nil {
			return err
		}
		out.Version = ver
		if ver != in.BaseVersion {
			return api.Stale(map[string]any{"version": ver, "values": out.Values})
		}
		if err := apply(c, tx, &out); err != nil || len(out.Saved) == 0 {
			return err
		}
		raw, _ := json.Marshal(out.Values)
		if err := writeScope(c, tx, scope, ver, string(raw), live, ctx.Viewer.ID, ctx.Now()); err != nil {
			return err
		}
		out.Version++
		return api.Audit(c, tx, ctx.Viewer.ID, auditAct, auditKind, 0, nil, ctx.Now())
	})
}
func (m *Module) patchHomeDraft(ctx *app.Ctx, in SiteDraftPatchIn) (api.PatchOut[HomeDraft], error) {
	return patchScopeDraft(ctx, m.svc.store.d, "home_pins", "home.save_draft", "home", in, func(c context.Context, tx *db.Tx, out *api.PatchOut[HomeDraft]) error {
		for k, v := range in.Changes {
			if k != "article_ids" {
				out.Fields[k] = []string{"这个字段不能修改"}
				continue
			}
			arr, ok := v.([]any)
			ids, seen, bad := []int64{}, map[int64]bool{}, !ok || len(arr) > 3
			for _, raw := range arr {
				if id, ok := toInt64(raw); !ok || id <= 0 || seen[id] {
					bad = true
					break
				} else {
					seen[id], ids = true, append(ids, id)
				}
			}
			if bad {
				out.Fields[k] = []string{"最多3篇，不能重复选择"}
				continue
			}
			valid := true
			for _, id := range ids {
				exists, err := db.Count(c, tx, "SELECT COUNT(*) FROM pages WHERE id=? AND kind='article' AND live=1", id)
				if err != nil {
					return err
				}
				if exists == 0 && !slices.Contains(out.Values.ArticleIDs, id) {
					valid = false
					break
				}
			}
			if !valid {
				out.Fields[k] = []string{"只能新选已发布的文章"}
				continue
			}
			out.Values.ArticleIDs, out.Saved = ids, append(out.Saved, k)
		}
		if len(out.Saved) == 0 {
			return nil
		}
		return db.Exec(c, tx, "UPDATE content_home_state SET has_unpublished_changes=1")
	})
}
func (m *Module) patchNewsDraft(ctx *app.Ctx, in SiteDraftPatchIn) (api.PatchOut[NewsDraft], error) {
	return patchScopeDraft(ctx, m.svc.store.d, "news_intro", "news.save_draft", "news", in, func(_ context.Context, _ *db.Tx, out *api.PatchOut[NewsDraft]) error {
		for k, v := range in.Changes {
			text, ok := v.(string)
			switch {
			case k != "intro_md":
				out.Fields[k] = []string{"这个字段不能修改"}
			case !ok || len(text) > 1024*1024:
				out.Fields[k] = []string{"介绍格式无效或超过1 MB"}
			default:
				out.Values.IntroMD, out.Saved = text, append(out.Saved, k)
			}
		}
		return nil
	})
}
func publishScopeDraft[T any](ctx *app.Ctx, d *db.DB, scope, auditAct, auditKind string, in SiteDraftPublishIn, apply func(context.Context, *db.Tx, T) (int64, error)) (SiteDraftPublishOut, error) {
	var out SiteDraftPublishOut
	return out, d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		ver, content, _, err := readScope(c, tx, scope)
		var draft T
		if err != nil || json.Unmarshal([]byte(content), &draft) != nil {
			return api.ErrOr(err, fmt.Errorf("草稿解析失败"))
		}
		if ver != in.BaseVersion {
			return api.Stale(map[string]any{"version": ver, "values": draft})
		}
		objID, err := apply(c, tx, draft)
		if err != nil {
			return err
		}
		if err := writeScope(c, tx, scope, ver, content, content, ctx.Viewer.ID, ctx.Now()); err != nil {
			return err
		}
		out = SiteDraftPublishOut{Version: ver + 1, Live: true, LastPublishedAt: ctx.Now().UTC()}
		return api.Audit(c, tx, ctx.Viewer.ID, auditAct, auditKind, objID, nil, ctx.Now())
	})
}
func (m *Module) publishHomeDraft(ctx *app.Ctx, in SiteDraftPublishIn) (SiteDraftPublishOut, error) {
	return publishScopeDraft(ctx, m.svc.store.d, "home_pins", "home.publish", "home", in, func(c context.Context, tx *db.Tx, draft HomeDraft) (int64, error) {
		if len(draft.ArticleIDs) > 3 {
			return 0, api.FieldErr("article_ids", "最多3篇文章")
		}
		st := tx.Step(c)
		st.Exec("DELETE FROM home_pins")
		for i, id := range draft.ArticleIDs {
			if exists, err := db.Count(c, tx, "SELECT COUNT(*) FROM pages WHERE id=? AND kind='article'", id); err != nil || exists != 1 {
				return 0, api.ErrOr(err, api.FieldErr("article_ids", "有文章已经删除，请移除后再发布"))
			}
			st.Exec("INSERT INTO home_pins(article_page_id,sort_order) VALUES(?,?)", id, i)
		}
		st.Exec("UPDATE content_home_state SET live=1,has_unpublished_changes=0,last_published_at=?", db.FormatUTC(ctx.Now()))
		return 0, st.Err
	})
}
func (m *Module) publishNewsDraft(ctx *app.Ctx, in SiteDraftPublishIn) (SiteDraftPublishOut, error) {
	return publishScopeDraft(ctx, m.svc.store.d, "news_intro", "news.publish", "page", in, func(c context.Context, tx *db.Tx, draft NewsDraft) (int64, error) {
		if _, _, err := markdown.Render(draft.IntroMD, m.svc.siteURL, nil); err != nil {
			return 0, err
		}
		var pageID int64
		if err := tx.QueryRowContext(c, "SELECT id FROM pages WHERE kind='news_index' AND slug='news' LIMIT 1").Scan(&pageID); err != nil {
			return 0, err
		}
		stamp := ctx.Now().UTC().Format(time.RFC3339Nano)
		st := tx.Step(c)
		st.Exec("UPDATE news_index SET intro=? WHERE page_id=?", draft.IntroMD, pageID)
		st.Exec("UPDATE pages SET live=1,version=version+1,has_unpublished_changes=0,first_published_at=COALESCE(first_published_at,?),last_published_at=?,updated_at=? WHERE id=?", stamp, stamp, stamp, pageID)
		return pageID, st.Err
	})
}
func (m *Module) listSiteParts(ctx *app.Ctx, _ struct{}) (SitePartsOut, error) {
	pool := m.svc.store.d.ReadPool()
	out := SitePartsOut{Items: []PlainPageItem{}, Pinned: []PinnedArticleItem{}}
	var err error
	out.Items, err = db.QueryAll(ctx.Context, pool, func(r db.Scanner) (PlainPageItem, error) {
		item, rev, err := scanPlainPage(r)
		if err == nil && rev.Valid {
			draft, derr := unmarshalRevisionJSON(rev.String, PlainPageDraft{Title: item.Title})
			if derr != nil {
				return item, fmt.Errorf("页面草稿内容损坏: %w", derr)
			}
			item.DraftTitle = &draft.Title
		}
		return item, err
	}, "SELECT p.id,p.slug,p.title,p.live,p.has_unpublished_changes,p.updated_at,p.version,r.content,p.last_published_at,r.created_at,p.expired,EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL) FROM pages p LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.kind='site_page' ORDER BY CASE p.slug WHEN 'about' THEN 0 WHEN 'terms' THEN 1 WHEN 'privacy' THEN 2 ELSE 99 END,p.id")
	db.Assign(&err, &out.Home, func() (HomeDraftOut, error) { return m.readHomeDraft(ctx, struct{}{}) })
	db.Assign(&err, &out.News, func() (NewsDraftOut, error) { return m.readNewsDraft(ctx, struct{}{}) })
	db.Assign(&err, &out.Pinned, func() ([]PinnedArticleItem, error) {
		return db.QueryAll(ctx.Context, pool, func(r db.Scanner) (item PinnedArticleItem, err error) {
			var live int
			err = r.Scan(&item.ID, &item.Title, &live)
			item.Live = live == 1
			return item, err
		}, "SELECT p.id,p.title,p.live FROM home_pins hp JOIN pages p ON p.id=hp.article_page_id WHERE p.kind='article' ORDER BY hp.sort_order ASC,hp.article_page_id ASC")
	})
	return out, err
}
func (m *Module) previewDocument(title, body string) string {
	css := api.If(m.previewStylesheet != "", `<link rel="stylesheet" href="`+html.EscapeString(m.previewStylesheet)+`">`, "")
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` +
		html.EscapeString(title) + ` · 草稿预览</title>` + css + `</head><body><main id="main" class="c-reading"><article class="c-article"><header class="c-article__head"><h1 class="c-article__title">` +
		html.EscapeString(title) + `</h1></header><div class="c-prose">` + body + `</div></article></main></body></html>`
}
func (m *Module) previewViewer(w http.ResponseWriter, r *http.Request, capReq app.Cap) *app.Viewer {
	api.SetHeaders(w, "Content-Type", "text/html; charset=utf-8", "Cache-Control", "no-store, private", "X-Content-Type-Options", "nosniff", "Referrer-Policy", "no-referrer", "Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self' data:; font-src 'self'; frame-src https://player.bilibili.com; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
	if m.previewResolver == nil {
		http.Error(w, "预览暂时不可用", http.StatusServiceUnavailable)
		return nil
	}
	v := m.previewResolver(r)
	if v == nil || v.Disabled || v.ID <= 0 || !v.HasCap("admin.enter") {
		http.Error(w, "要先登录", http.StatusUnauthorized)
		return nil
	}
	if capReq != "" && !v.HasCap(capReq) {
		http.Error(w, "没有权限", http.StatusForbidden)
		return nil
	}
	return v
}
func (m *Module) markdownPreview(ctx *app.Ctx, bodyMD string) (string, error) {
	if len(bodyMD) > 1024*1024 {
		return "", api.FieldErr("body_md", "正文不超过1 MB")
	}
	rendered, _, err := markdown.Render(bodyMD, m.svc.siteURL, nil)
	token := make([]byte, 32)
	if err == nil {
		_, err = rand.Read(token)
	}
	if err != nil {
		return "", err
	}
	key, now := hex.EncodeToString(token), ctx.Now()
	m.previews.mu.Lock()
	defer m.previews.mu.Unlock()
	if m.previews.documents == nil {
		m.previews.documents = map[string]contentPreview{}
	}
	for k, e := range m.previews.documents {
		if !e.Expires.After(now) {
			delete(m.previews.documents, k)
		}
	}
	if len(m.previews.documents) >= 128 {
		return "", api.TooManyRequests(time.Minute)
	}
	m.previews.documents[key] = contentPreview{OwnerID: ctx.Viewer.ID, HTML: m.previewDocument("正文预览", rendered), Expires: now.Add(5 * time.Minute)}
	return "/api/admin/previews/" + key, nil
}
func (m *Module) serveMarkdownPreview(w http.ResponseWriter, r *http.Request) {
	v := m.previewViewer(w, r, "")
	if v == nil {
		return
	}
	key := r.PathValue("token")
	if _, err := hex.DecodeString(key); len(key) != 64 || err != nil {
		http.NotFound(w, r)
		return
	}
	m.previews.mu.Lock()
	entry, ok := m.previews.documents[key]
	if ok && !entry.Expires.After(time.Now()) {
		delete(m.previews.documents, key)
		ok = false
	}
	m.previews.mu.Unlock()
	if !ok || entry.OwnerID != v.ID {
		http.NotFound(w, r)
		return
	}
	_, _ = fmt.Fprint(w, entry.HTML)
}
func (m *Module) serveSimplePreview(w http.ResponseWriter, r *http.Request, render func(*app.Ctx) (string, string, int, error)) {
	v := m.previewViewer(w, r, CapSitePagesManage)
	if v == nil {
		return
	}
	if title, body, code, err := render(&app.Ctx{Context: r.Context(), Viewer: v}); code == http.StatusNotFound {
		http.NotFound(w, r)
	} else if err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
	} else {
		_, _ = fmt.Fprint(w, m.previewDocument(title, body))
	}
}
func (m *Module) servePlainPagePreview(w http.ResponseWriter, r *http.Request) {
	m.serveSimplePreview(w, r, func(ctx *app.Ctx) (string, string, int, error) {
		id, ok := api.ParseID(r.PathValue("id"))
		if !ok {
			return "", "", http.StatusNotFound, nil
		}
		res, err := readPlainPageRow(ctx.Context, m.svc.store.d.ReadPool(), int64(id))
		if err != nil {
			return "", "", http.StatusNotFound, err
		}
		rendered, _, err := markdown.Render(res.Draft.BodyMD, m.svc.siteURL, nil)
		return res.Draft.Title, rendered, 0, err
	})
}
func (m *Module) serveHomePreview(w http.ResponseWriter, r *http.Request) {
	m.serveSimplePreview(w, r, func(ctx *app.Ctx) (string, string, int, error) {
		draft, err := m.readHomeDraft(ctx, struct{}{})
		if err != nil {
			return "", "", 0, err
		}
		var body strings.Builder
		body.WriteString("<ol>")
		for _, id := range draft.Draft.ArticleIDs {
			a, err := getArticleByID(ctx.Context, m.svc.store.d.ReadPool(), id)
			if err != nil {
				return "", "", 0, err
			}
			if a != nil && a.Live && a.Public {
				body.WriteString("<li><h2>" + html.EscapeString(a.Title) + "</h2><p>" + html.EscapeString(a.Summary) + "</p></li>")
			}
		}
		return "首页置顶", body.String() + "</ol>", 0, nil
	})
}
func (m *Module) serveNewsPreview(w http.ResponseWriter, r *http.Request) {
	m.serveSimplePreview(w, r, func(ctx *app.Ctx) (string, string, int, error) {
		draft, err := m.readNewsDraft(ctx, struct{}{})
		if err != nil {
			return "", "", 0, err
		}
		body, _, err := markdown.Render(draft.Draft.IntroMD, m.svc.siteURL, nil)
		return "资讯栏目的介绍", body, 0, err
	})
}
func (m *Module) draftProjection(ctx *app.Ctx, article *Article, draft ArticleRevisionContent, anchorThreshold int) (NewsDetailOut, error) {
	preview := *article
	preview.Title, preview.Slug, preview.Summary, preview.BodyMD = draft.Title, draft.Slug, draft.Summary, draft.BodyMD
	preview.CategoryID, preview.CoverImageID, preview.AuthorID, preview.RelatedTournamentID = draft.CategoryID, draft.CoverImageID, draft.AuthorID, draft.RelatedTournamentID
	preview.CommentsEnabled, preview.SeoTitle, preview.SearchDescription, preview.CategoryName = draft.CommentsEnabled, draft.SeoTitle, draft.SearchDescription, ""
	headings, err := fillRenderedArticle(&preview, m.svc.siteURL, anchorThreshold)
	if err == nil && draft.CategoryID != nil {
		if cat, cerr := getCategoryByID(ctx.Context, m.svc.store.d.ReadPool(), *draft.CategoryID); cerr != nil {
			return NewsDetailOut{}, cerr
		} else if cat != nil {
			preview.CategoryName = cat.Name
		}
	}
	if err != nil {
		return NewsDetailOut{}, err
	}
	out, err := m.svc.articleProjection(ctx, &preview)
	if len(headings) < anchorThreshold {
		out.Headings = nil
	}
	return out, err
}
func (m *Module) articlePreviewPage(ctx *app.Ctx, id api.ID, sort string, commPage int) (NewsDetailOut, error) {
	article, err := m.authorizedArticle(ctx, int64(id))
	var draft ArticleRevisionContent
	db.Assign(&err, &draft, func() (ArticleRevisionContent, error) {
		return loadLatestDraft(ctx.Context, m.svc.store.d.ReadPool(), article)
	})
	var out NewsDetailOut
	db.Assign(&err, &out, func() (NewsDetailOut, error) { return m.draftProjection(ctx, article, draft, 0) })
	if err == nil {
		out.Thread = &ListCommentsResult{Page: 1, PageSize: 20, Comments: []*Comment{}}
		if article.Live && article.Public {
			out.Thread, err = m.svc.ListComments(ctx, article.ID, ListCommentsInput{SortBy: sort, Page: commPage, PageSize: 20})
		}
	}
	return out, err
}
func (m *Module) serveArticlePreview(w http.ResponseWriter, r *http.Request) {
	v := m.previewViewer(w, r, "")
	if v == nil {
		return
	}
	id, ok := api.ParseID(r.PathValue("id"))
	ctx := &app.Ctx{Context: r.Context(), Viewer: v}
	var article *Article
	var err error
	if ok {
		article, err = m.authorizedArticle(ctx, int64(id))
	}
	if !ok || err != nil || article == nil {
		http.NotFound(w, r)
		return
	}
	var draft ArticleRevisionContent
	if val := r.URL.Query().Get("revision"); val != "" {
		rev, err := strconv.ParseInt(val, 10, 64)
		res, rerr := m.articleRevision(ctx, ArticleRevisionIn{ID: id, Revision: api.ID(rev)})
		if err != nil || rev <= 0 || rerr != nil {
			http.NotFound(w, r)
			return
		}
		draft = res.Draft
	} else if draft, err = loadLatestDraft(r.Context(), m.svc.store.d.ReadPool(), article); err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	proj, err := m.draftProjection(ctx, article, draft, 3)
	if err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	cover := api.If(proj.CoverImageID != nil, proj.CoverImageID, proj.DefaultCoverImageID)
	var coverURL, avatarURL, pubStr, pubISO string
	if cover != nil {
		coverURL = fmt.Sprintf("/media/r/%d/fill-2400x1200.webp", *cover)
	}
	if proj.Author != nil && proj.Author.IsActive && proj.Author.AvatarImageID != nil {
		avatarURL = fmt.Sprintf("/media/r/%d/fill-88x88.webp", *proj.Author.AvatarImageID)
	}
	if article.FirstPublishedAt != nil {
		pubStr, pubISO = article.FirstPublishedAt.In(shanghai).Format("2006.01.02"), article.FirstPublishedAt.In(shanghai).Format(time.RFC3339)
	}
	var buf bytes.Buffer
	if articlePreviewTmpl.Execute(&buf, map[string]any{
		"Title":       api.If(strings.TrimSpace(proj.Title) == "", "（无标题）", proj.Title),
		"Description": api.If(proj.SearchDescription != "", proj.SearchDescription, proj.Summary),
		"Stylesheet":  m.previewStylesheet, "Body": template.HTML(proj.BodyHTML), "Summary": proj.Summary,
		"Category":    api.If(proj.CategoryName != "", proj.CategoryName, "未选分类"),
		"CategoryURL": api.If(proj.CategorySlug != "", "/news/?category="+url.QueryEscape(proj.CategorySlug), "/news/"),
		"CoverURL":    coverURL, "Author": proj.Author, "AuthorCount": proj.AuthorArticleCount, "AuthorAvatarURL": avatarURL,
		"Published": pubStr, "PublishedISO": pubISO, "ReadingTime": proj.ReadingTime, "CharCount": proj.CharCount, "Headings": proj.Headings,
	}) != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(buf.Bytes())
}

const searchPerTypeLimit = 20

var (
	searchTags     = regexp.MustCompile(`<[^>]*>`)
	foldExceptions = map[rune]string{
		0xB5: "\u03bc", 0xDF: "ss", 0x130: "i\u0307", 0x149: "\u02bcn", 0x17F: "s", 0x1F0: "j\u030c", 0x345: "\u03b9", 0x390: "\u03b9\u0308\u0301", 0x3B0: "\u03c5\u0308\u0301", 0x3C2: "\u03c3", 0x3D0: "\u03b2", 0x3D1: "\u03b8", 0x3D5: "\u03c6", 0x3D6: "\u03c0", 0x3F0: "\u03ba", 0x3F1: "\u03c1", 0x3F5: "\u03b5", 0x587: "\u0565\u0582",
		0x13F8: "\u13f0", 0x13F9: "\u13f1", 0x13FA: "\u13f2", 0x13FB: "\u13f3", 0x13FC: "\u13f4", 0x13FD: "\u13f5", 0x1C80: "\u0432", 0x1C81: "\u0434", 0x1C82: "\u043e", 0x1C83: "\u0441", 0x1C84: "\u0442", 0x1C85: "\u0442", 0x1C86: "\u044a", 0x1C87: "\u0463", 0x1C88: "\ua64b", 0x1E96: "h\u0331", 0x1E97: "t\u0308", 0x1E98: "w\u030a",
		0x1E99: "y\u030a", 0x1E9A: "a\u02be", 0x1E9B: "\u1e61", 0x1E9E: "ss", 0x1F50: "\u03c5\u0313", 0x1F52: "\u03c5\u0313\u0300", 0x1F54: "\u03c5\u0313\u0301", 0x1F56: "\u03c5\u0313\u0342", 0x1F80: "\u1f00\u03b9", 0x1F81: "\u1f01\u03b9", 0x1F82: "\u1f02\u03b9", 0x1F83: "\u1f03\u03b9", 0x1F84: "\u1f04\u03b9", 0x1F85: "\u1f05\u03b9", 0x1F86: "\u1f06\u03b9", 0x1F87: "\u1f07\u03b9",
		0x1F88: "\u1f00\u03b9", 0x1F89: "\u1f01\u03b9", 0x1F8A: "\u1f02\u03b9", 0x1F8B: "\u1f03\u03b9", 0x1F8C: "\u1f04\u03b9", 0x1F8D: "\u1f05\u03b9", 0x1F8E: "\u1f06\u03b9", 0x1F8F: "\u1f07\u03b9", 0x1F90: "\u1f20\u03b9", 0x1F91: "\u1f21\u03b9", 0x1F92: "\u1f22\u03b9", 0x1F93: "\u1f23\u03b9", 0x1F94: "\u1f24\u03b9", 0x1F95: "\u1f25\u03b9", 0x1F96: "\u1f26\u03b9", 0x1F97: "\u1f27\u03b9",
		0x1F98: "\u1f20\u03b9", 0x1F99: "\u1f21\u03b9", 0x1F9A: "\u1f22\u03b9", 0x1F9B: "\u1f23\u03b9", 0x1F9C: "\u1f24\u03b9", 0x1F9D: "\u1f25\u03b9", 0x1F9E: "\u1f26\u03b9", 0x1F9F: "\u1f27\u03b9", 0x1FA0: "\u1f60\u03b9", 0x1FA1: "\u1f61\u03b9", 0x1FA2: "\u1f62\u03b9", 0x1FA3: "\u1f63\u03b9", 0x1FA4: "\u1f64\u03b9", 0x1FA5: "\u1f65\u03b9", 0x1FA6: "\u1f66\u03b9", 0x1FA7: "\u1f67\u03b9",
		0x1FA8: "\u1f60\u03b9", 0x1FA9: "\u1f61\u03b9", 0x1FAA: "\u1f62\u03b9", 0x1FAB: "\u1f63\u03b9", 0x1FAC: "\u1f64\u03b9", 0x1FAD: "\u1f65\u03b9", 0x1FAE: "\u1f66\u03b9", 0x1FAF: "\u1f67\u03b9", 0x1FB2: "\u1f70\u03b9", 0x1FB3: "\u03b1\u03b9", 0x1FB4: "\u03ac\u03b9", 0x1FB6: "\u03b1\u0342", 0x1FB7: "\u03b1\u0342\u03b9", 0x1FBC: "\u03b1\u03b9", 0x1FBE: "\u03b9", 0x1FC2: "\u1f74\u03b9",
		0x1FC3: "\u03b7\u03b9", 0x1FC4: "\u03ae\u03b9", 0x1FC6: "\u03b7\u0342", 0x1FC7: "\u03b7\u0342\u03b9", 0x1FCC: "\u03b7\u03b9", 0x1FD2: "\u03b9\u0308\u0300", 0x1FD3: "\u03b9\u0308\u0301", 0x1FD6: "\u03b9\u0342", 0x1FD7: "\u03b9\u0308\u0342", 0x1FE2: "\u03c5\u0308\u0300", 0x1FE3: "\u03c5\u0308\u0301", 0x1FE4: "\u03c1\u0313", 0x1FE6: "\u03c5\u0342", 0x1FE7: "\u03c5\u0308\u0342",
		0x1FF2: "\u1f7c\u03b9", 0x1FF3: "\u03c9\u03b9", 0x1FF4: "\u03ce\u03b9", 0x1FF6: "\u03c9\u0342", 0x1FF7: "\u03c9\u0342\u03b9", 0x1FFC: "\u03c9\u03b9", 0xFB00: "ff", 0xFB01: "fi", 0xFB02: "fl", 0xFB03: "ffi", 0xFB04: "ffl", 0xFB05: "st", 0xFB06: "st", 0xFB13: "\u0574\u0576", 0xFB14: "\u0574\u0565", 0xFB15: "\u0574\u056b", 0xFB16: "\u057e\u0576", 0xFB17: "\u0574\u056d",
	}
)

type (
	SearchArticle struct {
		ID               int64      `json:"id"`
		Slug             string     `json:"slug"`
		Title            string     `json:"title"`
		Summary          string     `json:"summary"`
		CategoryName     string     `json:"category_name"`
		FirstPublishedAt *time.Time `json:"first_published_at,omitempty"`
	}
	SearchMember struct {
		ID       int64  `json:"id"`
		Nickname string `json:"nickname"`
		Motto    string `json:"motto"`
	}
	SearchTournament struct {
		ID      int64  `json:"id"`
		Title   string `json:"title"`
		Summary string `json:"summary"`
	}
	SearchHit struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Excerpt string `json:"excerpt"`
		Meta    string `json:"meta"`
	}
	SearchGroup struct {
		Key       string      `json:"key"`
		Label     string      `json:"label"`
		Hits      []SearchHit `json:"hits"`
		Truncated bool        `json:"truncated"`
	}
	SearchResult struct {
		Query       string              `json:"query"`
		Groups      []SearchGroup       `json:"groups"`
		Articles    []*SearchArticle    `json:"articles"`
		Members     []*SearchMember     `json:"members"`
		Tournaments []*SearchTournament `json:"tournaments"`
	}
	SearchIn struct {
		Q string `query:"q"`
	}
)

func queryWhitespace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }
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
func searchMatches(text string, terms []string) bool {
	folded := caseFold(text)
	for _, t := range terms {
		if !strings.Contains(folded, t) {
			return false
		}
	}
	return len(terms) > 0
}
func searchExcerpt(text string, terms []string) string {
	text = strings.Join(strings.FieldsFunc(searchTags.ReplaceAllString(text, ""), queryWhitespace), " ")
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
	return api.If(start > 0, "…", "") + string(runes[start:end]) + api.If(end < len(runes), "…", "")
}
func (g *SearchGroup) add(hit SearchHit) {
	if len(g.Hits) < searchPerTypeLimit {
		g.Hits = append(g.Hits, hit)
	} else {
		g.Truncated = true
	}
}
func (s *Service) walkSearch(ctx context.Context, query string, read func(*sql.Rows) (bool, error)) error {
	rows, err := s.store.d.ReadPool().QueryContext(ctx, query)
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
			if count++; count > searchPerTypeLimit {
				break
			}
		}
	}
	return rows.Err()
}
func appendBounded[T any](list *[]T, item T) {
	if len(*list) < searchPerTypeLimit {
		*list = append(*list, item)
	}
}
func (s *Service) Search(ctx context.Context, rawQuery string) (*SearchResult, error) {
	qRunes := []rune(strings.TrimFunc(rawQuery, queryWhitespace))
	q := string(qRunes[:min(len(qRunes), 50)])
	terms := strings.FieldsFunc(caseFold(q), queryWhitespace)
	terms = terms[:min(len(terms), 5)]
	res := &SearchResult{Query: q, Groups: []SearchGroup{{Key: "articles", Label: "文章", Hits: []SearchHit{}}, {Key: "events", Label: "活动", Hits: []SearchHit{}}, {Key: "members", Label: "成员", Hits: []SearchHit{}}}, Articles: []*SearchArticle{}, Members: []*SearchMember{}, Tournaments: []*SearchTournament{}}
	if len(terms) == 0 {
		return res, nil
	}
	err := s.walkSearch(ctx, `SELECT p.id,p.slug,p.title,a.summary,a.body_plain,IFNULL(c.name,''),p.first_published_at FROM pages p JOIN articles a ON a.page_id=p.id LEFT JOIN article_categories c ON c.id=a.category_id WHERE p.kind='article' AND p.live=1 AND p.is_public=1 AND p.search_public=1 ORDER BY p.last_published_at DESC,p.id DESC`, func(rows *sql.Rows) (bool, error) {
		it, body, first := &SearchArticle{}, "", sql.NullString{}
		err := rows.Scan(&it.ID, &it.Slug, &it.Title, &it.Summary, &body, &it.CategoryName, &first)
		text := it.Title + "\n" + it.Summary + "\n" + body
		if err != nil || !searchMatches(text, terms) {
			return false, err
		}
		it.FirstPublishedAt = db.NullTime(first)
		res.Groups[0].add(SearchHit{it.Title, "/news/" + it.Slug + "/", searchExcerpt(text, terms), api.If(it.CategoryName != "", it.CategoryName, "文章")})
		appendBounded(&res.Articles, it)
		return true, nil
	})
	db.Run(&err, func() error {
		return s.walkSearch(ctx, `SELECT id,title,summary,description_plain FROM tournaments WHERE status IN ('published','finished') ORDER BY updated_at DESC,id DESC`, func(rows *sql.Rows) (bool, error) {
			it, desc := &SearchTournament{}, ""
			err := rows.Scan(&it.ID, &it.Title, &it.Summary, &desc)
			text := it.Title + "\n" + it.Summary + "\n" + desc
			if err != nil || !searchMatches(text, terms) {
				return false, err
			}
			res.Groups[1].add(SearchHit{it.Title, fmt.Sprintf("/tournaments/%d/", it.ID), searchExcerpt(text, terms), "活动"})
			appendBounded(&res.Tournaments, it)
			return true, nil
		})
	})
	db.Run(&err, func() error {
		return s.walkSearch(ctx, `SELECT id,nickname,motto FROM users WHERE is_active=1 AND email_verified_at IS NOT NULL ORDER BY nickname,id`, func(rows *sql.Rows) (bool, error) {
			it := &SearchMember{}
			if err := rows.Scan(&it.ID, &it.Nickname, &it.Motto); err != nil || !searchMatches(it.Nickname, terms) {
				return false, err
			}
			res.Groups[2].add(SearchHit{it.Nickname, fmt.Sprintf("/members/%d/", it.ID), it.Motto, "成员"})
			appendBounded(&res.Members, it)
			return true, nil
		})
	})
	return res, err
}

const (
	CapCommentsModerate = app.Cap("comments.moderate")
	commentFromSQL      = `SELECT c.id, c.article_id, c.user_id, IFNULL(u.nickname, '已注销用户'), c.parent_id, c.reply_to_user_id, IFNULL(ru.nickname, ''), c.content, c.is_pinned, c.is_hidden, c.is_deleted, c.like_count, c.version, c.created_at, c.updated_at, c.edited_at FROM comments c LEFT JOIN users u ON u.id=c.user_id LEFT JOIN users ru ON ru.id=c.reply_to_user_id `
)

type (
	Comment struct {
		ID              int64      `json:"id"`
		ArticleID       int64      `json:"article_id"`
		UserID          *int64     `json:"user_id,omitempty"`
		AuthorName      string     `json:"author_name"`
		ParentID        *int64     `json:"parent_id,omitempty"`
		ReplyToUserID   *int64     `json:"reply_to_user_id,omitempty"`
		ReplyToUserName string     `json:"reply_to_user_name,omitempty"`
		Content         string     `json:"content"`
		IsPinned        bool       `json:"is_pinned"`
		IsHidden        bool       `json:"is_hidden"`
		IsDeleted       bool       `json:"is_deleted"`
		IsTombstone     bool       `json:"is_tombstone,omitempty"`
		LikeCount       int        `json:"like_count"`
		LikedByMe       bool       `json:"liked_by_me,omitempty"`
		ReplyCount      int        `json:"reply_count,omitempty"`
		Replies         []*Comment `json:"replies,omitempty"`
		Version         int64      `json:"version"`
		CreatedAt       time.Time  `json:"created_at"`
		UpdatedAt       time.Time  `json:"updated_at"`
		EditedAt        *time.Time `json:"edited_at"`
	}
	AdminCommentRow struct {
		IsTopLevel   bool      `json:"is_top_level"`
		ID           int64     `json:"id"`
		ArticleID    int64     `json:"article_id"`
		ArticleTitle string    `json:"article_title"`
		ArticleSlug  string    `json:"article_slug"`
		AuthorID     int64     `json:"author_id"`
		AuthorName   string    `json:"author_name"`
		Content      string    `json:"content"`
		IsPinned     bool      `json:"is_pinned"`
		IsHidden     bool      `json:"is_hidden"`
		IsDeleted    bool      `json:"is_deleted"`
		LikeCount    int       `json:"like_count"`
		CreatedAt    time.Time `json:"created_at"`
	}
	CreateCommentInput struct {
		ArticleID int64  `json:"article_id"`
		ParentID  *int64 `json:"parent_id,omitempty"`
		Content   string `json:"content"`
	}
	EditCommentInput struct {
		Content string `json:"content"`
	}
	ListCommentsInput struct {
		SortBy   string `json:"sort"`
		Page     int    `json:"page"`
		PageSize int    `json:"page_size"`
	}
	ListCommentsResult struct {
		Total    int        `json:"total"`
		Page     int        `json:"page"`
		PageSize int        `json:"page_size"`
		Comments []*Comment `json:"comments"`
	}
	commentOut struct {
		Comment *Comment `json:"comment"`
	}
)

func (s *Service) isCommentMod(v *app.Viewer) bool {
	return s.validViewer(v) && (v.Superuser || v.HasCap(CapCommentsModerate))
}
func rootVisibility(isMod bool) string {
	return api.If(isMod, ` AND (c.is_deleted=0 OR EXISTS (SELECT 1 FROM comments r WHERE r.parent_id=c.id AND r.is_deleted=0))`,
		` AND ((c.is_hidden=0 AND c.is_deleted=0) OR EXISTS (SELECT 1 FROM comments r WHERE r.parent_id=c.id AND r.is_hidden=0 AND r.is_deleted=0))`)
}
func (s *Store) CountRoots(ctx context.Context, articleID int64, isMod bool) (int, error) {
	return db.Count(ctx, s.d.ReadPool(), `SELECT COUNT(*) FROM comments c WHERE c.article_id=? AND c.parent_id IS NULL`+rootVisibility(isMod), articleID)
}
func scanComment(row db.Scanner) (*Comment, error) {
	c, uid, pid, ruid, pin, hide, del, created, updated, edited := Comment{}, sql.NullInt64{}, sql.NullInt64{}, sql.NullInt64{}, 0, 0, 0, "", "", sql.NullString{}
	if err := row.Scan(&c.ID, &c.ArticleID, &uid, &c.AuthorName, &pid, &ruid, &c.ReplyToUserName, &c.Content, &pin, &hide, &del, &c.LikeCount, &c.Version, &created, &updated, &edited); err != nil {
		return nil, err
	}
	c.UserID, c.ParentID, c.ReplyToUserID = db.NullInt64(uid), db.NullInt64(pid), db.NullInt64(ruid)
	c.IsPinned, c.IsHidden, c.IsDeleted = pin == 1, hide == 1, del == 1
	c.Content, c.CreatedAt, c.UpdatedAt = api.If(c.IsDeleted, "[该评论已删除]", c.Content), db.MustTime(created), db.MustTime(updated)
	if edited.Valid {
		at, err := db.ParseUTC(edited.String)
		if err != nil {
			return nil, fmt.Errorf("读取评论编辑时间: %w", err)
		}
		c.EditedAt = &at
	}
	return &c, nil
}
func getComment(ctx context.Context, q db.DBTX, id int64) (*Comment, error) {
	c, err := scanComment(q.QueryRowContext(ctx, commentFromSQL+`WHERE c.id = ?`, id))
	return api.If(errors.Is(err, sql.ErrNoRows), nil, c), api.If(errors.Is(err, sql.ErrNoRows), nil, err)
}
func mustComment(ctx context.Context, q db.DBTX, id int64) (*Comment, error) {
	c, err := getComment(ctx, q, id)
	return api.Require(c, err, "评论不存在")
}
func requireCommentArticle(ctx context.Context, q db.DBTX, articleID int64, mustOpen bool) error {
	var enabled int
	err := api.Found(q.QueryRowContext(ctx, `SELECT a.comments_enabled FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.id=? AND p.kind='article' AND p.live=1 AND p.is_public=1`, articleID).Scan(&enabled), "文章不存在或未发布")
	return api.If[error](err == nil && mustOpen && enabled != 1, api.Invalid("文章已关闭评论"), err)
}
func (s *Service) submitCommentModeration(ctx *app.Ctx, c *Comment) {
	if s.mod != nil && c != nil {
		if err := s.mod.Submit(ctx.Context, "comment", c.ID, "body", c.Content, fmt.Sprintf("/news/%d/#comment-%d", c.ArticleID, c.ID), ctx.Viewer.ID); err != nil {
			slog.Warn("评论送审失败", "id", c.ID, "err", err.Error())
		}
	}
}
func validateCommentBody(ctx *app.Ctx, raw string) (string, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil || !v.CanUse("article_comment") {
		return "", api.ErrOr(err, api.Forbidden())
	}
	content := strings.TrimSpace(raw)
	return content, api.If[error](content == "" || utf8.RuneCountInString(content) > 500, api.Invalid(api.If(content == "", "评论内容不能为空", "评论内容最多 500 字")), nil)
}
func (s *Service) CreateComment(ctx *app.Ctx, in CreateCommentInput) (*Comment, error) {
	content, err := validateCommentBody(ctx, in.Content)
	if err != nil {
		return nil, err
	}
	var newID int64
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err = s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := requireCommentArticle(txCtx, tx, in.ArticleID, true); err != nil {
			return err
		}
		var parentID, replyToUserID *int64
		if in.ParentID != nil && *in.ParentID > 0 {
			parent, err := getComment(txCtx, tx, *in.ParentID)
			if err != nil || parent == nil || parent.ArticleID != in.ArticleID || parent.IsDeleted || parent.IsHidden {
				return api.ErrOr(err, api.Invalid(api.If(parent == nil || parent.ArticleID != in.ArticleID, "所回复的评论不存在", "所回复的评论已被删除或隐藏，无法回复")))
			}
			pid := parent.ID
			replyToUserID, parentID = parent.UserID, api.If(parent.ParentID != nil, parent.ParentID, &pid)
		}
		newID, err = db.InsertID(txCtx, tx, `INSERT INTO comments (article_id,user_id,parent_id,reply_to_user_id,content,is_pinned,is_hidden,is_deleted,like_count,version,created_at,updated_at) VALUES (?,?,?,?,?,0,0,0,0,1,?,?)`, in.ArticleID, ctx.Viewer.ID, parentID, replyToUserID, content, now, now)
		return err
	}); err != nil {
		return nil, err
	}
	created, err := getComment(ctx.Context, s.store.d.ReadPool(), newID)
	if err == nil {
		s.submitCommentModeration(ctx, created)
	}
	return created, err
}
func loadCommentTx(ctx context.Context, q db.DBTX, id int64, mustOpen bool) (*Comment, error) {
	c, err := mustComment(ctx, q, id)
	if err == nil {
		err = requireCommentArticle(ctx, q, c.ArticleID, mustOpen)
	}
	return c, err
}
func (s *Service) EditComment(ctx *app.Ctx, id int64, in EditCommentInput) (*Comment, error) {
	content, err := validateCommentBody(ctx, in.Content)
	if err != nil {
		return nil, err
	}
	var unchanged *Comment
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err = s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		comment, err := loadCommentTx(txCtx, tx, id, false)
		if err != nil || comment.UserID == nil || *comment.UserID != ctx.Viewer.ID {
			return api.ErrOr(err, api.Forbidden())
		}
		if err := requireCommentArticle(txCtx, tx, comment.ArticleID, true); err != nil {
			return err
		}
		if !comment.IsHidden && !comment.IsDeleted && content == comment.Content {
			unchanged = comment
			return nil
		}
		n, err := db.ExecRows(txCtx, tx, `UPDATE comments SET content=?,version=version+1,updated_at=?,edited_at=? WHERE id=? AND user_id=? AND is_deleted=0 AND is_hidden=0`, content, now, now, id, ctx.Viewer.ID)
		return api.If[error](err == nil && n == 0, api.Invalid("评论无法编辑或已被隐藏/删除"), err)
	}); err != nil || unchanged != nil {
		return unchanged, err
	}
	edited, err := getComment(ctx.Context, s.store.d.ReadPool(), id)
	if err == nil {
		s.submitCommentModeration(ctx, edited)
	}
	return edited, err
}
func (s *Service) DeleteComment(ctx *app.Ctx, id int64) error {
	if _, err := api.RequireLogin(ctx); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		c, err := loadCommentTx(txCtx, tx, id, false)
		if err != nil || c.UserID == nil || *c.UserID != ctx.Viewer.ID {
			return api.ErrOr(err, api.Forbidden())
		}
		if c.IsHidden {
			return api.Invalid("评论已被管理员隐藏，作者无法删除")
		}
		n, err := db.ExecRows(txCtx, tx, `UPDATE comments SET is_deleted=1,content='',is_pinned=0,version=version+1,updated_at=? WHERE id=? AND user_id=? AND is_hidden=0 AND is_deleted=0`, now, id, ctx.Viewer.ID)
		return api.If[error](err == nil && n == 0, api.Invalid("评论不存在、已删除或已被管理员隐藏"), err)
	})
}
func (s *Service) SetHidden(ctx *app.Ctx, id int64, hidden bool) error {
	if !s.isCommentMod(ctx.Viewer) {
		return api.Forbidden()
	}
	return s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := loadCommentTx(txCtx, tx, id, false); err != nil {
			return err
		}
		return db.Exec(txCtx, tx, `UPDATE comments SET is_hidden=?`+api.If(hidden, `,is_pinned=0`, ``)+`,version=version+1,updated_at=? WHERE id=?`, db.BoolInt(hidden), time.Now().UTC().Format(time.RFC3339Nano), id)
	})
}
func (s *Service) SetPinned(ctx *app.Ctx, articleID, commentID int64, pinned bool) error {
	if !s.isCommentMod(ctx.Viewer) {
		return api.Forbidden()
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		c, err := mustComment(txCtx, tx, commentID)
		if err != nil || c.ArticleID != articleID {
			return api.ErrOr(err, api.NotFound("评论不存在"))
		}
		if err := requireCommentArticle(txCtx, tx, c.ArticleID, false); err != nil {
			return err
		}
		if !pinned {
			return db.Exec(txCtx, tx, `UPDATE comments SET is_pinned=0,version=version+1,updated_at=? WHERE id=? AND article_id=?`, now, commentID, articleID)
		}
		if err := db.Exec(txCtx, tx, `UPDATE comments SET is_pinned=0 WHERE article_id=? AND is_pinned=1`, articleID); err != nil {
			return err
		}
		n, err := db.ExecRows(txCtx, tx, `UPDATE comments SET is_pinned=1,version=version+1,updated_at=? WHERE id=? AND article_id=? AND parent_id IS NULL AND is_hidden=0 AND is_deleted=0`, now, commentID, articleID)
		return api.If[error](err == nil && n == 0, api.Invalid("只能置顶未隐藏、未删除的顶层评论"), err)
	})
}
func (s *Service) ToggleLike(ctx *app.Ctx, commentID int64) (isLiked bool, count int, err error) {
	if _, err := api.RequireLogin(ctx); err != nil {
		return false, 0, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return isLiked, count, s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		c, err := loadCommentTx(txCtx, tx, commentID, false)
		if err != nil || c.IsHidden || c.IsDeleted {
			return api.ErrOr(err, api.NotFound("评论不存在或已不可见"))
		}
		exists, _ := db.Count(txCtx, tx, `SELECT COUNT(*) FROM comment_likes WHERE comment_id=? AND user_id=?`, commentID, ctx.Viewer.ID)
		st := tx.Step(txCtx)
		if exists > 0 {
			st.Exec(`DELETE FROM comment_likes WHERE comment_id=? AND user_id=?`, commentID, ctx.Viewer.ID)
			st.Exec(`UPDATE comments SET like_count=MAX(0,like_count-1) WHERE id=?`, commentID)
		} else {
			st.Exec(`INSERT INTO comment_likes (comment_id,user_id,created_at) VALUES (?,?,?)`, commentID, ctx.Viewer.ID, now)
			st.Exec(`UPDATE comments SET like_count=like_count+1 WHERE id=?`, commentID)
			isLiked = true
		}
		st.Scan(`SELECT like_count FROM comments WHERE id=?`, []any{commentID}, &count)
		return st.Err
	})
}
func (s *Service) ListComments(ctx *app.Ctx, articleID int64, in ListCommentsInput) (*ListCommentsResult, error) {
	pool := s.store.d.ReadPool()
	if err := requireCommentArticle(ctx.Context, pool, articleID, false); err != nil {
		return nil, err
	}
	page, pageSize, isMod := max(in.Page, 1), api.If(in.PageSize < 1 || in.PageSize > 50, 20, in.PageSize), s.isCommentMod(ctx.Viewer)
	where := "WHERE c.article_id=? AND c.parent_id IS NULL" + rootVisibility(isMod)
	total, err := db.Count(ctx.Context, pool, `SELECT COUNT(*) FROM comments c `+where, articleID)
	if err != nil {
		return nil, err
	}
	order := api.If(in.SortBy == "top", " ORDER BY c.is_pinned DESC, c.like_count DESC, (SELECT COUNT(*) FROM comments sub WHERE sub.parent_id=c.id) DESC, c.id DESC", " ORDER BY c.is_pinned DESC, c.id DESC")
	roots, err := db.QueryAll(ctx.Context, pool, func(r db.Scanner) (*Comment, error) {
		c, err := scanComment(r)
		if err == nil && !isMod && (c.IsDeleted || c.IsHidden) {
			c.IsTombstone, c.Content = true, api.If(c.IsDeleted, c.Content, "[该评论已隐藏]")
		}
		return c, err
	}, commentFromSQL+where+order+` LIMIT ? OFFSET ?`, articleID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, err
	}
	rootIDs := make([]int64, len(roots))
	for i, r := range roots {
		rootIDs[i] = r.ID
	}
	repliesMap, allIDs := map[int64][]*Comment{}, append([]int64{}, rootIDs...)
	if len(rootIDs) > 0 {
		ph, args := db.InClause(rootIDs)
		reps, err := db.QueryAll(ctx.Context, pool, scanComment, commentFromSQL+"WHERE c.parent_id IN ("+ph+") AND c.is_deleted=0"+api.If(!isMod, " AND c.is_hidden=0", "")+` ORDER BY c.id ASC`, args...)
		if err != nil {
			return nil, err
		}
		for _, rep := range reps {
			if rep.ParentID != nil {
				repliesMap[*rep.ParentID], allIDs = append(repliesMap[*rep.ParentID], rep), append(allIDs, rep.ID)
			}
		}
	}
	myLikes := map[int64]bool{}
	if s.validViewer(ctx.Viewer) && len(allIDs) > 0 {
		ph, args := db.InClause(allIDs)
		ids, _ := db.QueryCol[int64](ctx.Context, pool, `SELECT comment_id FROM comment_likes WHERE user_id=? AND comment_id IN (`+ph+`)`, append([]any{ctx.Viewer.ID}, args...)...)
		for _, cid := range ids {
			myLikes[cid] = true
		}
	}
	for _, r := range roots {
		reps := repliesMap[r.ID]
		r.LikedByMe, r.ReplyCount, r.Replies = myLikes[r.ID], len(reps), reps
		for _, rep := range reps {
			rep.LikedByMe = myLikes[rep.ID]
		}
	}
	return &ListCommentsResult{Total: total, Page: page, PageSize: pageSize, Comments: roots}, nil
}
func (s *Service) ListAdminComments(ctx *app.Ctx, q string, hidden, pinned *bool, page, pageSize int) ([]AdminCommentRow, int, error) {
	if !s.isCommentMod(ctx.Viewer) {
		return nil, 0, api.Forbidden()
	}
	page, pageSize = api.ClampPage(page, pageSize, 50, 100)
	where, args := []string(nil), []any(nil)
	if q = strings.TrimSpace(q); q != "" {
		where, args = append(where, "c.content LIKE ?"), append(args, "%"+q+"%")
	}
	if hidden != nil {
		where, args = append(where, "c.is_hidden=?"), append(args, db.BoolInt(*hidden))
	}
	if pinned != nil {
		where, args = append(where, "c.is_pinned=?"), append(args, db.BoolInt(*pinned))
	}
	wc := api.If(len(where) > 0, "WHERE "+strings.Join(where, " AND "), "")
	total, err := db.Count(ctx.Context, s.store.d.ReadPool(), "SELECT COUNT(*) FROM comments c "+wc, args...)
	if err != nil {
		return nil, 0, err
	}
	items, err := db.QueryAll(ctx.Context, s.store.d.ReadPool(), func(r db.Scanner) (row AdminCommentRow, err error) {
		atStr, pin, hide, del := "", 0, 0, 0
		err = r.Scan(&row.ID, &row.ArticleID, &row.ArticleTitle, &row.ArticleSlug, &row.AuthorID, &row.AuthorName, &row.Content, &pin, &hide, &del, &row.LikeCount, &atStr, &row.IsTopLevel)
		row.IsPinned, row.IsHidden, row.IsDeleted = pin != 0, hide != 0, del != 0
		if row.CreatedAt, _ = db.ParseUTC(atStr); row.CreatedAt.IsZero() {
			row.CreatedAt, _ = time.Parse(time.RFC3339Nano, atStr)
		}
		return row, err
	}, `SELECT c.id,c.article_id,COALESCE(p.title,''),COALESCE(p.slug,''),COALESCE(c.user_id,0),COALESCE(u.nickname,''),c.content,c.is_pinned,c.is_hidden,c.is_deleted,c.like_count,c.created_at,c.parent_id IS NULL FROM comments c LEFT JOIN pages p ON p.id=c.article_id LEFT JOIN users u ON u.id=c.user_id `+wc+` ORDER BY c.id DESC LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	return items, total, err
}

type (
	commentsQueryIn struct {
		api.IDIn
		Sort     string `query:"sort"`
		Page     int    `query:"page"`
		PageSize int    `query:"page_size"`
	}
	createCommentIn struct {
		api.IDIn
		ParentID *int64 `json:"parent_id,omitempty"`
		Content  string `json:"content"`
	}
	editCommentIn struct {
		api.IDIn
		EditCommentInput
	}
	likeOut struct {
		Liked     bool `json:"liked"`
		LikeCount int  `json:"like_count"`
	}
	hideCommentIn struct {
		api.IDIn
		Hidden bool `json:"hidden"`
	}
	pinCommentIn struct {
		api.IDIn
		ArticleID int64 `json:"article_id"`
		Pinned    bool  `json:"pinned"`
	}
	adminCommentsIn struct {
		Q        string `query:"q"`
		Hidden   *bool  `query:"hidden"`
		Pinned   *bool  `query:"pinned"`
		Page     int    `query:"page"`
		PageSize int    `query:"page_size"`
	}
)

func (m *Module) commentRoutes(r *api.Registry) {
	api.Get(r, "/api/articles/{id}/comments", api.Public, func(ctx *app.Ctx, in commentsQueryIn) (*ListCommentsResult, error) {
		return m.svc.ListComments(ctx, int64(in.ID), ListCommentsInput{SortBy: in.Sort, Page: in.Page, PageSize: in.PageSize})
	})
	api.Post(r, "/api/articles/{id}/comments", api.Member, func(ctx *app.Ctx, in createCommentIn) (commentOut, error) {
		c, err := m.svc.CreateComment(ctx, CreateCommentInput{ArticleID: int64(in.ID), ParentID: in.ParentID, Content: in.Content})
		return commentOut{Comment: c}, err
	}, api.Limit(api.RLCommentCreateMinute, api.RLCommentCreateDaily))
	api.Patch(r, "/api/comments/{id}", api.Member, func(ctx *app.Ctx, in editCommentIn) (commentOut, error) {
		c, err := m.svc.EditComment(ctx, int64(in.ID), in.EditCommentInput)
		return commentOut{Comment: c}, err
	}, api.Limit(api.RLCommentCreateMinute, api.RLCommentCreateDaily))
	api.Delete(r, "/api/comments/{id}", api.Member, func(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) {
		return api.OK(m.svc.DeleteComment(ctx, int64(in.ID)))
	}, api.NoLimit("删除评论无需限流"))
	api.Post(r, "/api/comments/{id}/like", api.Member, func(ctx *app.Ctx, in api.IDIn) (out likeOut, err error) {
		out.Liked, out.LikeCount, err = m.svc.ToggleLike(ctx, int64(in.ID))
		return
	}, api.Limit(api.RLCommentVote))
	api.Post(r, "/api/comments/{id}/hide", api.Cap(CapCommentsModerate), func(ctx *app.Ctx, in hideCommentIn) (api.ResultOut, error) {
		return api.OK(m.svc.SetHidden(ctx, int64(in.ID), in.Hidden))
	}, api.NoLimit("管理员隐藏评论无需限流"))
	api.Post(r, "/api/comments/{id}/pin", api.Cap(CapCommentsModerate), func(ctx *app.Ctx, in pinCommentIn) (api.ResultOut, error) {
		return api.OK(m.svc.SetPinned(ctx, in.ArticleID, int64(in.ID), in.Pinned))
	}, api.NoLimit("管理员置顶评论无需限流"))
	api.Get(r, "/api/admin/comments", api.Cap(CapCommentsModerate), func(ctx *app.Ctx, in adminCommentsIn) (api.PageOut[AdminCommentRow], error) {
		page, ps := max(in.Page, 1), api.If(in.PageSize < 1, 50, in.PageSize)
		items, total, err := m.svc.ListAdminComments(ctx, in.Q, in.Hidden, in.Pinned, page, ps)
		return api.PageOut[AdminCommentRow]{Items: items, Total: total, Page: page, PageSize: ps}, err
	}, api.Nav("review", "comments"))
}
