package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/notify"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
)

type (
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
	SaveDraftInput struct {
		BaseVersion int64          `json:"base_version"`
		Changes     map[string]any `json:"changes"`
	}
	SaveDraftResult struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		Values  map[string]any      `json:"values,omitempty"`
		SavedAt time.Time           `json:"saved_at"`
	}
	PublishInput struct {
		BaseVersion int64 `json:"base_version"`
	}
)

var articleFields = map[string]bool{
	"title": true, "summary": true, "body_md": true, "category_id": true, "cover_image_id": true,
	"author_id": true, "comments_enabled": true, "related_tournament_id": true, "slug": true,
	"seo_title": true, "search_description": true, "go_live_at": true, "expire_at": true,
}

func (s *Service) validateArticleChanges(ctx *app.Ctx, changes map[string]any, currentCover *int64) (map[string][]string, error) {
	fields := map[string][]string{}
	pool := s.store.d.ReadPool()
	for key, value := range changes {
		if !articleFields[key] {
			fields[key] = []string{"这个字段不能修改"}
			continue
		}
		switch key {
		case "title", "summary", "body_md", "slug", "seo_title", "search_description":
			text, ok := value.(string)
			if !ok {
				fields[key] = []string{"格式无效"}
				continue
			}
			limit := 1024 * 1024
			switch key {
			case "title", "slug", "seo_title":
				limit = 255
			case "summary", "search_description":
				limit = 1000
			}
			if (key == "body_md" && len(text) > limit) || (key != "body_md" && utf8.RuneCountInString(text) > limit) {
				fields[key] = []string{fmt.Sprintf("内容不超过%d字", limit)}
				continue
			}
			if key == "slug" {
				for _, r := range strings.TrimSpace(text) {
					if !IsSafeRune(r) {
						fields[key] = []string{"网址片段只能包含文字、数字、连字符和下划线"}
						break
					}
				}
			}
			if (key == "slug" || key == "seo_title" || key == "search_description") && !s.canEditScheduleAndSlug(ctx.Viewer) {
				fields[key] = []string{"没有权限修改这个字段"}
			}
		case "author_id":
			if !s.canEditAuthor(ctx.Viewer) {
				fields[key] = []string{"没有权限修改这个字段"}
			} else if value != nil {
				id, ok := toInt64(value)
				if !ok || id <= 0 {
					fields[key] = []string{"作者编号无效"}
				} else {
					var found int
					if err := pool.QueryRowContext(ctx.Context, "SELECT COUNT(*) FROM users WHERE id=? AND is_active=1", id).Scan(&found); err != nil {
						return nil, err
					}
					if found != 1 {
						fields[key] = []string{"作者不存在或已停用"}
					}
				}
			}
		case "cover_image_id", "related_tournament_id":
			if value != nil {
				id, ok := toInt64(value)
				if !ok || id <= 0 {
					fields[key] = []string{"编号无效"}
				} else if key == "cover_image_id" {
					allowed, err := media.CanChooseImage(ctx.Context, pool, ctx.Viewer, id)
					if err != nil {
						return nil, err
					}
					if !allowed && (currentCover == nil || *currentCover != id) {
						fields[key] = []string{"请选择有权限使用的图片"}
					}
				} else {
					var found int
					if err := pool.QueryRowContext(ctx.Context, "SELECT COUNT(*) FROM tournaments WHERE id=?", id).Scan(&found); err != nil {
						return nil, err
					}
					if found != 1 {
						fields[key] = []string{"关联对象不存在"}
					}
				}
			}
		case "category_id":
			if value != nil {
				id, ok := toInt64(value)
				if !ok || id <= 0 {
					fields[key] = []string{"分类编号无效"}
				} else {
					var exists, allowed int
					if err := pool.QueryRowContext(ctx.Context, "SELECT COUNT(*),COALESCE(MAX(allow_submission),0) FROM article_categories WHERE id=?", id).Scan(&exists, &allowed); err != nil {
						return nil, err
					}
					if exists != 1 {
						fields[key] = []string{"分类不存在"}
					} else if s.isPureSubmitter(ctx.Viewer) && allowed != 1 {
						fields[key] = []string{"请选择开放投稿的分类"}
					}
				}
			}
		case "comments_enabled":
			if _, ok := value.(bool); !ok {
				fields[key] = []string{"评论开关格式无效"}
			}
			if s.isPureSubmitter(ctx.Viewer) {
				fields[key] = []string{"没有权限修改这个字段"}
			}
		case "go_live_at", "expire_at":
			if !s.canEditScheduleAndSlug(ctx.Viewer) {
				fields[key] = []string{"没有权限修改这个字段"}
			} else if value != nil {
				if _, ok := value.(string); !ok {
					fields[key] = []string{"时间格式无效"}
				}
			}
		}
	}
	return fields, nil
}

