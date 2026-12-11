package content

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/comments"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/markdown"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
)

type (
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
		Total      int                     `json:"total"`
		Page       int                     `json:"page"`
		PageSize   int                     `json:"page_size"`
		Items      []*Article              `json:"items"`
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
		Expired                 bool       `json:"expired"`
		ApprovedSchedule        bool       `json:"approved_schedule"`
		LastPublishedAt         *time.Time `json:"last_published_at"`
		LatestRevisionCreatedAt *time.Time `json:"latest_revision_created_at"`
		ID                      int64      `json:"id"`
		Slug                    string     `json:"slug"`
		Title                   string     `json:"title"`
		DraftTitle              *string    `json:"draft_title"`
		Live                    bool       `json:"live"`
		HasUnpublishedChanges   bool       `json:"has_unpublished_changes"`
		UpdatedAt               time.Time  `json:"updated_at"`
		Version                 int64      `json:"version"`
	}
	PlainPageDetail struct {
		BodyHTML   string         `json:"body_html"`
		Page       PlainPageItem  `json:"page"`
		Draft      PlainPageDraft `json:"draft"`
		Version    int64          `json:"version"`
		PreviewURL *string        `json:"preview_url"`
		CanPublish bool           `json:"can_publish"`
	}
	PlainPagePatchOut struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		Values  PlainPageDraft      `json:"values"`
		SavedAt time.Time           `json:"saved_at"`
	}
	HomeDraft struct {
		ArticleIDs []int64 `json:"article_ids"`
	}
	NewsDraft struct {
		IntroMD string `json:"intro_md"`
	}
	HomeDraftOut struct {
		Live                  bool       `json:"live"`
		LastPublishedAt       *time.Time `json:"last_published_at"`
		ID                    int64      `json:"id"`
		Version               int64      `json:"version"`
		Draft                 HomeDraft  `json:"draft"`
		HasUnpublishedChanges bool       `json:"has_unpublished_changes"`
		PreviewURL            *string    `json:"preview_url"`
		CanPublish            bool       `json:"can_publish"`
	}
	NewsDraftOut struct {
		IntroMD               string     `json:"intro_md"`
		Live                  bool       `json:"live"`
		LastPublishedAt       *time.Time `json:"last_published_at"`
		ID                    int64      `json:"id"`
		Version               int64      `json:"version"`
		Draft                 NewsDraft  `json:"draft"`
		HasUnpublishedChanges bool       `json:"has_unpublished_changes"`
		PreviewURL            *string    `json:"preview_url"`
		CanPublish            bool       `json:"can_publish"`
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
	SiteDraftPatchIn struct {
		BaseVersion int64          `json:"base_version"`
		Changes     map[string]any `json:"changes"`
	}
	SiteDraftPublishIn struct {
		BaseVersion int64 `json:"base_version"`
	}
	SiteDraftPublishOut struct {
		Version         int64     `json:"version"`
		Live            bool      `json:"live"`
		LastPublishedAt time.Time `json:"last_published_at"`
	}
	contentPreview struct {
		OwnerID int64
		HTML    string
		Expires time.Time
	}
	contentPreviewCache struct {
		mu        sync.Mutex
		documents map[string]contentPreview
	}
)

