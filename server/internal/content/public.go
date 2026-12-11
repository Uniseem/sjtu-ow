package content

import (
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/agenda"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/comments"
	"github.com/Uniseem/sjtu-ow/server/internal/notify"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/markdown"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/Uniseem/sjtu-ow/server/internal/tournaments"
)

var shanghai = time.FixedZone("Asia/Shanghai", 8*3600)

const pageColumns = `p.id, p.kind, p.slug, p.title, p.live, p.has_unpublished_changes,
	p.go_live_at, p.expire_at, p.first_published_at, p.last_published_at,
	p.live_revision_id, p.latest_revision_id, p.owner_id, p.seo_title, p.search_description,
	p.version, p.created_at, p.updated_at, p.is_public`

const articleColumns = pageColumns + `,
	a.category_id, IFNULL(c.name, ''), a.cover_image_id, a.summary, a.body_md, a.body_html, a.body_plain,
	a.char_count, a.reading_time, a.author_id, IFNULL(u.nickname, ''),
	a.comments_enabled, a.related_tournament_id, a.search_text, a.renderer_version,
	p.expired, EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=p.id AND schedule.approved_go_live_at IS NOT NULL),
	(SELECT latest.created_at FROM page_revisions latest WHERE latest.id=p.latest_revision_id)`

const articleFromSQL = ` FROM pages p JOIN articles a ON a.page_id=p.id
	LEFT JOIN article_categories c ON c.id=a.category_id LEFT JOIN users u ON u.id=a.author_id `

func scanArticle(row db.Scanner) (*Article, error) {
	var a Article
	var live, unpub, comm, rendVer, pub, exp, sched int
	var goLive, expire, firstPub, lastPub, created, updated, revised sql.NullString
	var catID, coverID, authorID, tourID sql.NullInt64
	if err := row.Scan(
		&a.ID, &a.Kind, &a.Slug, &a.Title, &live, &unpub, &goLive, &expire, &firstPub, &lastPub,
		&a.LiveRevisionID, &a.LatestRevisionID, &a.OwnerID, &a.SeoTitle, &a.SearchDescription,
		&a.Version, &created, &updated, &pub,
		&catID, &a.CategoryName, &coverID, &a.Summary, &a.BodyMD, &a.BodyHTML, &a.BodyPlain,
		&a.CharCount, &a.ReadingTime, &authorID, &a.AuthorName, &comm, &tourID, &a.SearchText, &rendVer,
		&exp, &sched, &revised,
	); err != nil {
		return nil, err
	}
	a.Live, a.Public, a.HasUnpublishedChanges = live == 1, pub == 1, unpub == 1
	a.Expired, a.ApprovedSchedule, a.CommentsEnabled, a.RendererVersion = exp == 1, sched == 1, comm == 1, rendVer
	a.LatestRevisionCreatedAt, a.GoLiveAt, a.ExpireAt = db.NullTime(revised), db.NullTime(goLive), db.NullTime(expire)
	a.FirstPublishedAt, a.LastPublishedAt = db.NullTime(firstPub), db.NullTime(lastPub)
	a.CreatedAt, a.UpdatedAt = db.MustTime(created.String), db.MustTime(updated.String)
	a.CategoryID, a.CoverImageID, a.AuthorID, a.RelatedTournamentID = db.NullInt64(catID), db.NullInt64(coverID), db.NullInt64(authorID), db.NullInt64(tourID)
	return &a, nil
}

type wrapScan struct {
	row    db.Scanner
	prefix []any
	tail   []any
}

func (w wrapScan) Scan(args ...any) error {
	return w.row.Scan(append(append(append([]any{}, w.prefix...), args...), w.tail...)...)
}

