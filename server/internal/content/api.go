package content

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/comments"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/markdown"
)

type Module struct {
	svc               *Service
	previewResolver   api.ViewerResolver
	previewStylesheet string
	previews          contentPreviewCache
	comments          *comments.Service
}

func NewModule(svc *Service) *Module                    { return &Module{svc: svc} }
func (m *Module) SetComments(service *comments.Service) { m.comments = service }

type (
	idIn struct {
		ID api.ID `path:"id"`
	}
	okOut struct {
		Result string `json:"result"`
	}
	catWrap struct {
		Category *Category `json:"category"`
	}
)

func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/admin/articles/new", api.Cap("admin.enter"), func(ctx *app.Ctx, _ struct{}) (AdminArticleDetailOut, error) {
		if !ctx.Viewer.CanUse("article_submit") {
			return AdminArticleDetailOut{}, api.Forbidden()
		}
		return m.editorProjection(ctx, nil)
	}, api.Nav("content", "articles"))
	api.Get(r, "/api/admin/articles/{id}/revisions", api.Cap("admin.enter"), func(ctx *app.Ctx, in idIn) (ArticleRevisionListOut, error) {
		return m.articleRevisions(ctx, int64(in.ID))
	}, api.Nav("content", "articles"))
	api.Get(r, "/api/admin/articles/{id}/revisions/{revision}", api.Cap("admin.enter"), m.articleRevision, api.Nav("content", "articles"))
	api.Post(r, "/api/admin/articles/{id}/revisions/{revision}/restore", api.Cap("admin.enter"), func(ctx *app.Ctx, in struct {
		ID          api.ID `path:"id"`
		Revision    api.ID `path:"revision"`
		BaseVersion int64  `json:"base_version"`
	}) (struct {
		Version int64 `json:"version"`
	}, error) {
		v, err := m.restoreRevision(ctx, in.ID, in.Revision, in.BaseVersion)
		return struct {
			Version int64 `json:"version"`
		}{Version: v}, err
	}, api.Nav("content", "articles"), api.NoLimit("恢复已有修订为草稿"))
	api.Post(r, "/api/admin/markdown/preview", api.Cap("admin.enter"), func(ctx *app.Ctx, in struct {
		BodyMD string `json:"body_md"`
	}) (struct {
		PreviewURL string `json:"preview_url"`
	}, error) {
		u, err := m.markdownPreview(ctx, in.BodyMD)
		return struct {
			PreviewURL string `json:"preview_url"`
		}{PreviewURL: u}, err
	}, api.Nav("content", "articles"), api.NoLimit("预览缓存有总量和正文大小限制"))
	api.Raw(r, http.MethodGet, "/api/admin/previews/{token}", nil, m.serveMarkdownPreview)
	api.Raw(r, http.MethodGet, "/api/admin/articles/{id}/preview", nil, m.serveArticlePreview)
	api.Get(r, "/api/admin/articles/{id}/preview-page", api.Cap("admin.enter"), func(ctx *app.Ctx, in struct {
		ID       api.ID `path:"id"`
		Sort     string `query:"sort"`
		Comments int    `query:"comments"`
	}) (NewsDetailOut, error) {
		return m.articlePreviewPage(ctx, in.ID, in.Sort, in.Comments)
	}, api.Nav("content", "articles"))
	api.Get(r, "/api/admin/pages", api.Cap(CapSitePagesManage), m.listSiteParts, api.Nav("content", "pages"))
	api.Get(r, "/api/admin/pages/{id}", api.Cap(CapSitePagesManage), func(ctx *app.Ctx, in idIn) (PlainPageDetail, error) {
		out, err := readPlainPageRow(ctx.Context, m.svc.store.d.ReadPool(), int64(in.ID))
		if err != nil {
			return out, err
		}
		out.BodyHTML, _, err = markdown.Render(out.Draft.BodyMD, m.svc.siteURL, nil)
		return out, err
	}, api.Nav("content", "pages"))
	api.Patch(r, "/api/admin/pages/{id}", api.Cap(CapSitePagesManage), func(ctx *app.Ctx, in struct {
		ID          api.ID         `path:"id"`
		BaseVersion int64          `json:"base_version"`
		Changes     map[string]any `json:"changes"`
	}) (PlainPagePatchOut, error) {
		return m.patchPlainPage(ctx, int64(in.ID), in.BaseVersion, in.Changes)
	}, api.Nav("content", "pages"), api.NoLimit("普通页自动保存由客户端防抖"))
	api.Post(r, "/api/admin/pages/{id}/publish", api.Cap(CapSitePagesManage), func(ctx *app.Ctx, in struct {
		ID          api.ID `path:"id"`
		BaseVersion int64  `json:"base_version"`
	}) (struct {
		Page    PlainPageItem `json:"page"`
		Version int64         `json:"version"`
	}, error) {
		p, v, err := m.publishPlainPage(ctx, int64(in.ID), in.BaseVersion)
		return struct {
			Page    PlainPageItem `json:"page"`
			Version int64         `json:"version"`
		}{Page: p, Version: v}, err
	}, api.Nav("content", "pages"), api.NoLimit("发布网站页面"))
	api.Raw(r, http.MethodGet, "/api/admin/pages/{id}/preview", nil, m.servePlainPagePreview)
	api.Get(r, "/api/admin/home-pins/draft", api.Cap(CapSitePagesManage), m.readHomeDraft, api.Nav("content", "pages"))
	api.Patch(r, "/api/admin/home-pins/draft", api.Cap(CapSitePagesManage), m.patchHomeDraft, api.Nav("content", "pages"), api.NoLimit("首页置顶自动保存由客户端防抖"))
	api.Post(r, "/api/admin/home-pins/publish", api.Cap(CapSitePagesManage), m.publishHomeDraft, api.Nav("content", "pages"), api.NoLimit("发布首页置顶"))
	api.Raw(r, http.MethodGet, "/api/admin/home-pins/preview", nil, m.serveHomePreview)
	api.Get(r, "/api/admin/news-intro", api.Cap(CapSitePagesManage), m.readNewsDraft, api.Nav("content", "pages"))
	api.Patch(r, "/api/admin/news-intro", api.Cap(CapSitePagesManage), m.patchNewsDraft, api.Nav("content", "pages"), api.NoLimit("资讯栏目介绍自动保存由客户端防抖"))
	api.Post(r, "/api/admin/news-intro/publish", api.Cap(CapSitePagesManage), m.publishNewsDraft, api.Nav("content", "pages"), api.NoLimit("发布资讯栏目介绍"))
	api.Raw(r, http.MethodGet, "/api/admin/news-intro/preview", nil, m.serveNewsPreview)

	api.Raw(r, http.MethodGet, "/sitemap.xml", nil, m.ServeSitemap)
	api.Raw(r, http.MethodGet, "/robots.txt", nil, m.ServeRobots)
	api.Get(r, "/api/page/home", api.Public, func(ctx *app.Ctx, _ struct{}) (*HomePageOut, error) { return m.svc.HomePage(ctx) })
	api.Get(r, "/api/page/styleguide", api.Cap("admin.enter"), func(ctx *app.Ctx, _ struct{}) (struct {
		ImageID *int64 `json:"image_id"`
	}, error) {
		var id int64
		err := m.svc.store.d.ReadPool().QueryRowContext(ctx.Context, `SELECT a.cover_image_id FROM articles a JOIN pages p ON p.id=a.page_id WHERE p.live=1 AND p.is_public=1 AND a.cover_image_id IS NOT NULL ORDER BY p.id LIMIT 1`).Scan(&id)
		if err == sql.ErrNoRows {
			return struct {
				ImageID *int64 `json:"image_id"`
			}{}, nil
		}
		return struct {
			ImageID *int64 `json:"image_id"`
		}{ImageID: &id}, err
	})
	api.Get(r, "/api/page/news", api.Public, func(ctx *app.Ctx, in NewsListIn) (NewsListOut, error) { return m.svc.NewsPage(ctx, in) })
	api.Get(r, "/api/page/news/{slug}", api.Public, func(ctx *app.Ctx, in struct {
		Slug     string `path:"slug"`
		Sort     string `query:"sort"`
		Comments int    `query:"comments"`
	}) (NewsDetailOut, error) {
		out, err := m.svc.ArticlePage(ctx, in.Slug)
		if err == nil && m.comments != nil {
			out.Thread, err = m.comments.ListComments(ctx, out.ID, comments.ListCommentsInput{SortBy: in.Sort, Page: in.Comments, PageSize: 20})
		}
		return out, err
	})
	api.Get(r, "/api/page/{slug}", api.Public, func(ctx *app.Ctx, in struct {
		Slug string `path:"slug"`
	}) (struct {
		Slug              string     `json:"slug"`
		Title             string     `json:"title"`
		BodyHTML          string     `json:"body_html"`
		SeoTitle          string     `json:"seo_title"`
		SearchDescription string     `json:"search_description"`
		LastPublishedAt   *time.Time `json:"last_published_at"`
	}, error) {
		sp, err := getSitePageBySlug(ctx.Context, m.svc.store.d.ReadPool(), in.Slug)
		if err != nil || sp == nil || !sp.Live || !sp.Public {
			if err == nil {
				err = api.NotFound("页面不存在")
			}
			return struct {
				Slug              string     `json:"slug"`
				Title             string     `json:"title"`
				BodyHTML          string     `json:"body_html"`
				SeoTitle          string     `json:"seo_title"`
				SearchDescription string     `json:"search_description"`
				LastPublishedAt   *time.Time `json:"last_published_at"`
			}{}, err
		}
		return struct {
			Slug              string     `json:"slug"`
			Title             string     `json:"title"`
			BodyHTML          string     `json:"body_html"`
			SeoTitle          string     `json:"seo_title"`
			SearchDescription string     `json:"search_description"`
			LastPublishedAt   *time.Time `json:"last_published_at"`
		}{Slug: sp.Slug, Title: sp.Title, BodyHTML: sp.BodyHTML, SeoTitle: sp.SeoTitle, SearchDescription: sp.SearchDescription, LastPublishedAt: sp.LastPublishedAt}, nil
	})
	api.Get(r, "/api/home-pins", api.Public, func(ctx *app.Ctx, _ struct{}) (HomePinsOut, error) { return m.svc.HomePins(ctx, true) })

	api.Post(r, "/api/articles", api.Member, func(ctx *app.Ctx, in CreateDraftInput) (CreateDraftResult, error) {
		res, err := m.svc.CreateDraft(ctx, in)
		if err != nil {
			return CreateDraftResult{}, err
		}
		return *res, nil
	}, api.NoLimit("创建草稿无需限流"))
	api.Patch(r, "/api/articles/{id}", api.Member, func(ctx *app.Ctx, in struct {
		ID          api.ID         `path:"id"`
		BaseVersion int64          `json:"base_version"`
		Changes     map[string]any `json:"changes"`
	}) (SaveDraftResult, error) {
		res, err := m.svc.SaveDraft(ctx, int64(in.ID), SaveDraftInput{BaseVersion: in.BaseVersion, Changes: in.Changes})
		if err != nil {
			return SaveDraftResult{}, err
		}
		return *res, nil
	}, api.NoLimit("自动保存由防抖控制"))
	api.Post(r, "/api/articles/{id}/publish", api.Member, func(ctx *app.Ctx, in struct {
		ID          api.ID `path:"id"`
		BaseVersion int64  `json:"base_version"`
	}) (struct {
		Article *Article `json:"article"`
	}, error) {
		a, err := m.svc.Publish(ctx, int64(in.ID), PublishInput{BaseVersion: in.BaseVersion})
		return struct {
			Article *Article `json:"article"`
		}{Article: a}, err
	}, api.NoLimit("发布文章无需限流"))
	api.Post(r, "/api/articles/{id}/unpublish", api.Member, func(ctx *app.Ctx, in idIn) (okOut, error) {
		return okOut{Result: "ok"}, m.svc.Unpublish(ctx, int64(in.ID))
	}, api.NoLimit("撤下文章无需限流"))
	api.Delete(r, "/api/articles/{id}", api.Member, func(ctx *app.Ctx, in idIn) (okOut, error) {
		return okOut{Result: "ok"}, m.svc.Delete(ctx, int64(in.ID))
	}, api.NoLimit("删除文章无需限流"))

	api.Get(r, "/api/admin/articles", api.Cap("admin.enter"), func(ctx *app.Ctx, in AdminListArticlesIn) (AdminListArticlesOut, error) {
		out, err := m.listEditableArticles(ctx, in)
		if err != nil {
			return out, err
		}
		choices, err := listCategories(ctx.Context, m.svc.store.d.ReadPool())
		for _, c := range choices {
			out.Categories = append(out.Categories, ArticleCategoryChoice{ID: c.ID, Name: c.Name, AllowSubmission: c.AllowSubmission})
		}
		return out, err
	}, api.Nav("content", "articles"))
	api.Get(r, "/api/admin/articles/{id}", api.Cap("admin.enter"), func(ctx *app.Ctx, in idIn) (AdminArticleDetailOut, error) {
		a, err := m.authorizedArticle(ctx, int64(in.ID))
		if err != nil {
			return AdminArticleDetailOut{}, err
		}
		return m.editorProjection(ctx, a)
	}, api.Nav("content", "article_edit"))

	api.Get(r, "/api/admin/categories", api.Cap(CapCategoriesManage), func(ctx *app.Ctx, _ struct{}) (struct {
		Items []*Category `json:"items"`
	}, error) {
		cats, err := listCategories(ctx.Context, m.svc.store.d.ReadPool())
		return struct {
			Items []*Category `json:"items"`
		}{Items: cats}, err
	}, api.Nav("content", "categories"))
	api.Post(r, "/api/admin/categories", api.Cap(CapCategoriesManage), func(ctx *app.Ctx, in struct {
		Name            string `json:"name"`
		Slug            string `json:"slug"`
		Description     string `json:"description"`
		SortOrder       int    `json:"sort_order"`
		AllowSubmission bool   `json:"allow_submission"`
	}) (catWrap, error) {
		c := &Category{Name: in.Name, Slug: in.Slug, Description: in.Description, SortOrder: in.SortOrder, AllowSubmission: in.AllowSubmission}
		return catWrap{Category: c}, createCategory(ctx.Context, m.svc.store.d, c)
	}, api.NoLimit("创建分类无需限流"))
	api.Patch(r, "/api/admin/categories/{id}", api.Cap(CapCategoriesManage), func(ctx *app.Ctx, in struct {
		ID              api.ID `path:"id"`
		Name            string `json:"name"`
		Slug            string `json:"slug"`
		Description     string `json:"description"`
		SortOrder       int    `json:"sort_order"`
		AllowSubmission bool   `json:"allow_submission"`
		Version         int64  `json:"version"`
	}) (catWrap, error) {
		c := &Category{ID: int64(in.ID), Name: in.Name, Slug: in.Slug, Description: in.Description, SortOrder: in.SortOrder, AllowSubmission: in.AllowSubmission, Version: in.Version}
		return catWrap{Category: c}, updateCategory(ctx.Context, m.svc.store.d, c)
	}, api.NoLimit("修改分类无需限流"))
	api.Delete(r, "/api/admin/categories/{id}", api.Cap(CapCategoriesManage), func(ctx *app.Ctx, in idIn) (okOut, error) {
		return okOut{Result: "ok"}, deleteCategory(ctx.Context, m.svc.store.d, int64(in.ID))
	}, api.NoLimit("删除分类无需限流"))

	api.Get(r, "/api/admin/home-pins", api.Cap(CapArticlesEditAny), func(ctx *app.Ctx, _ struct{}) (HomePinsOut, error) {
		return m.svc.HomePins(ctx, false)
	}, api.Nav("content", "home_pins"))
	api.Put(r, "/api/admin/home-pins", api.Cap(CapArticlesEditAny), func(ctx *app.Ctx, in struct {
		ArticleIDs []int64 `json:"article_ids"`
	}) (okOut, error) {
		return okOut{Result: "ok"}, setHomePins(ctx.Context, m.svc.store.d, in.ArticleIDs)
	}, api.NoLimit("设置置顶无需限流"))
}