func coverWriteCheck(viewer *app.Viewer, chosen, previous *int64) func(context.Context, *db.Tx) error {
	return func(ctx context.Context, tx *db.Tx) error {
		if chosen == nil || (previous != nil && *chosen == *previous) {
			return nil
		}
		allowed, err := media.CanChooseImage(ctx, tx, viewer, *chosen)
		if err == nil && !allowed {
			return api.Forbidden()
		}
		return err
	}
}

func articleStale(ctx context.Context, q db.DBTX, id int64) error {
	var version int64
	var content sql.NullString
	err := q.QueryRowContext(ctx, `SELECT p.version,r.content FROM pages p LEFT JOIN page_revisions r ON r.id=p.latest_revision_id WHERE p.id=? AND p.kind='article'`, id).Scan(&version, &content)
	if errors.Is(err, sql.ErrNoRows) {
		return api.NotFound("文章不存在")
	}
	if err != nil {
		return err
	}
	article, err := getArticleByID(ctx, q, id)
	if err != nil || article == nil {
		return err
	}
	draft := articleDraft(article)
	if content.Valid {
		if draft, err = readArticleRevisionContent(content.String, draft); err != nil {
			return err
		}
	}
	return api.Stale(map[string]any{"version": version, "values": draft})
}

func saveArticleDraftTx(ctx context.Context, d *db.DB, pageID, baseVersion int64, revContent string, authorID, overwriteRevID int64, nowT time.Time, check func(context.Context, *db.Tx) error) (int64, error) {
	now := nowT.UTC().Format(time.RFC3339Nano)
	var newVer int64
	err := d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		var curVer int64
		if err := tx.QueryRowContext(txCtx, `SELECT version FROM pages WHERE id=? AND kind='article'`, pageID).Scan(&curVer); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return api.NotFound("文章不存在")
			}
			return err
		}
		if curVer != baseVersion {
			return articleStale(txCtx, tx, pageID)
		}
		if check != nil {
			if err := check(txCtx, tx); err != nil {
				return err
			}
		}
		revID := overwriteRevID
		if revID > 0 {
			if _, err := tx.ExecContext(txCtx, `UPDATE page_revisions SET content=?,created_at=? WHERE id=?`, revContent, now, revID); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(txCtx, `INSERT INTO page_revisions (page_id,author_id,content,created_at) VALUES (?,?,?,?)`, pageID, authorID, revContent, now)
			if err != nil {
				return err
			}
			if revID, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		newVer = curVer + 1
		_, err := tx.ExecContext(txCtx, `UPDATE pages SET version=version+1,latest_revision_id=?,has_unpublished_changes=1,updated_at=? WHERE id=?`, revID, now, pageID)
		return err
	})
	return newVer, err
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
	fields, err := s.validateArticleChanges(ctx, checks, nil)
	if err != nil {
		return nil, err
	}
	if len(fields) > 0 {
		return nil, api.InvalidFields(fields)
	}
	title := strings.TrimSpace(in.Title)
	slug, err := resolveUniqueSlug(ctx.Context, s.store.d.ReadPool(), KindArticle, Slugify(title), 0)
	if err != nil {
		return nil, err
	}
	ownerID := ctx.Viewer.ID
	revBytes, _ := json.Marshal(ArticleRevisionContent{
		Title: title, Slug: slug, CategoryID: in.CategoryID, Summary: in.Summary,
		BodyMD: in.BodyMD, AuthorID: &ownerID, CommentsEnabled: true,
	})
	now := ctx.Now().UTC().Format(time.RFC3339Nano)
	var pageID int64
	err = s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(txCtx, `INSERT INTO pages (kind,slug,title,live,has_unpublished_changes,owner_id,seo_title,search_description,version,created_at,updated_at,parent_id)
			VALUES ('article',?,?,0,1,?,'','',1,?,?,(SELECT id FROM pages WHERE kind='news_index' AND slug='news' LIMIT 1))`, slug, title, ownerID, now, now)
		if err != nil {
			return err
		}
		if pageID, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `INSERT INTO articles (page_id,category_id,summary,body_md,body_html,body_plain,char_count,reading_time,author_id,comments_enabled,search_text,renderer_version)
			VALUES (?,?,?,?,'','',0,0,?,1,'',1)`, pageID, in.CategoryID, in.Summary, in.BodyMD, ownerID); err != nil {
			return err
		}
		revRes, err := tx.ExecContext(txCtx, `INSERT INTO page_revisions (page_id,author_id,content,created_at) VALUES (?,?,?,?)`, pageID, ownerID, string(revBytes), now)
		if err != nil {
			return err
		}
		revID, err := revRes.LastInsertId()
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(txCtx, `UPDATE pages SET latest_revision_id=? WHERE id=?`, revID, pageID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &CreateDraftResult{ID: pageID, Location: fmt.Sprintf("/admin/articles/%d", pageID), Version: 1}, nil
}