func getArticleByID(ctx context.Context, q db.DBTX, pageID int64) (*Article, error) {
	a, err := scanArticle(q.QueryRowContext(ctx, `SELECT `+articleColumns+articleFromSQL+`WHERE p.id=? AND p.kind='article'`, pageID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func getArticleBySlug(ctx context.Context, q db.DBTX, slug string) (*Article, error) {
	a, err := scanArticle(q.QueryRowContext(ctx, `SELECT `+articleColumns+articleFromSQL+`WHERE p.slug=? AND p.kind='article'`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func getLatestRevision(ctx context.Context, q db.DBTX, pageID int64) (*PageRevision, error) {
	return db.QueryOpt(ctx, q, func(r db.Scanner) (PageRevision, error) {
		var rev PageRevision
		var authID sql.NullInt64
		var appGoLive sql.NullString
		var created string
		err := r.Scan(&rev.ID, &rev.PageID, &authID, &rev.Content, &created, &appGoLive)
		rev.AuthorID, rev.ApprovedGoLiveAt, rev.CreatedAt = db.NullInt64(authID), db.NullTime(appGoLive), db.MustTime(created)
		return rev, err
	}, `SELECT id,page_id,author_id,content,created_at,approved_go_live_at FROM page_revisions WHERE page_id=? ORDER BY id DESC LIMIT 1`, pageID)
}

func getCategoryByID(ctx context.Context, q db.DBTX, id int64) (*Category, error) {
	return db.QueryOpt(ctx, q, func(r db.Scanner) (Category, error) {
		var c Category
		var created, updated string
		var allow int
		err := r.Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.SortOrder, &allow, &c.Version, &created, &updated)
		c.AllowSubmission, c.CreatedAt, c.UpdatedAt = allow == 1, db.MustTime(created), db.MustTime(updated)
		return c, err
	}, `SELECT id,name,slug,description,sort_order,allow_submission,version,created_at,updated_at FROM article_categories WHERE id=?`, id)
}

func getSitePageBySlug(ctx context.Context, q db.DBTX, slug string) (*SitePage, error) {
	var sp SitePage
	var live, unpub, pub int
	var goLive, expire, firstPub, lastPub, created, updated sql.NullString
	err := q.QueryRowContext(ctx, `SELECT `+pageColumns+`,sp.body_md,sp.body_html,sp.body_plain FROM pages p JOIN site_pages sp ON sp.page_id=p.id WHERE p.slug=? AND p.kind='site_page'`, slug).Scan(
		&sp.ID, &sp.Kind, &sp.Slug, &sp.Title, &live, &unpub, &goLive, &expire, &firstPub, &lastPub,
		&sp.LiveRevisionID, &sp.LatestRevisionID, &sp.OwnerID, &sp.SeoTitle, &sp.SearchDescription,
		&sp.Version, &created, &updated, &pub, &sp.BodyMD, &sp.BodyHTML, &sp.BodyPlain,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, pair := range []struct {
		ns  sql.NullString
		dst **time.Time
	}{{firstPub, &sp.FirstPublishedAt}, {lastPub, &sp.LastPublishedAt}} {
		if pair.ns.Valid && pair.ns.String != "" {
			t, err := db.ParseUTC(pair.ns.String)
			if err != nil {
				return nil, err
			}
			*pair.dst = &t
		}
	}
	sp.Live, sp.Public, sp.HasUnpublishedChanges = live == 1, pub == 1, unpub == 1
	sp.CreatedAt, sp.UpdatedAt = db.MustTime(created.String), db.MustTime(updated.String)
	return &sp, nil
}

func utcTimeOrder(col string) string {
	return "substr(" + col + ",1,19) || '.' || substr(rtrim(substr(" + col + ",21),'Z') || '000000000',1,9)"
}

func pickMainRole(main, flex string) string {
	if main == "" {
		if list := accounts.ParseRoles(flex); len(list) > 0 {
			return list[0]
		}
	}
	return main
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
	if len(uids) > 0 {
		ph, args := db.InClause(uids)
		roles := map[int64]string{}
		rows, err := q.QueryContext(ctx, `SELECT id,nickname,avatar_image_id,is_active,main_role,flex_roles FROM users WHERE id IN (`+ph+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a NewsAuthorOut
			var active int
			var main, flex string
			if err := rows.Scan(&a.ID, &a.Nickname, &a.AvatarImageID, &active, &main, &flex); err != nil {
				_ = rows.Close()
				return nil, err
			}
			a.IsActive = active == 1
			if !a.IsActive {
				a.AvatarImageID = nil
			} else if a.AvatarImageID == nil {
				roles[a.ID] = pickMainRole(main, flex)
			}
			authors[a.ID] = &a
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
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
		out[i] = &NewsItemOut{
			ID: a.ID, Slug: a.Slug, Title: a.Title, CategoryName: a.CategoryName, CoverImageID: a.CoverImageID,
			DefaultCoverImageID: media.PickCover(covers, a.ID, 0), Summary: a.Summary, ReadingTime: a.ReadingTime,
			AuthorName: a.AuthorName, FirstPublishedAt: a.FirstPublishedAt,
		}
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
	var out ArticleAuthorOut
	var active int
	var main, flex string
	err := q.QueryRowContext(ctx, `SELECT id,nickname,avatar_image_id,is_active,motto,main_role,flex_roles FROM users WHERE id=?`, *id).
		Scan(&out.UserID, &out.Nickname, &out.AvatarImageID, &active, &out.Motto, &main, &flex)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out.IsActive = active == 1
	if !out.IsActive {
		out.AvatarImageID = nil
	} else if out.AvatarImageID == nil {
		pool, err := media.LoadPool(ctx, q, "default_avatar")
		if err != nil {
			return nil, err
		}
		out.AvatarImageID = media.PickAvatar(pool, out.UserID, pickMainRole(main, flex))
	}
	return &out, nil
}

func (s *Service) HomePage(ctx *app.Ctx) (*HomePageOut, error) {
	now := ctx.Now()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return nil, err
	}
	out := &HomePageOut{Stats: &HomeStatsOut{}, News: []*NewsItemOut{}, Notices: []*HomeNoticeItem{}, Agenda: []agenda.Item{}}
	pool := s.store.d.ReadPool()
	if err := pool.QueryRowContext(ctx.Context, `SELECT
		(SELECT COUNT(*) FROM users WHERE is_active=1 AND email_verified_at IS NOT NULL),
		(SELECT COUNT(*) FROM tournaments WHERE status IN ('published','finished'))`).Scan(&out.Stats.MemberCount, &out.Stats.ActivityCount); err != nil {
		return nil, err
	}
	var founded, qq sql.NullString
	var hero sql.NullInt64
	if err := pool.QueryRowContext(ctx.Context, `SELECT founded_on,hero_image_id,qq_group_url FROM site_settings WHERE id=1`).Scan(&founded, &hero, &qq); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	out.Stats.FoundedOn, out.Stats.QQGroupURL, out.Stats.HeroImageID = founded.String, qq.String, db.NullInt64(hero)
	if out.Stats.Age, err = communityAge(founded.String, now, loc); err != nil {
		return nil, err
	}
	covers, err := media.LoadPool(ctx.Context, pool, "default_cover")
	if err != nil {
		return nil, err
	}
	candidates, err := tournaments.HomeCandidates(ctx.Context, pool)
	if err != nil {
		return nil, err
	}
	if chosen := homeFeature(candidates, now); chosen != nil {
		var signups int
		if err := pool.QueryRowContext(ctx.Context, `SELECT COUNT(*) FROM individual_signups WHERE tournament_id=?`, chosen.ID).Scan(&signups); err != nil {
			return nil, err
		}
		out.FeatureTournament = featureOut(chosen, signups, now, loc, media.PickCover(covers, chosen.ID, 13))
	}
	pins := map[int64]bool{}
	articles, err := db.QueryAll(ctx.Context, pool, func(r db.Scanner) (*Article, error) {
		var pin sql.NullInt64
		item, err := scanArticle(wrapScan{row: r, tail: []any{&pin}})
		if err == nil {
			pins[item.ID] = pin.Valid
		}
		return item, err
	}, `SELECT `+articleColumns+`,hp.article_page_id`+articleFromSQL+`
		LEFT JOIN (SELECT hp.article_page_id,hp.sort_order FROM home_pins hp JOIN pages pp ON pp.id=hp.article_page_id WHERE pp.live=1 AND pp.is_public=1 ORDER BY hp.sort_order LIMIT 3) hp ON hp.article_page_id=p.id
		WHERE p.live=1 AND p.is_public=1 ORDER BY CASE WHEN hp.article_page_id IS NULL THEN 1 ELSE 0 END,hp.sort_order,`+utcTimeOrder("p.first_published_at")+` DESC,`+utcTimeOrder("p.last_published_at")+` DESC,p.id ASC LIMIT 4`)
	if err != nil {
		return nil, err
	}
	if out.News, err = loadNewsItems(ctx.Context, pool, articles, covers); err != nil {
		return nil, err
	}
	for _, item := range out.News {
		item.Pinned = pins[item.ID]
	}
	out.Notices, err = db.QueryAll(ctx.Context, pool, func(r db.Scanner) (*HomeNoticeItem, error) {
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
			item.PublishedAtRaw = db.FormatUTC(t)
			t = t.In(loc)
			item.Month, item.Day = int(t.Month()), t.Day()
		}
		return &item, nil
	}, `SELECT p.id,p.slug,p.title,p.first_published_at FROM pages p JOIN articles a ON a.page_id=p.id JOIN article_categories c ON c.id=a.category_id
		WHERE p.live=1 AND p.is_public=1 AND c.slug IN ('notice','event-notice') ORDER BY `+utcTimeOrder("p.first_published_at")+` DESC,`+utcTimeOrder("p.last_published_at")+` DESC,p.id ASC LIMIT 5`)
	if err != nil {
		return nil, err
	}
	if s.validViewer(ctx.Viewer) {
		out.Agenda, err = agenda.Items(ctx.Context, pool, ctx.Viewer.ID, now, agenda.MaxItems)
	}
	return out, err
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
	years := today.Year() - founded.Year()
	if anniv(today.Year()).After(today) {
		years--
	}
	return &HomeAge{Years: years, Days: int(today.Sub(anniv(founded.Year()+years)).Hours() / 24)}, nil
}

func homeFeature(candidates []*tournaments.Tournament, now time.Time) *tournaments.Tournament {
	var open, ahead, finished *tournaments.Tournament
	when := func(t *tournaments.Tournament) *time.Time {
		if t.StartsAt != nil {
			return t.StartsAt
		}
		return t.RegistrationOpensAt
	}
	earlier := func(a, b *time.Time) bool { return a != nil && (b == nil || a.Before(*b)) }
	for _, t := range candidates {
		switch t.Phase(now) {
		case "open":
			if open == nil || earlier(t.RegistrationClosesAt, open.RegistrationClosesAt) {
				open = t
			}
		case "upcoming", "closed":
			if ahead == nil || earlier(when(t), when(ahead)) {
				ahead = t
			}
		case "finished":
			if finished == nil {
				finished = t
			}
		}
	}
	if open != nil {
		return open
	}
	if ahead != nil {
		return ahead
	}
	return finished
}

func featureOut(t *tournaments.Tournament, signups int, now time.Time, loc *time.Location, cover *int64) *HomeFeatureTournament {
	phase := t.Phase(now)
	labels := map[string]string{"open": "报名中", "upcoming": "即将开始报名", "closed": "报名已截止", "finished": "已结束"}
	facts := "个人报名"
	if phase == "open" && t.RegistrationClosesAt != nil {
		facts += " · 报名截止 " + t.RegistrationClosesAt.In(loc).Format("01.02 15:04")
	}
	if phase == "upcoming" && t.RegistrationOpensAt != nil {
		facts += " · " + t.RegistrationOpensAt.In(loc).Format("01.02 15:04") + " 开放报名"
	}
	if t.StartsAt != nil {
		if phase == "finished" {
			facts += " · " + t.StartsAt.In(loc).Format("2006.01.02")
		} else {
			facts += " · " + t.StartsAt.In(loc).Format("01.02") + " 活动"
		}
	}
	if phase != "upcoming" && signups > 0 {
		facts += fmt.Sprintf(" · 已报名 %d 人", signups)
	}
	out := &HomeFeatureTournament{
		ID: t.ID, Title: t.Title, Phase: phase, PhaseLabel: labels[phase],
		SignupCount: signups, CoverImageID: t.CoverImageID, DefaultCoverImageID: cover, Facts: facts,
	}
	if t.StartsAt != nil {
		out.StartsAt = db.FormatUTC(*t.StartsAt)
	}
	if t.RegistrationOpensAt != nil {
		out.RegistrationOpensAt = db.FormatUTC(*t.RegistrationOpensAt)
	}
	if t.RegistrationClosesAt != nil {
		out.RegistrationClosesAt = db.FormatUTC(*t.RegistrationClosesAt)
	}
	return out
}

func (s *Service) NewsPage(ctx *app.Ctx, in NewsListIn) (NewsListOut, error) {
	pool := s.store.d.ReadPool()
	var indexID int64
	var intro, title, seo, desc string
	err := pool.QueryRowContext(ctx.Context, `SELECT p.id,n.intro,p.title,p.seo_title,p.search_description FROM pages p JOIN news_index n ON n.page_id=p.id
		WHERE p.kind='news_index' AND p.slug='news' AND p.live=1 AND p.is_public=1`).Scan(&indexID, &intro, &title, &seo, &desc)
	if errors.Is(err, sql.ErrNoRows) {
		return NewsListOut{}, api.NotFound("页面不存在")
	}
	if err != nil {
		return NewsListOut{}, err
	}
	categories, err := db.QueryAll(ctx.Context, pool, func(r db.Scanner) (NewsCategoryOut, error) {
		var item NewsCategoryOut
		return item, r.Scan(&item.Slug, &item.Name)
	}, `SELECT slug,name FROM article_categories WHERE name<>'' AND slug<>'' ORDER BY sort_order,name`)
	if err != nil {
		return NewsListOut{}, err
	}
	html, _, err := markdown.Render(intro, s.siteURL, nil)
	if err != nil {
		return NewsListOut{}, err
	}
	pageSize := in.PageSize
	if pageSize < 1 || pageSize > 50 {
		pageSize = 12
	}
	where, args := `p.kind='article' AND p.live=1 AND p.is_public=1 AND p.parent_id=?`, []any{indexID}
	if cat := strings.TrimSpace(in.Category); cat != "" {
		where, args = where+` AND c.slug=?`, append(args, cat)
	}
	var total int
	if err := pool.QueryRowContext(ctx.Context, `SELECT COUNT(*) FROM pages p JOIN articles a ON a.page_id=p.id LEFT JOIN article_categories c ON c.id=a.category_id WHERE `+where, args...).Scan(&total); err != nil {
		return NewsListOut{}, err
	}
	lastPage := max(1, (total+pageSize-1)/pageSize)
	page := in.Page
	if page == 0 {
		page = 1
	} else if page < 1 || page > lastPage {
		page = lastPage
	}
	articles, err := db.QueryAll(ctx.Context, pool, scanArticle, `SELECT `+articleColumns+articleFromSQL+`WHERE `+where+
		` ORDER BY `+utcTimeOrder("p.first_published_at")+` DESC,`+utcTimeOrder("p.last_published_at")+` DESC,p.id ASC LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return NewsListOut{}, err
	}
	covers, err := media.LoadPool(ctx.Context, pool, "default_cover")
	if err != nil {
		return NewsListOut{}, err
	}
	items, err := loadNewsItems(ctx.Context, pool, articles, covers)
	return NewsListOut{Total: total, Page: page, PageSize: pageSize, Items: items, Categories: categories, IntroHTML: html, Title: title, SeoTitle: seo, SearchDescription: desc}, err
}

func (s *Service) ArticlePage(ctx *app.Ctx, slug string) (NewsDetailOut, error) {
	article, err := getArticleBySlug(ctx.Context, s.store.d.ReadPool(), slug)
	if err != nil || article == nil || !article.Live || !article.Public {
		if err == nil {
			err = api.NotFound("文章不存在")
		}
		return NewsDetailOut{}, err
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
	out := NewsDetailOut{
		ID: article.ID, Slug: article.Slug, Title: article.Title, CategoryName: article.CategoryName, CoverImageID: article.CoverImageID,
		Summary: article.Summary, BodyHTML: article.BodyHTML, CharCount: article.CharCount, ReadingTime: article.ReadingTime,
		AuthorName: article.AuthorName, CommentsEnabled: article.CommentsEnabled, RelatedTournamentID: article.RelatedTournamentID,
		FirstPublishedAt: article.FirstPublishedAt, Headings: headingOuts, LastPublishedAt: article.LastPublishedAt,
		SeoTitle: article.SeoTitle, SearchDescription: article.SearchDescription, Related: []*NewsItemOut{},
	}
	covers, err := media.LoadPool(ctx.Context, pool, "default_cover")
	if err != nil {
		return out, err
	}
	out.DefaultCoverImageID = media.PickCover(covers, article.ID, 0)
	if article.CategoryID != nil {
		cat, err := getCategoryByID(ctx.Context, pool, *article.CategoryID)
		if err != nil {
			return out, err
		}
		if cat != nil {
			out.CategorySlug = cat.Slug
		}
	}
	if out.Author, err = loadArticleAuthor(ctx.Context, pool, article.AuthorID); err != nil {
		return out, err
	}
	if article.AuthorID != nil {
		if err := pool.QueryRowContext(ctx.Context, `SELECT COUNT(*) FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.live=1 AND p.is_public=1 AND a.author_id=?`, *article.AuthorID).Scan(&out.AuthorArticleCount); err != nil {
			return out, err
		}
	}
	isMod := s.validViewer(ctx.Viewer) && ctx.Viewer.HasCap(comments.CapCommentsModerate)
	if out.CommentTotal, err = comments.NewStore(s.store.d).CountRoots(ctx.Context, article.ID, isMod); err != nil {
		return out, err
	}
	if article.FirstPublishedAt != nil {
		stamp := article.FirstPublishedAt.UTC().Format("2006-01-02T15:04:05.000000000")
		for _, nb := range []struct {
			cmp, ord string
			dst      **ArticleNeighbourOut
		}{{"<", "DESC", &out.Older}, {">", "ASC", &out.Newer}} {
			*nb.dst, err = db.QueryOpt(ctx.Context, pool, func(r db.Scanner) (ArticleNeighbourOut, error) {
				var n ArticleNeighbourOut
				return n, r.Scan(&n.Slug, &n.Title)
			}, `SELECT p.slug,p.title FROM pages p WHERE p.kind='article' AND p.live=1 AND p.is_public=1 AND p.parent_id IS NOT NULL
				AND p.parent_id IS (SELECT parent_id FROM pages WHERE id=?) AND `+utcTimeOrder("p.first_published_at")+` `+nb.cmp+` ?
				ORDER BY `+utcTimeOrder("p.first_published_at")+` `+nb.ord+`,p.id ASC LIMIT 1`, article.ID, stamp)
			if err != nil {
				return out, err
			}
		}
	}
	related, err := db.QueryAll(ctx.Context, pool, scanArticle, `SELECT `+articleColumns+articleFromSQL+`WHERE p.live=1 AND p.is_public=1 AND a.category_id IS ? AND p.id<>?
		ORDER BY `+utcTimeOrder("p.first_published_at")+` DESC,`+utcTimeOrder("p.last_published_at")+` DESC,p.id ASC LIMIT 3`, article.CategoryID, article.ID)
	if err != nil {
		return out, err
	}
	if out.Related, err = loadNewsItems(ctx.Context, pool, related, covers); err != nil {
		return out, err
	}
	if article.RelatedTournamentID != nil {
		t, err := tournaments.GetTournament(ctx.Context, pool, *article.RelatedTournamentID)
		if err != nil {
			return out, err
		}
		if t != nil && t.IsPublic() {
			out.Tournament = &ArticleTournamentOut{
				ID: t.ID, Title: t.Title, Phase: t.Phase(ctx.Now()), StartsAt: t.StartsAt,
				RegistrationOpensAt: t.RegistrationOpensAt, RegistrationClosesAt: t.RegistrationClosesAt,
				CoverImageID: t.CoverImageID, DefaultCoverImageID: media.PickCover(covers, t.ID, 13), SJTUOnly: t.SjtuOnly,
			}
		}
	}
	return out, nil
}

func getHomePinArticles(ctx context.Context, q db.DBTX) ([]*Article, error) {
	return db.QueryAll(ctx, q, scanArticle, `SELECT `+articleColumns+` FROM home_pins hp JOIN pages p ON p.id=hp.article_page_id JOIN articles a ON a.page_id=p.id
		LEFT JOIN article_categories c ON c.id=a.category_id LEFT JOIN users u ON u.id=a.author_id ORDER BY hp.sort_order ASC,hp.article_page_id ASC`)
}

func (s *Service) HomePins(ctx *app.Ctx, publicOnly bool) (HomePinsOut, error) {
	if !publicOnly && (!s.validViewer(ctx.Viewer) || !ctx.Viewer.HasCap(CapArticlesEditAny)) {
		return HomePinsOut{}, api.Forbidden()
	}
	pool := s.store.d.ReadPool()
	all, err := getHomePinArticles(ctx.Context, pool)
	if err != nil {
		return HomePinsOut{}, err
	}
	var articles []*Article
	for _, a := range all {
		if !publicOnly || (a.Live && a.Public) {
			articles = append(articles, a)
		}
	}
	covers, err := media.LoadPool(ctx.Context, pool, "default_cover")
	if err != nil {
		return HomePinsOut{}, err
	}
	items, err := loadNewsItems(ctx.Context, pool, articles, covers)
	return HomePinsOut{Items: items}, err
}

func setHomePins(ctx context.Context, d *db.DB, articleIDs []int64) error {
	if len(articleIDs) > 3 {
		return api.Invalid("首页置顶最多 3 篇文章")
	}
	return d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(txCtx, `DELETE FROM home_pins`); err != nil {
			return err
		}
		for i, id := range articleIDs {
			var live int
			if err := tx.QueryRowContext(txCtx, `SELECT live FROM pages WHERE id=? AND kind='article'`, id).Scan(&live); err != nil {
				return api.Invalid(fmt.Sprintf("文章 ID %d 不存在", id))
			}
			if live != 1 {
				return api.Invalid(fmt.Sprintf("文章 ID %d 尚未发布，不能置顶", id))
			}
			if _, err := tx.ExecContext(txCtx, `INSERT INTO home_pins (article_page_id,sort_order) VALUES (?,?)`, id, i+1); err != nil {
				return err
			}
		}
		return nil
	})
}

type (
	urlSet struct {
		XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []urlEntry
	}
	urlEntry struct {
		XMLName xml.Name `xml:"url"`
		Loc     string   `xml:"loc"`
		LastMod string   `xml:"lastmod,omitempty"`
	}
)

func (s *Service) GenerateSitemap(ctx context.Context, _ time.Time) (string, error) {
	q := s.store.d.ReadPool()
	var urls []urlEntry
	for _, st := range []struct {
		query string
		loc   func(string) string
		args  []any
	}{
		{`SELECT slug,IFNULL(last_published_at,'') FROM pages WHERE kind=? AND live=1 AND is_public=1 ORDER BY id`, func(k string) string { return "/news/" + k + "/" }, []any{KindArticle}},
		{`SELECT slug,IFNULL(last_published_at,'') FROM pages WHERE kind=? AND live=1 AND is_public=1 ORDER BY id`, func(k string) string { return "/" + k + "/" }, []any{KindSitePage}},
		{`SELECT id,updated_at FROM tournaments WHERE status IN ('published','finished') ORDER BY id`, func(k string) string { return "/tournaments/" + k + "/" }, nil},
	} {
		entries, err := db.QueryAll(ctx, q, func(r db.Scanner) (urlEntry, error) {
			var key, mod, lastMod string
			if err := r.Scan(&key, &mod); err != nil {
				return urlEntry{}, err
			}
			for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
				if t, err := time.Parse(layout, mod); err == nil {
					lastMod = t.In(shanghai).Format("2006-01-02")
					break
				}
			}
			return urlEntry{Loc: s.siteURL + st.loc(key), LastMod: lastMod}, nil
		}, st.query, st.args...)
		if err != nil {
			return "", err
		}
		urls = append(urls, entries...)
	}
	out, err := xml.MarshalIndent(urlSet{URLs: urls}, "", "  ")
	if err != nil {
		return "", err
	}
	return xml.Header + string(out) + "\n", nil
}

func (s *Service) GenerateRobots() string {
	if s.testEnvironment {
		return "User-agent: *\nDisallow: /\n"
	}
	return strings.Join([]string{
		"User-agent: *", "Disallow: /admin/", "Disallow: /wagtail/", "Disallow: /me/",
		"Disallow: /accounts/", "Disallow: /_fragments/", "Disallow: /_styleguide/", "Disallow: /search/",
		"Sitemap: " + s.siteURL + "/sitemap.xml", "",
	}, "\n")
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

func (s *Service) AnnounceKind() notify.Kind {
	return notify.Kind{
		Key: notify.KindArticle, Noun: "这篇文章", CanSend: s.canEditAuthor,
		Load: func(ctx context.Context, q db.DBTX, id int64) (*notify.Subject, error) {
			var title string
			var live, scheduled int
			var goLive sql.NullString
			err := q.QueryRowContext(ctx, `SELECT title,live,
				(SELECT schedule.approved_go_live_at FROM page_revisions schedule WHERE schedule.page_id=pages.id AND schedule.approved_go_live_at IS NOT NULL ORDER BY schedule.id DESC LIMIT 1),
				EXISTS(SELECT 1 FROM page_revisions schedule WHERE schedule.page_id=pages.id AND schedule.approved_go_live_at IS NOT NULL)
				FROM pages WHERE id=? AND kind='article'`, id).Scan(&title, &live, &goLive, &scheduled)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			subj := &notify.Subject{Title: title, Live: live == 1}
			if live == 0 && scheduled == 1 {
				subj.GoLiveAt = db.NullTime(goLive)
			}
			return subj, nil
		},
		Letter: func(ctx context.Context, q db.DBTX, id int64, unsubscribe string, _ time.Time) (mail.Letter, error) {
			var title, slug, summary string
			var category sql.NullString
			if err := q.QueryRowContext(ctx, `SELECT p.title,p.slug,a.summary,c.name FROM pages p JOIN articles a ON a.page_id=p.id LEFT JOIN article_categories c ON c.id=a.category_id WHERE p.id=?`, id).
				Scan(&title, &slug, &summary, &category); err != nil {
				return mail.Letter{}, err
			}
			kind := "文章"
			if category.Valid && category.String != "" {
				kind = category.String
			}
			var paras []string
			if summary != "" {
				paras = []string{summary}
			}
			return mail.Letter{
				Subject: kind + "：" + title, Lead: "社团发布了一篇" + kind + "「" + title + "」。",
				Paragraphs: paras, Action: []string{"阅读全文", s.siteURL + "/news/" + slug + "/"},
				Reason: "你收到这封邮件，是因为你在社区开着「活动通知」。", Unsubscribe: unsubscribe,
			}, nil
		},
	}
}
