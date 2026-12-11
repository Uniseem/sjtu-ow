package comments

import (
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
)

type Module struct{ svc *Service }

func NewModule(svc *Service) *Module { return &Module{svc: svc} }

type idIn struct {
	ID api.ID `path:"id"`
}
type okOut struct {
	Result string `json:"result"`
}
type commentOut struct {
	Comment *Comment `json:"comment"`
}

func (m *Module) Routes(r *api.Registry) {
	api.Get(r, "/api/articles/{id}/comments", api.Public, func(ctx *app.Ctx, in struct {
		ID       api.ID `path:"id"`
		Sort     string `query:"sort"`
		Page     int    `query:"page"`
		PageSize int    `query:"page_size"`
	}) (ListCommentsResult, error) {
		res, err := m.svc.ListComments(ctx, int64(in.ID), ListCommentsInput{SortBy: in.Sort, Page: in.Page, PageSize: in.PageSize})
		if err != nil {
			return ListCommentsResult{}, err
		}
		return *res, nil
	})
	api.Post(r, "/api/articles/{id}/comments", api.Member, func(ctx *app.Ctx, in struct {
		ID       api.ID `path:"id"`
		ParentID *int64 `json:"parent_id,omitempty"`
		Content  string `json:"content"`
	}) (commentOut, error) {
		c, err := m.svc.CreateComment(ctx, CreateCommentInput{ArticleID: int64(in.ID), ParentID: in.ParentID, Content: in.Content})
		return commentOut{Comment: c}, err
	}, api.Limit(ratelimit.CommentCreateMinute, ratelimit.CommentCreateDaily))
	api.Patch(r, "/api/comments/{id}", api.Member, func(ctx *app.Ctx, in struct {
		ID      api.ID `path:"id"`
		Content string `json:"content"`
	}) (commentOut, error) {
		c, err := m.svc.EditComment(ctx, int64(in.ID), EditCommentInput{Content: in.Content})
		return commentOut{Comment: c}, err
	}, api.Limit(ratelimit.CommentCreateMinute, ratelimit.CommentCreateDaily))
	api.Delete(r, "/api/comments/{id}", api.Member, func(ctx *app.Ctx, in idIn) (okOut, error) {
		return okOut{Result: "ok"}, m.svc.DeleteComment(ctx, int64(in.ID))
	}, api.NoLimit("删除评论无需限流"))
	api.Post(r, "/api/comments/{id}/like", api.Member, func(ctx *app.Ctx, in idIn) (struct {
		Liked     bool `json:"liked"`
		LikeCount int  `json:"like_count"`
	}, error) {
		liked, count, err := m.svc.ToggleLike(ctx, int64(in.ID))
		return struct {
			Liked     bool `json:"liked"`
			LikeCount int  `json:"like_count"`
		}{Liked: liked, LikeCount: count}, err
	}, api.Limit(ratelimit.CommentVote))
	api.Post(r, "/api/comments/{id}/hide", api.Cap(CapCommentsModerate), func(ctx *app.Ctx, in struct {
		ID     api.ID `path:"id"`
		Hidden bool   `json:"hidden"`
	}) (okOut, error) {
		return okOut{Result: "ok"}, m.svc.SetHidden(ctx, int64(in.ID), in.Hidden)
	}, api.NoLimit("管理员隐藏评论无需限流"))
	api.Post(r, "/api/comments/{id}/pin", api.Cap(CapCommentsModerate), func(ctx *app.Ctx, in struct {
		ID        api.ID `path:"id"`
		ArticleID int64  `json:"article_id"`
		Pinned    bool   `json:"pinned"`
	}) (okOut, error) {
		return okOut{Result: "ok"}, m.svc.SetPinned(ctx, in.ArticleID, int64(in.ID), in.Pinned)
	}, api.NoLimit("管理员置顶评论无需限流"))
	api.Get(r, "/api/admin/comments", api.Cap(CapCommentsModerate), func(ctx *app.Ctx, in struct {
		Q        string `query:"q"`
		Hidden   *bool  `query:"hidden"`
		Pinned   *bool  `query:"pinned"`
		Page     int    `query:"page"`
		PageSize int    `query:"page_size"`
	}) (struct {
		Items    []AdminCommentRow `json:"items"`
		Total    int               `json:"total"`
		Page     int               `json:"page"`
		PageSize int               `json:"page_size"`
	}, error) {
		page, ps := max(in.Page, 1), in.PageSize
		if ps < 1 {
			ps = 50
		}
		items, total, err := m.svc.ListAdminComments(ctx, in.Q, in.Hidden, in.Pinned, page, ps)
		return struct {
			Items    []AdminCommentRow `json:"items"`
			Total    int               `json:"total"`
			Page     int               `json:"page"`
			PageSize int               `json:"page_size"`
		}{Items: items, Total: total, Page: page, PageSize: ps}, err
	}, api.Nav("review", "comments"))
}