func (s *Service) SaveDraft(ctx *app.Ctx, pageID int64, in SaveDraftInput) (*SaveDraftResult, error) {
	if !s.validViewer(ctx.Viewer) {
		return nil, api.Unauthorized("要先登录")
	}
	pool := s.store.d.ReadPool()
	curArticle, err := getArticleByID(ctx.Context, pool, pageID)
	if err != nil || curArticle == nil {
		if err == nil {
			err = api.NotFound("文章不存在")
		}
		return nil, err
	}
	if !s.canEditArticle(ctx.Viewer, &curArticle.Page) {
		return nil, api.Forbidden()
	}
	latestRev, err := getLatestRevision(ctx.Context, pool, pageID)
	if err != nil {
		return nil, err
	}
	revContent := articleDraft(curArticle)
	if latestRev != nil && latestRev.Content != "" {
		if revContent, err = readArticleRevisionContent(latestRev.Content, revContent); err != nil {
			return nil, api.Invalid("修订内容无法读取")
		}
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
	for k, v := range in.Changes {
		if len(fieldErrors[k]) > 0 {
			continue
		}
		switch k {
		case "title":
			revContent.Title, savedFields = v.(string), append(savedFields, k)
		case "summary":
			revContent.Summary, savedFields = v.(string), append(savedFields, k)
		case "body_md":
			revContent.BodyMD, savedFields = v.(string), append(savedFields, k)
		case "seo_title":
			revContent.SeoTitle, savedFields = v.(string), append(savedFields, k)
		case "search_description":
			revContent.SearchDescription, savedFields = v.(string), append(savedFields, k)
		case "category_id":
			revContent.CategoryID, savedFields = idPtr(v), append(savedFields, k)
		case "cover_image_id":
			revContent.CoverImageID, savedFields = idPtr(v), append(savedFields, k)
		case "related_tournament_id":
			revContent.RelatedTournamentID, savedFields = idPtr(v), append(savedFields, k)
		case "comments_enabled":
			revContent.CommentsEnabled, savedFields = v.(bool), append(savedFields, k)
		case "author_id":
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
		case "slug":
			str := strings.TrimSpace(v.(string))
			if str != "" {
				if ok, err := checkSlugAvailable(ctx.Context, pool, KindArticle, str, pageID); err != nil || !ok {
					fieldErrors["slug"] = []string{"该网址片段已被使用"}
					continue
				}
			}
			revContent.Slug, savedFields = str, append(savedFields, k)
		case "go_live_at", "expire_at":
			var tp *time.Time
			if v != nil {
				parsed, err := time.Parse(time.RFC3339, v.(string))
				if err != nil {
					fieldErrors[k] = []string{"时间格式无效"}
					continue
				}
				tp = &parsed
			}
			if k == "go_live_at" {
				revContent.GoLiveAt = tp
			} else {
				revContent.ExpireAt = tp
			}
			savedFields = append(savedFields, k)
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
		revContent.ExpireAt = prevExpire
		filtered := savedFields[:0]
		for _, f := range savedFields {
			if len(fieldErrors[f]) == 0 {
				filtered = append(filtered, f)
			}
		}
		savedFields = filtered
	}
	if len(savedFields) == 0 {
		return &SaveDraftResult{Version: curArticle.Version, Saved: []string{}, Fields: fieldErrors, Values: map[string]any{}, SavedAt: ctx.Now()}, nil
	}
	var overwriteID int64
	if latestRev != nil && (curArticle.LiveRevisionID == nil || *curArticle.LiveRevisionID != latestRev.ID) &&
		latestRev.AuthorID != nil && *latestRev.AuthorID == ctx.Viewer.ID && latestRev.ApprovedGoLiveAt == nil &&
		ctx.Now().Sub(latestRev.CreatedAt) >= 0 && ctx.Now().Sub(latestRev.CreatedAt) < 30*time.Minute {
		overwriteID = latestRev.ID
	}
	newBytes, _ := json.Marshal(revContent)
	newVer, err := saveArticleDraftTx(ctx.Context, s.store.d, pageID, in.BaseVersion, string(newBytes), ctx.Viewer.ID, overwriteID, ctx.Now(), coverWriteCheck(ctx.Viewer, revContent.CoverImageID, prevCover))
	if err != nil {
		return nil, err
	}
	return &SaveDraftResult{Version: newVer, Saved: savedFields, Fields: fieldErrors, Values: retValues, SavedAt: ctx.Now()}, nil
}

func (s *Service) submitArticleModeration(ctx context.Context, id int64, title, summary, bodyMD, slug string, authorID *int64) {
	if s.mod == nil {
		return
	}
	var author int64
	if authorID != nil {
		author = *authorID
	}
	text := strings.TrimSpace(strings.Join([]string{title, summary, bodyMD}, "\n\n"))
	if err := s.mod.Submit(ctx, "article", id, "content", text, "/news/"+slug+"/", author); err != nil {
		slog.Warn("文章送审失败", "id", id, "err", err.Error())
	}
}

func (s *Service) Publish(ctx *app.Ctx, pageID int64, in PublishInput) (*Article, error) {
	if !s.validViewer(ctx.Viewer) {
		return nil, api.Unauthorized("要先登录")
	}
	pool := s.store.d.ReadPool()
	curArticle, err := getArticleByID(ctx.Context, pool, pageID)
	if err != nil || curArticle == nil {
		if err == nil {
			err = api.NotFound("文章不存在")
		}
		return nil, err
	}
	if !s.canEditArticle(ctx.Viewer, &curArticle.Page) {
		return nil, api.Forbidden()
	}
	if curArticle.Version != in.BaseVersion {
		return nil, articleStale(ctx.Context, pool, pageID)
	}
	latestRev, err := getLatestRevision(ctx.Context, pool, pageID)
	if err != nil || latestRev == nil {
		if err == nil {
			err = api.Invalid("没有可发布的修订版本")
		}
		return nil, err
	}
	revContent, err := readArticleRevisionContent(latestRev.Content, articleDraft(curArticle))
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
	if title == "" || title == "(无标题)" {
		return nil, api.Invalid("文章标题不能为空")
	}
	if revContent.CategoryID == nil {
		return nil, api.Invalid("必须选择文章分类")
	}
	fields, err := s.validateArticleChanges(ctx, map[string]any{"category_id": *revContent.CategoryID}, nil)
	if err != nil {
		return nil, err
	}
	if len(fields) > 0 {
		return nil, api.InvalidFields(fields)
	}
	if strings.TrimSpace(revContent.BodyMD) == "" {
		return nil, api.Invalid("文章正文不能为空")
	}
	slug := strings.TrimSpace(revContent.Slug)
	if slug == "" {
		slug = Slugify(title)
	}
	uniqueSlug, err := resolveUniqueSlug(ctx.Context, pool, KindArticle, slug, pageID)
	if err != nil {
		return nil, err
	}
	scheduledOnly := revContent.GoLiveAt != nil && revContent.GoLiveAt.After(ctx.Now())
	var html, plain, search string
	var words, reading int
	if !scheduledOnly {
		if html, plain, words, reading, search, err = renderArticleBody(revContent.BodyMD, title, revContent.Summary, s.siteURL); err != nil {
			return nil, api.Invalid("Markdown 渲染失败")
		}
	}
	nowStr := ctx.Now().UTC().Format(time.RFC3339Nano)
	var goLiveStr, expireStr any
	if revContent.GoLiveAt != nil {
		goLiveStr = revContent.GoLiveAt.UTC().Format(time.RFC3339Nano)
	}
	if revContent.ExpireAt != nil {
		expireStr = revContent.ExpireAt.UTC().Format(time.RFC3339Nano)
	}
	err = s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var firstPub sql.NullString
		var ver int64
		var latest *int64
		if err := tx.QueryRowContext(txCtx, `SELECT first_published_at,version,latest_revision_id FROM pages WHERE id=? AND kind='article'`, pageID).Scan(&firstPub, &ver, &latest); err != nil {
			return err
		}
		if ver != curArticle.Version || latest == nil || *latest != latestRev.ID {
			return articleStale(txCtx, tx, pageID)
		}
		if _, err := tx.ExecContext(txCtx, "UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=? AND approved_go_live_at IS NOT NULL", pageID); err != nil {
			return err
		}
		if scheduledOnly {
			st := tx.Step(txCtx)
			st.Exec("UPDATE page_revisions SET approved_go_live_at=? WHERE id=? AND page_id=?", goLiveStr, latestRev.ID, pageID)
			st.Exec(`UPDATE pages SET version=version+1,has_unpublished_changes=1,expired=0,updated_at=?,go_live_at=CASE WHEN live=0 THEN ? ELSE go_live_at END WHERE id=?`, nowStr, goLiveStr, pageID)
			return st.Err
		}
		fp := nowStr
		if firstPub.Valid && firstPub.String != "" {
			fp = firstPub.String
		}
		st := tx.Step(txCtx)
		st.Exec(`UPDATE pages SET title=?,slug=?,live=1,expired=0,has_unpublished_changes=0,go_live_at=?,expire_at=?,first_published_at=?,last_published_at=?,
			live_revision_id=?,latest_revision_id=?,seo_title=?,search_description=?,version=version+1,updated_at=? WHERE id=?`,
			title, uniqueSlug, goLiveStr, expireStr, fp, nowStr, latestRev.ID, latestRev.ID, revContent.SeoTitle, revContent.SearchDescription, nowStr, pageID)
		st.Exec(`UPDATE articles SET category_id=?,cover_image_id=?,summary=?,body_md=?,body_html=?,body_plain=?,char_count=?,reading_time=?,
			author_id=?,comments_enabled=?,related_tournament_id=?,search_text=?,renderer_version=1 WHERE page_id=?`,
			revContent.CategoryID, revContent.CoverImageID, revContent.Summary, revContent.BodyMD, html, plain, words, reading,
			revContent.AuthorID, db.BoolInt(revContent.CommentsEnabled), revContent.RelatedTournamentID, search, pageID)
		if st.Err != nil {
			return st.Err
		}
		_, err := notify.SendWaiting(txCtx, tx, notify.KindArticle, pageID, ctx.Now().UTC())
		return err
	})
	if err != nil {
		return nil, err
	}
	if !scheduledOnly {
		s.submitArticleModeration(ctx.Context, pageID, title, revContent.Summary, revContent.BodyMD, uniqueSlug, revContent.AuthorID)
	}
	return getArticleByID(ctx.Context, pool, pageID)
}