func (m *Module) readArticleAdminStates(ctx *app.Ctx, articles []*Article) error {
	if len(articles) == 0 {
		return nil
	}
	byID := make(map[int64]*Article, len(articles))
	for _, a := range articles {
		byID[a.ID] = a
	}
	rows, err := m.svc.store.d.ReadPool().QueryContext(ctx.Context, `SELECT p.id,p.expired,
		EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL),
		latest.created_at,
		(SELECT schedule.approved_go_live_at FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL ORDER BY schedule.id DESC LIMIT 1),
		(SELECT COUNT(*) FROM broadcasts b WHERE b.kind='article' AND b.object_id=p.id AND b.waits_for_publish=0),
		EXISTS(SELECT 1 FROM broadcasts b WHERE b.kind='article' AND b.object_id=p.id AND b.waits_for_publish=1)
		FROM pages p LEFT JOIN page_revisions latest ON latest.id=p.latest_revision_id WHERE p.kind='article'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var exp, sched, ann, wait int
		var rev, plan sql.NullString
		if err := rows.Scan(&id, &exp, &sched, &rev, &plan, &ann, &wait); err != nil {
			return err
		}
		a := byID[id]
		if a == nil {
			continue
		}
		a.Expired, a.ApprovedSchedule, a.LatestRevisionCreatedAt = exp == 1, sched == 1, db.NullTime(rev)
		if !a.Live {
			if t := db.NullTime(plan); t != nil {
				a.GoLiveAt = t
			}
		}
		if m.svc.canEditAuthor(ctx.Viewer) {
			a.Announced = ann
			a.CanAnnounce = wait == 0 && (a.Live || (a.ApprovedSchedule && a.GoLiveAt != nil && a.GoLiveAt.After(ctx.Now())))
		}
	}
	return rows.Err()
}

func (m *Module) authorizedArticle(ctx *app.Ctx, id int64) (*Article, error) {
	a, err := getArticleByID(ctx.Context, m.svc.store.d.ReadPool(), id)
	if err != nil || a == nil || !m.svc.canEditArticle(ctx.Viewer, &a.Page) {
		if err == nil {
			err = api.NotFound("文章不存在")
		}
		return nil, err
	}
	return a, nil
}

func (m *Module) editorProjection(ctx *app.Ctx, article *Article) (AdminArticleDetailOut, error) {
	out := AdminArticleDetailOut{
		Article: article, Categories: []ArticleCategoryChoice{}, Authors: []ArticleAuthorChoice{},
		Tournaments: []ArticleTournamentChoice{}, Guide: m.svc.isPlainWriter(ctx.Viewer),
	}
	if ctx.Viewer == nil || ctx.Viewer.Disabled {
		return out, api.Unauthorized("要先登录")
	}
	if article != nil && !m.svc.canEditArticle(ctx.Viewer, &article.Page) {
		return out, api.NotFound("文章不存在")
	}
	pool := m.svc.store.d.ReadPool()
	edit := article != nil || ctx.Viewer.CanUse("article_submit")
	out.Capabilities = ArticleCapabilities{
		Edit: edit, Publish: edit, Delete: article != nil && edit, Unpublish: article != nil && article.Live && edit,
		Announce: ctx.Viewer.HasCap(CapArticlesEditAny), EditAuthor: m.svc.canEditAuthor(ctx.Viewer),
		EditSchedule: m.svc.canEditScheduleAndSlug(ctx.Viewer), EditComments: !m.svc.isPureSubmitter(ctx.Viewer),
	}
	if article != nil {
		if err := m.readArticleAdminStates(ctx, []*Article{article}); err != nil {
			return out, err
		}
		out.Version = article.Version
		draft := articleDraft(article)
		latest, err := getLatestRevision(ctx.Context, pool, article.ID)
		if err != nil {
			return out, err
		}
		if latest != nil {
			if draft, err = readArticleRevisionContent(latest.Content, draft); err != nil {
				return out, fmt.Errorf("读取文章草稿: %w", err)
			}
		}
		preview := fmt.Sprintf("/api/admin/articles/%d/preview", article.ID)
		out.Revision, out.PreviewURL, out.Announced, out.Capabilities.Announce = &draft, &preview, article.Announced, article.CanAnnounce
		if ctx.Viewer.HasCap("moderation.review") {
			out.Verdict, err = db.QueryOpt(ctx.Context, pool, func(r db.Scanner) (ArticleVerdict, error) {
				var v ArticleVerdict
				var checked sql.NullString
				err := r.Scan(&v.ID, &v.Risk, &v.Reason, &v.Quote, &checked)
				if checked.Valid {
					v.CheckedAt = &checked.String
				}
				return v, err
			}, `SELECT id,risk,reason,quote,checked_at FROM moderation_items WHERE target_type='article' AND target_id=? ORDER BY id DESC LIMIT 1`, article.ID)
			if err != nil {
				return out, err
			}
		}
	} else {
		author := ctx.Viewer.ID
		out.Revision = &ArticleRevisionContent{AuthorID: &author, CommentsEnabled: true}
	}
	categories, err := listCategories(ctx.Context, pool)
	if err != nil {
		return out, err
	}
	for _, cat := range categories {
		if strings.TrimSpace(cat.Name) != "" && (!m.svc.isPureSubmitter(ctx.Viewer) || cat.AllowSubmission) {
			out.Categories = append(out.Categories, ArticleCategoryChoice{ID: cat.ID, Name: cat.Name, AllowSubmission: cat.AllowSubmission})
		}
	}
	if out.Capabilities.EditAuthor {
		out.Authors, err = db.QueryAll(ctx.Context, pool, func(r db.Scanner) (ArticleAuthorChoice, error) {
			var c ArticleAuthorChoice
			var email string
			err := r.Scan(&c.ID, &c.Nickname, &email)
			c.Label = fmt.Sprintf("%s（#%d）", c.Nickname, c.ID)
			if ctx.Viewer.Superuser {
				c.Label = fmt.Sprintf("%s（%s）", c.Nickname, email)
			}
			return c, err
		}, "SELECT id,nickname,email FROM users WHERE is_active=1 ORDER BY nickname,id")
		if err != nil {
			return out, err
		}
	}
	out.Tournaments, err = db.QueryAll(ctx.Context, pool, func(r db.Scanner) (ArticleTournamentChoice, error) {
		var c ArticleTournamentChoice
		return c, r.Scan(&c.ID, &c.Title)
	}, "SELECT id,title FROM tournaments ORDER BY id DESC")
	return out, err
}

func (m *Module) listEditableArticles(ctx *app.Ctx, in AdminListArticlesIn) (AdminListArticlesOut, error) {
	out := AdminListArticlesOut{Items: []*Article{}}
	if ctx.Viewer == nil {
		return out, api.Unauthorized("要先登录")
	}
	where, args := "p.kind='article'", []any{}
	if !ctx.Viewer.HasCap(CapArticlesEditAny) || in.Mine {
		where, args = where+" AND p.owner_id=?", append(args, ctx.Viewer.ID)
	}
	if in.Category != "" {
		if id, err := strconv.ParseInt(in.Category, 10, 64); err == nil && id > 0 {
			where, args = where+" AND a.category_id=?", append(args, id)
		} else {
			where, args = where+" AND c.slug=?", append(args, in.Category)
		}
	}
	switch in.Status {
	case "draft":
		where += " AND p.live=0 AND p.expired=0 AND NOT EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL)"
	case "live":
		where += " AND p.live=1"
	case "changed":
		where += " AND p.live=1 AND p.has_unpublished_changes=1"
	case "scheduled":
		where += " AND p.live=0 AND EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL)"
	case "":
	default:
		return out, api.InvalidFields(map[string][]string{"status": {"状态无效"}})
	}
	pool := m.svc.store.d.ReadPool()
	all, err := db.QueryAll(ctx.Context, pool, scanArticle, `SELECT `+articleColumns+articleFromSQL+
		`LEFT JOIN page_revisions latest ON latest.id=p.latest_revision_id WHERE `+where+` ORDER BY COALESCE(latest.created_at,p.updated_at) DESC,p.id DESC`, args...)
	if err != nil {
		return out, err
	}
	if err := m.readArticleAdminStates(ctx, all); err != nil {
		return out, err
	}
	titles := map[int64]string{}
	if _, err := db.QueryAll(ctx.Context, pool, func(r db.Scanner) (int64, error) {
		var id int64
		var content string
		err := r.Scan(&id, &content)
		var draft ArticleRevisionContent
		if err == nil && json.Unmarshal([]byte(content), &draft) == nil {
			titles[id] = draft.Title
		}
		return id, err
	}, `SELECT p.id,r.content FROM pages p JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.kind='article'`); err != nil {
		return out, err
	}
	q := strings.ToLower(strings.TrimSpace(in.Q))
	var filtered []*Article
	for _, a := range all {
		title, ok := titles[a.ID]
		if ok {
			a.DraftTitle = &title
		}
		if q == "" || strings.Contains(strings.ToLower(title+" "+a.Title), q) {
			filtered = append(filtered, a)
		}
	}
	out.PageSize = in.PageSize
	if out.PageSize < 1 || out.PageSize > 100 {
		out.PageSize = 30
	}
	out.Total = len(filtered)
	last := max(1, (out.Total+out.PageSize-1)/out.PageSize)
	out.Page = min(max(in.Page, 1), last)
	if start := (out.Page - 1) * out.PageSize; start < len(filtered) {
		out.Items = filtered[start:min(len(filtered), start+out.PageSize)]
	}
	return out, nil
}

func revisionItem(a *Article, rev *PageRevision, name, title string) ArticleRevisionItem {
	return ArticleRevisionItem{
		ID: rev.ID, CreatedAt: rev.CreatedAt, UserID: rev.AuthorID, UserName: name, Title: title,
		Live: a.LiveRevisionID != nil && *a.LiveRevisionID == rev.ID, Latest: a.LatestRevisionID != nil && *a.LatestRevisionID == rev.ID,
		Scheduled: rev.ApprovedGoLiveAt != nil,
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
		rev := PageRevision{PageID: article.ID}
		var created, name string
		var approved sql.NullString
		if err := r.Scan(&rev.ID, &rev.AuthorID, &rev.Content, &created, &approved, &name); err != nil {
			return ArticleRevisionItem{}, err
		}
		rev.CreatedAt, rev.ApprovedGoLiveAt = db.MustTime(created), db.NullTime(approved)
		obj, err := revisionObject(rev.Content)
		if err != nil {
			return ArticleRevisionItem{}, fmt.Errorf("修订%d内容损坏: %w", rev.ID, err)
		}
		var title string
		if err := revisionText(obj, &title, "title"); err != nil {
			return ArticleRevisionItem{}, err
		}
		return revisionItem(article, &rev, name, title), nil
	}, `SELECT r.id,r.author_id,r.content,r.created_at,r.approved_go_live_at,COALESCE(u.nickname,'') FROM page_revisions r LEFT JOIN users u ON u.id=r.author_id WHERE r.page_id=? ORDER BY r.id DESC`, article.ID)
	return out, err
}

func (m *Module) articleRevision(ctx *app.Ctx, in ArticleRevisionIn) (ArticleRevisionOut, error) {
	var out ArticleRevisionOut
	article, err := m.authorizedArticle(ctx, int64(in.ID))
	if err != nil {
		return out, err
	}
	rev := PageRevision{PageID: article.ID}
	var created, name string
	var approved sql.NullString
	err = m.svc.store.d.ReadPool().QueryRowContext(ctx.Context, `SELECT r.id,r.author_id,r.content,r.created_at,r.approved_go_live_at,COALESCE(u.nickname,'') FROM page_revisions r LEFT JOIN users u ON u.id=r.author_id WHERE r.page_id=? AND r.id=?`, article.ID, int64(in.Revision)).
		Scan(&rev.ID, &rev.AuthorID, &rev.Content, &created, &approved, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return out, api.NotFound("修订不存在")
	}
	if err != nil {
		return out, err
	}
	rev.CreatedAt, rev.ApprovedGoLiveAt = db.MustTime(created), db.NullTime(approved)
	if out.Draft, err = readArticleRevisionContent(rev.Content, articleDraft(article)); err != nil {
		return out, fmt.Errorf("修订内容损坏: %w", err)
	}
	preview := fmt.Sprintf("/api/admin/articles/%d/preview?revision=%d", article.ID, rev.ID)
	out.Revision, out.Version, out.CanRestore, out.PreviewURL = revisionItem(article, &rev, name, out.Draft.Title), article.Version, true, &preview
	return out, nil
}

func (m *Module) restoreRevision(ctx *app.Ctx, id, revID api.ID, baseVersion int64) (int64, error) {
	detail, err := m.articleRevision(ctx, ArticleRevisionIn{ID: id, Revision: revID})
	if err != nil {
		return 0, err
	}
	pool := m.svc.store.d.ReadPool()
	article, err := m.authorizedArticle(ctx, int64(id))
	if err != nil {
		return 0, err
	}
	if article.Version != baseVersion {
		return 0, articleStale(ctx.Context, pool, article.ID)
	}
	current := articleDraft(article)
	if latest, err := getLatestRevision(ctx.Context, pool, article.ID); err != nil {
		return 0, err
	} else if latest != nil {
		if current, err = readArticleRevisionContent(latest.Content, current); err != nil {
			return 0, err
		}
	}
	if !m.svc.canEditAuthor(ctx.Viewer) {
		detail.Draft.AuthorID = current.AuthorID
	}
	if m.svc.isPureSubmitter(ctx.Viewer) {
		detail.Draft.CommentsEnabled = current.CommentsEnabled
	}
	if !m.svc.canEditScheduleAndSlug(ctx.Viewer) {
		detail.Draft.Slug, detail.Draft.SeoTitle, detail.Draft.SearchDescription = current.Slug, current.SeoTitle, current.SearchDescription
		detail.Draft.GoLiveAt, detail.Draft.ExpireAt = current.GoLiveAt, current.ExpireAt
	}
	raw, _ := json.Marshal(detail.Draft)
	var checks map[string]any
	_ = json.Unmarshal(raw, &checks)
	if !m.svc.canEditAuthor(ctx.Viewer) {
		delete(checks, "author_id")
	}
	if m.svc.isPureSubmitter(ctx.Viewer) {
		delete(checks, "comments_enabled")
	}
	if !m.svc.canEditScheduleAndSlug(ctx.Viewer) {
		for _, k := range []string{"slug", "seo_title", "search_description", "go_live_at", "expire_at"} {
			delete(checks, k)
		}
	}
	fields, err := m.svc.validateArticleChanges(ctx, checks, current.CoverImageID)
	if err != nil {
		return 0, err
	}
	if len(fields) > 0 {
		return 0, api.InvalidFields(fields)
	}
	return saveArticleDraftTx(ctx.Context, m.svc.store.d, int64(id), baseVersion, string(raw), ctx.Viewer.ID, 0, ctx.Now(), coverWriteCheck(ctx.Viewer, detail.Draft.CoverImageID, current.CoverImageID))
}

func readPlainRevisionContent(content string, fallback PlainPageDraft) (PlainPageDraft, error) {
	res := fallback
	obj, err := revisionObject(content)
	if err != nil {
		return res, err
	}
	for _, f := range []struct {
		t *string
		n []string
	}{{&res.Title, []string{"title"}}, {&res.BodyMD, []string{"body_md", "body"}}, {&res.SeoTitle, []string{"seo_title"}}, {&res.SearchDescription, []string{"search_description"}}} {
		if err := revisionText(obj, f.t, f.n...); err != nil {
			return res, err
		}
	}
	return res, nil
}

func readPlainPageRow(ctx context.Context, q db.DBTX, id int64) (PlainPageDetail, error) {
	out := PlainPageDetail{CanPublish: true}
	var live, unpub, exp, sched int
	var updated string
	var revision, published, revised sql.NullString
	err := q.QueryRowContext(ctx, `SELECT p.id,p.slug,p.title,p.live,p.has_unpublished_changes,p.updated_at,p.version,
		sp.body_md,p.seo_title,p.search_description,r.content,p.last_published_at,r.created_at,p.expired,
		EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL)
		FROM pages p JOIN site_pages sp ON sp.page_id=p.id LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.kind='site_page' AND p.id=?`, id).
		Scan(&out.Page.ID, &out.Page.Slug, &out.Page.Title, &live, &unpub, &updated, &out.Page.Version,
			&out.Draft.BodyMD, &out.Draft.SeoTitle, &out.Draft.SearchDescription, &revision, &published, &revised, &exp, &sched)
	if errors.Is(err, sql.ErrNoRows) {
		return out, api.NotFound("页面不存在")
	}
	if err != nil {
		return out, err
	}
	out.Page.Expired, out.Page.ApprovedSchedule, out.Page.Live, out.Page.HasUnpublishedChanges = exp == 1, sched == 1, live == 1, unpub == 1
	out.Page.UpdatedAt, out.Page.LastPublishedAt, out.Page.LatestRevisionCreatedAt = db.MustTime(updated), db.NullTime(published), db.NullTime(revised)
	out.Draft.Title, out.Version = out.Page.Title, out.Page.Version
	if revision.Valid {
		if out.Draft, err = readPlainRevisionContent(revision.String, out.Draft); err != nil {
			return out, fmt.Errorf("页面草稿内容损坏: %w", err)
		}
	}
	url := fmt.Sprintf("/api/admin/pages/%d/preview", id)
	out.Page.DraftTitle, out.PreviewURL = &out.Draft.Title, &url
	return out, nil
}

func (m *Module) patchPlainPage(ctx *app.Ctx, pageID, baseVersion int64, changes map[string]any) (PlainPagePatchOut, error) {
	out := PlainPagePatchOut{Saved: []string{}, Fields: map[string][]string{}, SavedAt: ctx.Now().UTC()}
	err := m.svc.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		cur, err := readPlainPageRow(c, tx, pageID)
		if err != nil {
			return err
		}
		out.Values, out.Version = cur.Draft, cur.Version
		if cur.Version != baseVersion {
			return api.Stale(map[string]any{"version": cur.Version, "values": cur.Draft})
		}
		for k, v := range changes {
			text, ok := v.(string)
			msg := ""
			if !ok {
				msg = "格式无效"
			} else {
				switch k {
				case "title", "seo_title":
					if utf8.RuneCountInString(text) > 255 {
						msg = "不超过255字"
					}
				case "search_description":
					if utf8.RuneCountInString(text) > 1000 {
						msg = "不超过1000字"
					}
				case "body_md":
					if len(text) > 1024*1024 {
						msg = "正文不超过1 MB"
					}
				default:
					msg = "这个字段不能修改"
				}
			}
			if msg != "" {
				out.Fields[k] = []string{msg}
				continue
			}
			switch k {
			case "title":
				out.Values.Title = text
			case "body_md":
				out.Values.BodyMD = text
			case "seo_title":
				out.Values.SeoTitle = text
			case "search_description":
				out.Values.SearchDescription = text
			}
			out.Saved = append(out.Saved, k)
		}
		if len(out.Saved) == 0 {
			return nil
		}
		raw, _ := json.Marshal(out.Values)
		var latest, live *int64
		if err := tx.QueryRowContext(c, "SELECT latest_revision_id,live_revision_id FROM pages WHERE id=?", pageID).Scan(&latest, &live); err != nil {
			return err
		}
		var revID int64
		if latest != nil {
			var author *int64
			var created string
			var sched sql.NullString
			if err := tx.QueryRowContext(c, "SELECT author_id,created_at,approved_go_live_at FROM page_revisions WHERE id=? AND page_id=?", *latest, pageID).Scan(&author, &created, &sched); err != nil {
				return err
			}
			if at, err := db.ParseUTC(created); err == nil && author != nil && *author == ctx.Viewer.ID && (live == nil || *live != *latest) && !sched.Valid && ctx.Now().Sub(at) >= 0 && ctx.Now().Sub(at) < 30*time.Minute {
				revID = *latest
			}
		}
		stamp := out.SavedAt.Format(time.RFC3339Nano)
		if revID != 0 {
			if _, err := tx.ExecContext(c, "UPDATE page_revisions SET content=?,created_at=? WHERE id=? AND page_id=?", string(raw), stamp, revID, pageID); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(c, "INSERT INTO page_revisions(page_id,author_id,content,created_at) VALUES(?,?,?,?)", pageID, ctx.Viewer.ID, string(raw), stamp)
			if err != nil {
				return err
			}
			if revID, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(c, "UPDATE pages SET version=version+1,latest_revision_id=?,has_unpublished_changes=1,updated_at=? WHERE id=? AND version=?", revID, stamp, pageID, baseVersion); err != nil {
			return err
		}
		out.Version++
		return audit.Record(c, tx, ctx.Viewer.ID, "page.save_draft", "page", pageID, map[string]any{"saved": out.Saved}, out.SavedAt)
	})
	return out, err
}

func (m *Module) publishPlainPage(ctx *app.Ctx, pageID, baseVersion int64) (PlainPageItem, int64, error) {
	var page PlainPageItem
	var ver int64
	err := m.svc.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		cur, err := readPlainPageRow(c, tx, pageID)
		if err != nil {
			return err
		}
		if cur.Version != baseVersion {
			return api.Stale(map[string]any{"version": cur.Version, "values": cur.Draft})
		}
		if strings.TrimSpace(cur.Draft.Title) == "" {
			return api.InvalidFields(map[string][]string{"title": {"标题不能为空"}})
		}
		rendered, _, err := markdown.Render(cur.Draft.BodyMD, m.svc.siteURL, nil)
		if err != nil {
			return err
		}
		now := ctx.Now().UTC().Format(time.RFC3339Nano)
		st := tx.Step(c)
		st.Exec("UPDATE site_pages SET body_md=?,body_html=?,body_plain=? WHERE page_id=?", cur.Draft.BodyMD, rendered, markdown.PlainHTML(rendered), pageID)
		st.Exec(`UPDATE pages SET title=?,seo_title=?,search_description=?,live=1,expired=0,has_unpublished_changes=0,
			live_revision_id=latest_revision_id,version=version+1,last_published_at=?,first_published_at=COALESCE(first_published_at,?),updated_at=? WHERE id=? AND version=?`,
			cur.Draft.Title, cur.Draft.SeoTitle, cur.Draft.SearchDescription, now, now, now, pageID, baseVersion)
		st.Exec("UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=?", pageID)
		if st.Err != nil {
			return st.Err
		}
		ver, page = cur.Version+1, cur.Page
		stamp := ctx.Now().UTC()
		page.Version, page.Title, page.Live, page.Expired, page.ApprovedSchedule = ver, cur.Draft.Title, true, false, false
		page.LastPublishedAt, page.HasUnpublishedChanges, page.UpdatedAt = &stamp, false, stamp
		return audit.Record(c, tx, ctx.Viewer.ID, "page.publish", "page", pageID, nil, ctx.Now())
	})
	return page, ver, err
}

func readScope(ctx context.Context, q db.DBTX, scope string) (int64, string, string, error) {
	var ver int64
	var content, live string
	err := q.QueryRowContext(ctx, "SELECT version,content,live_content FROM content_editor_drafts WHERE scope=?", scope).Scan(&ver, &content, &live)
	if !errors.Is(err, sql.ErrNoRows) {
		return ver, content, live, err
	}
	if scope == "home_pins" {
		ids, err := db.QueryAll(ctx, q, func(r db.Scanner) (int64, error) {
			var id int64
			return id, r.Scan(&id)
		}, "SELECT article_page_id FROM home_pins ORDER BY sort_order,article_page_id")
		if err != nil {
			return 0, "", "", err
		}
		raw, _ := json.Marshal(HomeDraft{ArticleIDs: ids})
		return 0, string(raw), string(raw), nil
	}
	var intro string
	if err := q.QueryRowContext(ctx, "SELECT n.intro FROM news_index n JOIN pages p ON p.id=n.page_id WHERE p.slug='news' AND p.kind='news_index' LIMIT 1").Scan(&intro); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "", "", api.NotFound("资讯栏目不存在")
		}
		return 0, "", "", err
	}
	liveRaw, _ := json.Marshal(NewsDraft{IntroMD: intro})
	draft := NewsDraft{IntroMD: intro}
	var rev sql.NullString
	_ = q.QueryRowContext(ctx, `SELECT r.content FROM pages p LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.kind='news_index' AND p.slug='news' AND p.has_unpublished_changes=1 LIMIT 1`).Scan(&rev)
	if rev.Valid {
		obj, err := revisionObject(rev.String)
		if err != nil {
			return 0, "", "", err
		}
		if err := revisionText(obj, &draft.IntroMD, "intro_md", "intro"); err != nil {
			return 0, "", "", err
		}
	}
	raw, _ := json.Marshal(draft)
	return 0, string(raw), string(liveRaw), nil
}

func writeScope(ctx context.Context, tx *db.Tx, scope string, version int64, content, live string, actor int64, now time.Time) error {
	stamp := now.UTC().Format(time.RFC3339Nano)
	if version == 0 {
		_, err := tx.ExecContext(ctx, "INSERT INTO content_editor_drafts(scope,version,content,live_content,updated_at,author_id) VALUES(?,1,?,?,?,?)", scope, content, live, stamp, actor)
		return err
	}
	res, err := tx.ExecContext(ctx, "UPDATE content_editor_drafts SET version=version+1,content=?,live_content=?,updated_at=?,author_id=? WHERE scope=? AND version=?", content, live, stamp, actor, scope, version)
	if err == nil {
		if n, _ := res.RowsAffected(); n != 1 {
			return api.NewErr(409, "stale", "内容刚被修改，请重新加载")
		}
	}
	return err
}

func equivalentScopeDraft(left, right string) bool {
	var a, b any
	return json.Unmarshal([]byte(left), &a) == nil && json.Unmarshal([]byte(right), &b) == nil && reflect.DeepEqual(a, b)
}

func (m *Module) readHomeDraft(ctx *app.Ctx, _ struct{}) (HomeDraftOut, error) {
	pool := m.svc.store.d.ReadPool()
	out := HomeDraftOut{CanPublish: true, Draft: HomeDraft{ArticleIDs: []int64{}}}
	ver, content, live, err := readScope(ctx.Context, pool, "home_pins")
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal([]byte(content), &out.Draft); err != nil {
		return out, err
	}
	out.Version, out.HasUnpublishedChanges = ver, !equivalentScopeDraft(content, live)
	var liveInt, unpub int
	var pub sql.NullString
	err = pool.QueryRowContext(ctx.Context, "SELECT id,live,has_unpublished_changes,last_published_at FROM content_home_state ORDER BY id LIMIT 1").Scan(&out.ID, &liveInt, &unpub, &pub)
	if errors.Is(err, sql.ErrNoRows) {
		out.Live = true
	} else if err != nil {
		return out, err
	} else {
		out.Live, out.HasUnpublishedChanges, out.LastPublishedAt = liveInt == 1, out.HasUnpublishedChanges || unpub == 1, db.NullTime(pub)
	}
	url := "/api/admin/home-pins/preview"
	out.PreviewURL = &url
	return out, nil
}

func (m *Module) readNewsDraft(ctx *app.Ctx, _ struct{}) (NewsDraftOut, error) {
	pool := m.svc.store.d.ReadPool()
	out := NewsDraftOut{CanPublish: true}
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
	if err := pool.QueryRowContext(ctx.Context, "SELECT id,live,last_published_at FROM pages WHERE kind='news_index' AND slug='news' LIMIT 1").Scan(&out.ID, &active, &stamp); err != nil {
		return out, err
	}
	url := "/api/admin/news-intro/preview"
	out.Live, out.LastPublishedAt, out.PreviewURL = active == 1, db.NullTime(stamp), &url
	return out, nil
}

func (m *Module) patchHomeDraft(ctx *app.Ctx, in SiteDraftPatchIn) (struct {
	Version int64               `json:"version"`
	Saved   []string            `json:"saved"`
	Fields  map[string][]string `json:"fields,omitempty"`
	Values  HomeDraft           `json:"values"`
	SavedAt time.Time           `json:"saved_at"`
}, error) {
	out := struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		Values  HomeDraft           `json:"values"`
		SavedAt time.Time           `json:"saved_at"`
	}{Saved: []string{}, Fields: map[string][]string{}, SavedAt: ctx.Now().UTC()}
	err := m.svc.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		ver, content, live, err := readScope(c, tx, "home_pins")
		if err != nil || json.Unmarshal([]byte(content), &out.Values) != nil {
			return err
		}
		out.Version = ver
		if ver != in.BaseVersion {
			return api.Stale(map[string]any{"version": ver, "values": out.Values})
		}
		for k, v := range in.Changes {
			if k != "article_ids" {
				out.Fields[k] = []string{"这个字段不能修改"}
				continue
			}
			arr, ok := v.([]any)
			if !ok || len(arr) > 3 {
				out.Fields[k] = []string{"最多3篇，不能重复选择"}
				continue
			}
			ids, seen, bad := []int64{}, map[int64]bool{}, false
			for _, raw := range arr {
				id, ok := toInt64(raw)
				if !ok || id <= 0 || seen[id] {
					bad = true
					break
				}
				seen[id], ids = true, append(ids, id)
			}
			if bad {
				out.Fields[k] = []string{"最多3篇，不能重复选择"}
				continue
			}
			valid := true
			for _, id := range ids {
				var exists int
				if err := tx.QueryRowContext(c, "SELECT COUNT(*) FROM pages WHERE id=? AND kind='article' AND live=1", id).Scan(&exists); err != nil {
					return err
				}
				if exists == 0 {
					present := false
					for _, old := range out.Values.ArticleIDs {
						present = present || old == id
					}
					if !present {
						valid = false
						break
					}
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
		raw, _ := json.Marshal(out.Values)
		if err := writeScope(c, tx, "home_pins", ver, string(raw), live, ctx.Viewer.ID, ctx.Now()); err != nil {
			return err
		}
		out.Version++
		_, err = tx.ExecContext(c, "UPDATE content_home_state SET has_unpublished_changes=1")
		if err != nil {
			return err
		}
		return audit.Record(c, tx, ctx.Viewer.ID, "home.save_draft", "home", 0, nil, ctx.Now())
	})
	return out, err
}

func (m *Module) patchNewsDraft(ctx *app.Ctx, in SiteDraftPatchIn) (struct {
	Version int64               `json:"version"`
	Saved   []string            `json:"saved"`
	Fields  map[string][]string `json:"fields,omitempty"`
	Values  NewsDraft           `json:"values"`
	SavedAt time.Time           `json:"saved_at"`
}, error) {
	out := struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		Values  NewsDraft           `json:"values"`
		SavedAt time.Time           `json:"saved_at"`
	}{Saved: []string{}, Fields: map[string][]string{}, SavedAt: ctx.Now().UTC()}
	err := m.svc.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		ver, content, live, err := readScope(c, tx, "news_intro")
		if err != nil || json.Unmarshal([]byte(content), &out.Values) != nil {
			return err
		}
		out.Version = ver
		if ver != in.BaseVersion {
			return api.Stale(map[string]any{"version": ver, "values": out.Values})
		}
		for k, v := range in.Changes {
			text, ok := v.(string)
			if k != "intro_md" {
				out.Fields[k] = []string{"这个字段不能修改"}
			} else if !ok || len(text) > 1024*1024 {
				out.Fields[k] = []string{"介绍格式无效或超过1 MB"}
			} else {
				out.Values.IntroMD, out.Saved = text, append(out.Saved, k)
			}
		}
		if len(out.Saved) == 0 {
			return nil
		}
		raw, _ := json.Marshal(out.Values)
		if err := writeScope(c, tx, "news_intro", ver, string(raw), live, ctx.Viewer.ID, ctx.Now()); err != nil {
			return err
		}
		out.Version++
		return audit.Record(c, tx, ctx.Viewer.ID, "news.save_draft", "news", 0, nil, ctx.Now())
	})
	return out, err
}

func (m *Module) publishHomeDraft(ctx *app.Ctx, in SiteDraftPublishIn) (SiteDraftPublishOut, error) {
	var out SiteDraftPublishOut
	err := m.svc.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		ver, content, _, err := readScope(c, tx, "home_pins")
		if err != nil {
			return err
		}
		var draft HomeDraft
		if err := json.Unmarshal([]byte(content), &draft); err != nil {
			return err
		}
		if ver != in.BaseVersion {
			return api.Stale(map[string]any{"version": ver, "values": draft})
		}
		if len(draft.ArticleIDs) > 3 {
			return api.InvalidFields(map[string][]string{"article_ids": {"最多3篇文章"}})
		}
		if _, err := tx.ExecContext(c, "DELETE FROM home_pins"); err != nil {
			return err
		}
		for i, id := range draft.ArticleIDs {
			var exists int
			if err := tx.QueryRowContext(c, "SELECT COUNT(*) FROM pages WHERE id=? AND kind='article'", id).Scan(&exists); err != nil {
				return err
			}
			if exists != 1 {
				return api.InvalidFields(map[string][]string{"article_ids": {"有文章已经删除，请移除后再发布"}})
			}
			if _, err := tx.ExecContext(c, "INSERT INTO home_pins(article_page_id,sort_order) VALUES(?,?)", id, i); err != nil {
				return err
			}
		}
		if err := writeScope(c, tx, "home_pins", ver, content, content, ctx.Viewer.ID, ctx.Now()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(c, "UPDATE content_home_state SET live=1,has_unpublished_changes=0,last_published_at=?", db.FormatUTC(ctx.Now())); err != nil {
			return err
		}
		out = SiteDraftPublishOut{Version: ver + 1, Live: true, LastPublishedAt: ctx.Now().UTC()}
		return audit.Record(c, tx, ctx.Viewer.ID, "home.publish", "home", 0, nil, ctx.Now())
	})
	return out, err
}

func (m *Module) publishNewsDraft(ctx *app.Ctx, in SiteDraftPublishIn) (SiteDraftPublishOut, error) {
	var out SiteDraftPublishOut
	err := m.svc.store.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		ver, content, _, err := readScope(c, tx, "news_intro")
		if err != nil {
			return err
		}
		var draft NewsDraft
		if err := json.Unmarshal([]byte(content), &draft); err != nil {
			return err
		}
		if ver != in.BaseVersion {
			return api.Stale(map[string]any{"version": ver, "values": draft})
		}
		if _, _, err := markdown.Render(draft.IntroMD, m.svc.siteURL, nil); err != nil {
			return err
		}
		var pageID int64
		if err := tx.QueryRowContext(c, "SELECT id FROM pages WHERE kind='news_index' AND slug='news' LIMIT 1").Scan(&pageID); err != nil {
			return err
		}
		stamp := ctx.Now().UTC().Format(time.RFC3339Nano)
		st := tx.Step(c)
		st.Exec("UPDATE news_index SET intro=? WHERE page_id=?", draft.IntroMD, pageID)
		st.Exec("UPDATE pages SET live=1,version=version+1,has_unpublished_changes=0,first_published_at=COALESCE(first_published_at,?),last_published_at=?,updated_at=? WHERE id=?", stamp, stamp, stamp, pageID)
		if st.Err != nil {
			return st.Err
		}
		if err := writeScope(c, tx, "news_intro", ver, content, content, ctx.Viewer.ID, ctx.Now()); err != nil {
			return err
		}
		out = SiteDraftPublishOut{Version: ver + 1, Live: true, LastPublishedAt: ctx.Now().UTC()}
		return audit.Record(c, tx, ctx.Viewer.ID, "news.publish", "page", pageID, nil, ctx.Now())
	})
	return out, err
}

func (m *Module) listSiteParts(ctx *app.Ctx, _ struct{}) (SitePartsOut, error) {
	pool := m.svc.store.d.ReadPool()
	out := SitePartsOut{Items: []PlainPageItem{}, Pinned: []PinnedArticleItem{}}
	var err error
	out.Items, err = db.QueryAll(ctx.Context, pool, func(r db.Scanner) (PlainPageItem, error) {
		var item PlainPageItem
		var live, unpub, exp, sched int
		var updated string
		var rev, pub, revised sql.NullString
		if err := r.Scan(&item.ID, &item.Slug, &item.Title, &live, &unpub, &updated, &item.Version, &rev, &pub, &revised, &exp, &sched); err != nil {
			return item, err
		}
		if rev.Valid {
			draft, err := readPlainRevisionContent(rev.String, PlainPageDraft{Title: item.Title})
			if err != nil {
				return item, fmt.Errorf("页面草稿内容损坏: %w", err)
			}
			item.DraftTitle = &draft.Title
		}
		item.LastPublishedAt, item.LatestRevisionCreatedAt = db.NullTime(pub), db.NullTime(revised)
		item.Expired, item.ApprovedSchedule, item.Live, item.HasUnpublishedChanges, item.UpdatedAt = exp == 1, sched == 1, live == 1, unpub == 1, db.MustTime(updated)
		return item, nil
	}, `SELECT p.id,p.slug,p.title,p.live,p.has_unpublished_changes,p.updated_at,p.version,r.content,p.last_published_at,r.created_at,p.expired,
		EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL)
		FROM pages p LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.kind='site_page'
		ORDER BY CASE p.slug WHEN 'about' THEN 0 WHEN 'terms' THEN 1 WHEN 'privacy' THEN 2 ELSE 99 END,p.id`)
	if err != nil {
		return out, err
	}
	if out.Home, err = m.readHomeDraft(ctx, struct{}{}); err != nil {
		return out, err
	}
	if out.News, err = m.readNewsDraft(ctx, struct{}{}); err != nil {
		return out, err
	}
	out.Pinned, err = db.QueryAll(ctx.Context, pool, func(r db.Scanner) (PinnedArticleItem, error) {
		var item PinnedArticleItem
		var live int
		err := r.Scan(&item.ID, &item.Title, &live)
		item.Live = live == 1
		return item, err
	}, `SELECT p.id,p.title,p.live FROM home_pins hp JOIN pages p ON p.id=hp.article_page_id WHERE p.kind='article' ORDER BY hp.sort_order ASC,hp.article_page_id ASC`)
	return out, err
}

func (m *Module) SetPreviewResolver(resolve api.ViewerResolver) { m.previewResolver = resolve }
func (m *Module) SetPreviewStylesheet(path string) {
	if strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") && !strings.ContainsAny(path, "\\\r\n") {
		m.previewStylesheet = path
	}
}

func (m *Module) previewDocument(title, body string) string {
	css := ""
	if m.previewStylesheet != "" {
		css = `<link rel="stylesheet" href="` + html.EscapeString(m.previewStylesheet) + `">`
	}
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` +
		html.EscapeString(title) + ` · 草稿预览</title>` + css + `</head><body><main id="main" class="c-reading"><article class="c-article"><header class="c-article__head"><h1 class="c-article__title">` +
		html.EscapeString(title) + `</h1></header><div class="c-prose">` + body + `</div></article></main></body></html>`
}