func (s *Service) Unpublish(ctx *app.Ctx, pageID int64) error {
	if !s.validViewer(ctx.Viewer) {
		return api.Unauthorized("要先登录")
	}
	cur, err := getArticleByID(ctx.Context, s.store.d.ReadPool(), pageID)
	if err != nil || cur == nil {
		if err == nil {
			err = api.NotFound("文章不存在")
		}
		return err
	}
	if !s.canEditArticle(ctx.Viewer, &cur.Page) {
		return api.Forbidden()
	}
	now := ctx.Now().UTC().Format(time.RFC3339Nano)
	return s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(txCtx, `UPDATE pages SET live=0,live_revision_id=NULL,expired=0,go_live_at=NULL,has_unpublished_changes=1,version=version+1,updated_at=? WHERE id=? AND kind='article'`, now, pageID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return api.NotFound("文章不存在")
		}
		_, err = tx.ExecContext(txCtx, "UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=? AND approved_go_live_at IS NOT NULL", pageID)
		return err
	})
}

func (s *Service) Delete(ctx *app.Ctx, pageID int64) error {
	if !s.validViewer(ctx.Viewer) {
		return api.Unauthorized("要先登录")
	}
	cur, err := getArticleByID(ctx.Context, s.store.d.ReadPool(), pageID)
	if err != nil || cur == nil {
		if err == nil {
			err = api.NotFound("文章不存在")
		}
		return err
	}
	if !s.canEditArticle(ctx.Viewer, &cur.Page) {
		return api.Forbidden()
	}
	return s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(txCtx, `DELETE FROM pages WHERE id=? AND kind='article'`, pageID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return api.NotFound("文章不存在")
			}
		}
		return err
	})
}

func (s *Service) CheckScheduledWorker(ctx context.Context, now time.Time) error {
	type expCand struct {
		pageID, ver int64
		at          string
	}
	type appCand struct {
		pageID, revID int64
		at            string
	}
	pool := s.store.d.ReadPool()
	expRows, err := db.QueryAll(ctx, pool, func(r db.Scanner) (expCand, error) {
		var c expCand
		return c, r.Scan(&c.pageID, &c.ver, &c.at)
	}, "SELECT id,version,expire_at FROM pages WHERE kind='article' AND live=1 AND expire_at IS NOT NULL")
	if err != nil {
		return err
	}
	var failures []error
	for _, c := range expRows {
		at, err := db.ParseUTC(c.at)
		if err != nil {
			return err
		}
		if !at.Before(now) {
			continue
		}
		if err := s.store.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
			var live int
			var ver int64
			var expiry sql.NullString
			err := tx.QueryRowContext(txCtx, "SELECT live,version,expire_at FROM pages WHERE id=? AND kind='article'", c.pageID).Scan(&live, &ver, &expiry)
			if errors.Is(err, sql.ErrNoRows) || live != 1 || ver != c.ver || !expiry.Valid || expiry.String != c.at {
				return nil
			}
			if err != nil {
				return err
			}
			if t, err := db.ParseUTC(expiry.String); err != nil || !t.Before(now) {
				return err
			}
			st := tx.Step(txCtx)
			st.Exec(`UPDATE pages SET live=0,expired=1,live_revision_id=NULL,has_unpublished_changes=1,version=version+1,updated_at=? WHERE id=?`, db.FormatUTC(now), c.pageID)
			st.Exec("UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=?", c.pageID)
			if st.Err != nil {
				return st.Err
			}
			return audit.Record(txCtx, tx, 0, "wagtail.unpublish.scheduled", "page", c.pageID, nil, now)
		}); err != nil {
			failures = append(failures, fmt.Errorf("文章%d到期撤下: %w", c.pageID, err))
		}
	}
	appRows, err := db.QueryAll(ctx, pool, func(r db.Scanner) (appCand, error) {
		var c appCand
		return c, r.Scan(&c.pageID, &c.revID, &c.at)
	}, `SELECT p.id,r.id,r.approved_go_live_at FROM page_revisions r JOIN pages p ON p.id=r.page_id WHERE p.kind='article' AND r.approved_go_live_at IS NOT NULL ORDER BY r.approved_go_live_at,r.id`)
	if err != nil {
		return errors.Join(append(failures, err)...)
	}
	for _, c := range appRows {
		at, err := db.ParseUTC(c.at)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if !at.Before(now) {
			continue
		}
		var published *Article
		err = s.store.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
			var content string
			var approval sql.NullString
			err := tx.QueryRowContext(txCtx, "SELECT content,approved_go_live_at FROM page_revisions WHERE id=? AND page_id=?", c.revID, c.pageID).Scan(&content, &approval)
			if errors.Is(err, sql.ErrNoRows) || !approval.Valid || approval.String != c.at {
				return nil
			}
			if err != nil {
				return err
			}
			due, err := db.ParseUTC(approval.String)
			if err != nil || !due.Before(now) {
				return err
			}
			article, err := getArticleByID(txCtx, tx, c.pageID)
			if err != nil || article == nil {
				return err
			}
			draft, err := readArticleRevisionContent(content, articleDraft(article))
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
			slug := strings.TrimSpace(draft.Slug)
			if slug == "" {
				slug = Slugify(title)
			}
			if slug, err = resolveUniqueSlug(txCtx, tx, KindArticle, slug, article.ID); err != nil {
				return err
			}
			rendered, plain, words, reading, search, err := renderArticleBody(draft.BodyMD, title, draft.Summary, s.siteURL)
			if err != nil {
				return err
			}
			nowStr := db.FormatUTC(now)
			st := tx.Step(txCtx)
			st.Exec(`UPDATE pages SET title=?,slug=?,seo_title=?,search_description=?,go_live_at=?,expire_at=?,live=1,expired=0,live_revision_id=?,
				has_unpublished_changes=CASE WHEN latest_revision_id=? THEN 0 ELSE 1 END,first_published_at=COALESCE(NULLIF(first_published_at,''),?),
				last_published_at=?,updated_at=?,version=version+1 WHERE id=?`,
				title, slug, draft.SeoTitle, draft.SearchDescription, db.FormatUTC(due), db.TimeArg(draft.ExpireAt), c.revID, c.revID, nowStr, nowStr, nowStr, article.ID)
			st.Exec(`UPDATE articles SET category_id=?,cover_image_id=?,summary=?,body_md=?,body_html=?,body_plain=?,char_count=?,reading_time=?,
				author_id=?,comments_enabled=?,related_tournament_id=?,search_text=?,renderer_version=1 WHERE page_id=?`,
				draft.CategoryID, draft.CoverImageID, draft.Summary, draft.BodyMD, rendered, plain, words, reading,
				draft.AuthorID, draft.CommentsEnabled, draft.RelatedTournamentID, search, article.ID)
			st.Exec("UPDATE page_revisions SET approved_go_live_at=NULL WHERE page_id=?", article.ID)
			if st.Err != nil {
				return st.Err
			}
			if err := audit.Record(txCtx, tx, 0, "wagtail.publish.scheduled", "page", article.ID, map[string]any{"revision_id": c.revID}, now); err != nil {
				return err
			}
			if _, err := notify.SendWaiting(txCtx, tx, notify.KindArticle, article.ID, now); err != nil {
				return err
			}
			article.Title, article.Slug, article.Summary, article.BodyMD, article.AuthorID = title, slug, draft.Summary, draft.BodyMD, draft.AuthorID
			published = article
			return nil
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("文章%d定时发布: %w", c.pageID, err))
		} else if published != nil {
			s.submitArticleModeration(ctx, published.ID, published.Title, published.Summary, published.BodyMD, published.Slug, published.AuthorID)
		}
	}
	return errors.Join(failures...)
}