func (m *Module) previewViewer(w http.ResponseWriter, r *http.Request, capReq app.Cap) *app.Viewer {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, private")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self' data:; font-src 'self'; frame-src https://player.bilibili.com; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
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
		return "", api.InvalidFields(map[string][]string{"body_md": {"正文不超过1 MB"}})
	}
	rendered, _, err := markdown.Render(bodyMD, m.svc.siteURL, nil)
	if err != nil {
		return "", err
	}
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	key := hex.EncodeToString(token)
	m.previews.mu.Lock()
	defer m.previews.mu.Unlock()
	if m.previews.documents == nil {
		m.previews.documents = map[string]contentPreview{}
	}
	now := ctx.Now()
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
	if len(key) != 64 {
		http.NotFound(w, r)
		return
	}
	if _, err := hex.DecodeString(key); err != nil {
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

func (m *Module) servePlainPagePreview(w http.ResponseWriter, r *http.Request) {
	if m.previewViewer(w, r, CapSitePagesManage) == nil {
		return
	}
	id, ok := api.ParseID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	res, err := readPlainPageRow(r.Context(), m.svc.store.d.ReadPool(), int64(id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rendered, _, err := markdown.Render(res.Draft.BodyMD, m.svc.siteURL, nil)
	if err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	_, _ = fmt.Fprint(w, m.previewDocument(res.Draft.Title, rendered))
}

func (m *Module) serveHomePreview(w http.ResponseWriter, r *http.Request) {
	v := m.previewViewer(w, r, CapSitePagesManage)
	if v == nil {
		return
	}
	draft, err := m.readHomeDraft(&app.Ctx{Context: r.Context(), Viewer: v}, struct{}{})
	if err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	var body strings.Builder
	body.WriteString("<ol>")
	for _, id := range draft.Draft.ArticleIDs {
		a, err := getArticleByID(r.Context(), m.svc.store.d.ReadPool(), id)
		if err != nil {
			http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
			return
		}
		if a != nil && a.Live && a.Public {
			body.WriteString("<li><h2>" + html.EscapeString(a.Title) + "</h2><p>" + html.EscapeString(a.Summary) + "</p></li>")
		}
	}
	body.WriteString("</ol>")
	_, _ = fmt.Fprint(w, m.previewDocument("首页置顶", body.String()))
}

func (m *Module) serveNewsPreview(w http.ResponseWriter, r *http.Request) {
	v := m.previewViewer(w, r, CapSitePagesManage)
	if v == nil {
		return
	}
	draft, err := m.readNewsDraft(&app.Ctx{Context: r.Context(), Viewer: v}, struct{}{})
	if err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	body, _, err := markdown.Render(draft.Draft.IntroMD, m.svc.siteURL, nil)
	if err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	_, _ = fmt.Fprint(w, m.previewDocument("资讯栏目的介绍", body))
}

func (m *Module) articlePreviewPage(ctx *app.Ctx, id api.ID, sort string, commPage int) (NewsDetailOut, error) {
	article, err := m.authorizedArticle(ctx, int64(id))
	if err != nil {
		return NewsDetailOut{}, err
	}
	pool := m.svc.store.d.ReadPool()
	draft := articleDraft(article)
	if latest, err := getLatestRevision(ctx.Context, pool, article.ID); err != nil {
		return NewsDetailOut{}, err
	} else if latest != nil {
		if draft, err = readArticleRevisionContent(latest.Content, draft); err != nil {
			return NewsDetailOut{}, err
		}
	}
	preview := *article
	preview.Title, preview.Slug, preview.Summary, preview.BodyMD = draft.Title, draft.Slug, draft.Summary, draft.BodyMD
	preview.CategoryID, preview.CoverImageID, preview.AuthorID, preview.RelatedTournamentID = draft.CategoryID, draft.CoverImageID, draft.AuthorID, draft.RelatedTournamentID
	preview.CommentsEnabled, preview.SeoTitle, preview.SearchDescription, preview.CategoryName = draft.CommentsEnabled, draft.SeoTitle, draft.SearchDescription, ""
	rendered, stats, err := markdown.Render(draft.BodyMD, m.svc.siteURL, nil)
	if err != nil {
		return NewsDetailOut{}, err
	}
	preview.BodyHTML, _ = markdown.AnchorHeadings(rendered)
	preview.BodyPlain = markdown.PlainHTML(rendered)
	preview.CharCount = markdown.WordCount(preview.BodyPlain)
	preview.ReadingTime = markdown.ReadingMinutes(preview.CharCount, stats.Images, stats.Videos)
	if draft.CategoryID != nil {
		if cat, err := getCategoryByID(ctx.Context, pool, *draft.CategoryID); err != nil {
			return NewsDetailOut{}, err
		} else if cat != nil {
			preview.CategoryName = cat.Name
		}
	}
	out, err := m.svc.articleProjection(ctx, &preview)
	if err != nil {
		return out, err
	}
	out.Thread = &comments.ListCommentsResult{Page: 1, PageSize: 20, Comments: []*comments.Comment{}}
	if article.Live && article.Public && m.comments != nil {
		out.Thread, err = m.comments.ListComments(ctx, article.ID, comments.ListCommentsInput{SortBy: sort, Page: commPage, PageSize: 20})
	}
	return out, err
}

var articlePreviewTmpl = template.Must(template.New("article-preview").Parse(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>{{.Title}} · 草稿预览</title>{{if .Description}}<meta name="description" content="{{.Description}}">{{end}}{{if .Stylesheet}}<link rel="stylesheet" href="{{.Stylesheet}}">{{end}}</head><body><main id="main" class="flex-1"><header class="c-cover">{{if .CoverURL}}<img src="{{.CoverURL}}" alt="" width="2400" height="1200">{{end}}<div class="c-cover__body"><nav class="c-crumbs" aria-label="位置"><a href="/">首页</a><span class="c-crumbs__sep">/</span><a href="/news/">资讯</a><span class="c-crumbs__sep">/</span><a href="{{.CategoryURL}}">{{.Category}}</a></nav><p><a href="{{.CategoryURL}}" class="c-tag c-tag--accent">{{.Category}}</a></p><h1 class="c-cover__title">{{.Title}}</h1>{{if .Summary}}<p class="c-cover__summary">{{.Summary}}</p>{{end}}<ul class="c-cover__facts c-article__meta" aria-label="文章信息">{{if .Author}}<li><span class="c-article__author">{{.Author.Nickname}}</span></li>{{end}}{{if .Published}}<li><time class="font-numeric" datetime="{{.PublishedISO}}">{{.Published}}</time></li>{{end}}<li>约 <span class="font-numeric">{{.ReadingTime}}</span> 分钟</li><li><span class="font-numeric">{{.CharCount}}</span> 字</li></ul></div></header><div class="c-reading{{if .Headings}} c-reading--toc{{end}}">{{if .Headings}}<details class="c-toc c-toc--fold"><summary>目录</summary><ol class="c-toc__list">{{range .Headings}}<li class="c-toc__item c-toc__item--h{{.Level}}"><a href="#{{.ID}}">{{.Text}}</a></li>{{end}}</ol></details><nav class="c-toc c-toc--side" aria-label="目录"><p class="c-toc__head">目录</p><ol class="c-toc__list">{{range .Headings}}<li class="c-toc__item c-toc__item--h{{.Level}}"><a href="#{{.ID}}">{{.Text}}</a></li>{{end}}</ol></nav>{{end}}<article class="c-article"><div class="c-prose">{{.Body}}</div>{{if .Author}}<aside class="c-author" aria-label="作者">{{if .AuthorAvatarURL}}<img src="{{.AuthorAvatarURL}}" alt="" width="88" height="88" loading="lazy">{{end}}<div class="min-w-0"><p class="c-author__name"><a href="/members/{{.Author.UserID}}/">{{.Author.Nickname}}</a></p>{{if .Author.Motto}}<p class="c-author__motto">“{{.Author.Motto}}”</p>{{end}}<p class="c-author__meta">在本站发表了 <span class="font-numeric">{{.AuthorCount}}</span> 篇文章</p></div></aside>{{end}}</article></div></main></body></html>`))

func (m *Module) serveArticlePreview(w http.ResponseWriter, r *http.Request) {
	v := m.previewViewer(w, r, "")
	if v == nil {
		return
	}
	id, ok := api.ParseID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	ctx := &app.Ctx{Context: r.Context(), Viewer: v}
	article, err := m.authorizedArticle(ctx, int64(id))
	if err != nil || article == nil {
		http.NotFound(w, r)
		return
	}
	pool := m.svc.store.d.ReadPool()
	draft := articleDraft(article)
	if val := r.URL.Query().Get("revision"); val != "" {
		rev, err := strconv.ParseInt(val, 10, 64)
		if err != nil || rev <= 0 {
			http.NotFound(w, r)
			return
		}
		res, err := m.articleRevision(ctx, ArticleRevisionIn{ID: id, Revision: api.ID(rev)})
		if err != nil {
			http.NotFound(w, r)
			return
		}
		draft = res.Draft
	} else if latest, err := getLatestRevision(r.Context(), pool, int64(id)); err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	} else if latest != nil {
		if draft, err = readArticleRevisionContent(latest.Content, draft); err != nil {
			http.Error(w, "草稿内容损坏", http.StatusInternalServerError)
			return
		}
	}
	rendered, stats, err := markdown.Render(draft.BodyMD, m.svc.siteURL, nil)
	if err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	type hItem struct {
		ID, Text string
		Level    int
	}
	anchored, headings := markdown.AnchorHeadings(rendered)
	var hList []hItem
	if len(headings) >= 3 {
		rendered = anchored
		for _, h := range headings {
			hList = append(hList, hItem{ID: h.Anchor, Text: h.Text, Level: h.Level})
		}
	}
	title, desc, catName, catURL, coverURL, avatarURL, pubStr, pubISO := draft.Title, draft.SearchDescription, "未选分类", "/news/", "", "", "", ""
	if strings.TrimSpace(title) == "" {
		title = "（无标题）"
	}
	if desc == "" {
		desc = draft.Summary
	}
	if draft.CategoryID != nil {
		if cat, err := getCategoryByID(r.Context(), pool, *draft.CategoryID); err != nil {
			http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
			return
		} else if cat != nil {
			catName = cat.Name
			if cat.Slug != "" {
				catURL = "/news/?category=" + url.QueryEscape(cat.Slug)
			}
		}
	}
	cover := draft.CoverImageID
	if cover == nil {
		covers, err := media.LoadPool(r.Context(), pool, "default_cover")
		if err != nil {
			http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
			return
		}
		cover = media.PickCover(covers, article.ID, 0)
	}
	if cover != nil {
		coverURL = fmt.Sprintf("/media/r/%d/fill-2400x1200.webp", *cover)
	}
	author, err := loadArticleAuthor(r.Context(), pool, draft.AuthorID)
	if err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	var authorCnt int
	if author != nil {
		_ = pool.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.live=1 AND p.is_public=1 AND a.author_id=?`, author.UserID).Scan(&authorCnt)
		if author.IsActive && author.AvatarImageID != nil {
			avatarURL = fmt.Sprintf("/media/r/%d/fill-88x88.webp", *author.AvatarImageID)
		}
	}
	if article.FirstPublishedAt != nil {
		pubStr = article.FirstPublishedAt.In(shanghai).Format("2006.01.02")
		pubISO = article.FirstPublishedAt.In(shanghai).Format(time.RFC3339)
	}
	words := markdown.WordCount(markdown.PlainHTML(rendered))
	var buf bytes.Buffer
	if err := articlePreviewTmpl.Execute(&buf, map[string]any{
		"Title": title, "Description": desc, "Stylesheet": m.previewStylesheet, "Body": template.HTML(rendered),
		"Summary": draft.Summary, "Category": catName, "CategoryURL": catURL, "CoverURL": coverURL,
		"Author": author, "AuthorCount": authorCnt, "AuthorAvatarURL": avatarURL, "Published": pubStr, "PublishedISO": pubISO,
		"ReadingTime": markdown.ReadingMinutes(words, stats.Images, stats.Videos), "CharCount": words, "Headings": hList,
	}); err != nil {
		http.Error(w, "预览暂时不可用", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(buf.Bytes())
}