func categoryUses(ctx context.Context, q db.DBTX) (counts, refs map[int64]int, err error) {
	counts, refs = map[int64]int{}, map[int64]int{}
	byPage := map[int64]*int64{}
	refSet := map[int64]map[int64]bool{}
	mark := func(page, cat int64) {
		if refSet[cat] == nil {
			refSet[cat] = map[int64]bool{}
		}
		refSet[cat][page] = true
	}
	rows, err := q.QueryContext(ctx, "SELECT page_id,category_id FROM articles")
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var page int64
		var cat *int64
		if err := rows.Scan(&page, &cat); err != nil {
			rows.Close()
			return nil, nil, err
		}
		byPage[page] = cat
		if cat != nil {
			mark(page, *cat)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	revRows, err := q.QueryContext(ctx, `SELECT r.page_id,r.content FROM page_revisions r JOIN pages p ON p.id=r.page_id JOIN articles a ON a.page_id=p.id
		WHERE r.id=p.latest_revision_id OR r.approved_go_live_at IS NOT NULL ORDER BY CASE WHEN r.id=p.latest_revision_id THEN 1 ELSE 0 END,r.created_at,r.id`)
	if err != nil {
		return nil, nil, err
	}
	defer revRows.Close()
	for revRows.Next() {
		var page int64
		var content string
		if err := revRows.Scan(&page, &content); err != nil {
			return nil, nil, err
		}
		obj, err := revisionObject(content)
		if err != nil {
			return nil, nil, err
		}
		var cat *int64
		if err := revisionID(obj, &cat, "category_id", "category"); err != nil {
			return nil, nil, err
		}
		if cat != nil {
			byPage[page] = cat
			mark(page, *cat)
		}
	}
	if err := revRows.Err(); err != nil {
		return nil, nil, err
	}
	for _, cat := range byPage {
		if cat != nil {
			counts[*cat]++
		}
	}
	for cat, pages := range refSet {
		refs[cat] = len(pages)
	}
	return counts, refs, nil
}

func validateCategory(ctx context.Context, q db.DBTX, c *Category) error {
	fields := map[string][]string{}
	if utf8.RuneCountInString(c.Name) > 255 {
		fields["name"] = []string{"名称不超过255字"}
	}
	if utf8.RuneCountInString(c.Slug) > 255 {
		fields["slug"] = []string{"网址片段不超过255字"}
	}
	if strings.ContainsAny(c.Slug, "/?#\\\r\n") {
		fields["slug"] = []string{"网址片段不能包含路径或查询字符"}
	}
	if utf8.RuneCountInString(c.Description) > 10000 {
		fields["description"] = []string{"说明不超过10000字"}
	}
	if len(fields) > 0 {
		return api.InvalidFields(fields)
	}
	var sameName, sameSlug int
	if err := q.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM article_categories WHERE name=? AND id<>?),(SELECT COUNT(*) FROM article_categories WHERE slug=? AND id<>?)`, c.Name, c.ID, c.Slug, c.ID).Scan(&sameName, &sameSlug); err != nil {
		return err
	}
	if sameName > 0 {
		fields["name"] = []string{"已经有这个名称的分类"}
	}
	if sameSlug > 0 {
		fields["slug"] = []string{"这个网址片段已被使用"}
	}
	if len(fields) > 0 {
		return api.InvalidFields(fields)
	}
	return nil
}

func listCategories(ctx context.Context, q db.DBTX) ([]*Category, error) {
	counts, refs, err := categoryUses(ctx, q)
	if err != nil {
		return nil, err
	}
	return db.QueryAll(ctx, q, func(r db.Scanner) (*Category, error) {
		var c Category
		var created, updated string
		var allow int
		err := r.Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.SortOrder, &allow, &c.Version, &created, &updated)
		c.AllowSubmission, c.ArticleCount, c.CanDelete = allow == 1, counts[c.ID], refs[c.ID] == 0
		c.CreatedAt, c.UpdatedAt = db.MustTime(created), db.MustTime(updated)
		return &c, err
	}, `SELECT id,name,slug,description,sort_order,allow_submission,version,created_at,updated_at FROM article_categories ORDER BY sort_order ASC,name ASC,id ASC`)
}

func createCategory(ctx context.Context, d *db.DB, c *Category) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		if err := validateCategory(txCtx, tx, c); err != nil {
			return err
		}
		res, err := tx.ExecContext(txCtx, `INSERT INTO article_categories (name,slug,description,sort_order,allow_submission,version,created_at,updated_at) VALUES (?,?,?,?,?,1,?,?)`,
			c.Name, c.Slug, c.Description, c.SortOrder, db.BoolInt(c.AllowSubmission), now, now)
		if err != nil {
			return err
		}
		c.ID, err = res.LastInsertId()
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
		res, err := tx.ExecContext(txCtx, `UPDATE article_categories SET name=?,slug=?,description=?,sort_order=?,allow_submission=?,version=version+1,updated_at=? WHERE id=? AND version=?`,
			c.Name, c.Slug, c.Description, c.SortOrder, db.BoolInt(c.AllowSubmission), now, c.ID, c.Version)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			var cur Category
			var allow int
			err := tx.QueryRowContext(txCtx, "SELECT name,slug,description,sort_order,allow_submission,version FROM article_categories WHERE id=?", c.ID).
				Scan(&cur.Name, &cur.Slug, &cur.Description, &cur.SortOrder, &allow, &cur.Version)
			if errors.Is(err, sql.ErrNoRows) {
				return api.NotFound("分类不存在")
			}
			if err != nil {
				return err
			}
			return api.Stale(map[string]any{"version": cur.Version, "values": map[string]any{
				"name": cur.Name, "slug": cur.Slug, "description": cur.Description, "sort_order": cur.SortOrder, "allow_submission": allow == 1,
			}})
		}
		counts, refs, err := categoryUses(txCtx, tx)
		if err != nil {
			return err
		}
		c.ArticleCount, c.CanDelete, c.Version, c.UpdatedAt = counts[c.ID], refs[c.ID] == 0, c.Version+1, db.MustTime(now)
		return nil
	})
}

func deleteCategory(ctx context.Context, d *db.DB, id int64) error {
	return d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		_, refs, err := categoryUses(txCtx, tx)
		if err != nil {
			return err
		}
		if cnt := refs[id]; cnt > 0 {
			return api.InvalidFields(map[string][]string{"__all__": {fmt.Sprintf("该分类下有%d篇文章，无法删除", cnt)}})
		}
		res, err := tx.ExecContext(txCtx, `DELETE FROM article_categories WHERE id=?`, id)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return api.NotFound("分类不存在")
			}
		}
		return err
	})
}
