package comments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

const CapCommentsModerate app.Cap = "comments.moderate"

type Comment struct {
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

type AdminCommentRow struct {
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

type (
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
	Store   struct{ d *db.DB }
	Service struct {
		store *Store
		mod   app.ModerationSink
	}
)

func NewStore(d *db.DB) *Store                        { return &Store{d: d} }
func NewService(store *Store) *Service                { return &Service{store: store} }
func (s *Service) SetModeration(m app.ModerationSink) { s.mod = m }

const commentFromSQL = `SELECT c.id, c.article_id, c.user_id, IFNULL(u.nickname, '已注销用户'),
	c.parent_id, c.reply_to_user_id, IFNULL(ru.nickname, ''),
	c.content, c.is_pinned, c.is_hidden, c.is_deleted, c.like_count, c.version,
	c.created_at, c.updated_at, c.edited_at
	FROM comments c LEFT JOIN users u ON u.id=c.user_id LEFT JOIN users ru ON ru.id=c.reply_to_user_id `

func scanComment(row db.Scanner) (*Comment, error) {
	var c Comment
	var uid, pid, ruid sql.NullInt64
	var pin, hide, del int
	var created, updated string
	var edited sql.NullString
	if err := row.Scan(&c.ID, &c.ArticleID, &uid, &c.AuthorName, &pid, &ruid, &c.ReplyToUserName,
		&c.Content, &pin, &hide, &del, &c.LikeCount, &c.Version, &created, &updated, &edited); err != nil {
		return nil, err
	}
	c.UserID, c.ParentID, c.ReplyToUserID = db.NullInt64(uid), db.NullInt64(pid), db.NullInt64(ruid)
	c.IsPinned, c.IsHidden, c.IsDeleted = pin == 1, hide == 1, del == 1
	if c.IsDeleted {
		c.Content = "[该评论已删除]"
	}
	c.CreatedAt, c.UpdatedAt = db.MustTime(created), db.MustTime(updated)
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
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func rootVisibility(isMod bool) string {
	if isMod {
		return ` AND (c.is_deleted=0 OR EXISTS (SELECT 1 FROM comments r WHERE r.parent_id=c.id AND r.is_deleted=0))`
	}
	return ` AND ((c.is_hidden=0 AND c.is_deleted=0) OR EXISTS (SELECT 1 FROM comments r WHERE r.parent_id=c.id AND r.is_hidden=0 AND r.is_deleted=0))`
}

func (s *Store) CountRoots(ctx context.Context, articleID int64, isMod bool) (int, error) {
	var total int
	err := s.d.ReadPool().QueryRowContext(ctx, `SELECT COUNT(*) FROM comments c WHERE c.article_id=? AND c.parent_id IS NULL`+rootVisibility(isMod), articleID).Scan(&total)
	return total, err
}

func requireArticle(ctx context.Context, q db.DBTX, articleID int64, mustOpen bool) error {
	var enabled int
	err := q.QueryRowContext(ctx, `SELECT a.comments_enabled FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.id=? AND p.kind='article' AND p.live=1 AND p.is_public=1`, articleID).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return api.NotFound("文章不存在或未发布")
	}
	if err == nil && mustOpen && enabled != 1 {
		return api.Invalid("文章已关闭评论")
	}
	return err
}

func (s *Service) isMod(v *app.Viewer) bool {
	return v != nil && !v.Disabled && v.ID > 0 && (v.Superuser || v.HasCap(CapCommentsModerate))
}

func (s *Service) submitModeration(ctx *app.Ctx, c *Comment) {
	if s.mod != nil && c != nil {
		if err := s.mod.Submit(ctx.Context, "comment", c.ID, "body", c.Content, fmt.Sprintf("/news/%d/#comment-%d", c.ArticleID, c.ID), ctx.Viewer.ID); err != nil {
			slog.Warn("评论送审失败", "id", c.ID, "err", err.Error())
		}
	}
}

func validateBody(ctx *app.Ctx, raw string) (string, error) {
	if ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return "", api.Unauthorized("要先登录")
	}
	if !ctx.Viewer.CanUse("article_comment") {
		return "", api.Forbidden()
	}
	content := strings.TrimSpace(raw)
	if content == "" || utf8.RuneCountInString(content) > 500 {
		if content == "" {
			return "", api.Invalid("评论内容不能为空")
		}
		return "", api.Invalid("评论内容最多 500 字")
	}
	return content, nil
}

func (s *Service) CreateComment(ctx *app.Ctx, in CreateCommentInput) (*Comment, error) {
	content, err := validateBody(ctx, in.Content)
	if err != nil {
		return nil, err
	}
	var newID int64
	now := time.Now().UTC().Format(time.RFC3339Nano)
	err = s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := requireArticle(txCtx, tx, in.ArticleID, true); err != nil {
			return err
		}
		var parentID, replyToUserID *int64
		if in.ParentID != nil && *in.ParentID > 0 {
			parent, err := getComment(txCtx, tx, *in.ParentID)
			if err != nil {
				return err
			}
			if parent == nil || parent.ArticleID != in.ArticleID {
				return api.Invalid("所回复的评论不存在")
			}
			if parent.IsDeleted || parent.IsHidden {
				return api.Invalid("所回复的评论已被删除或隐藏，无法回复")
			}
			replyToUserID = parent.UserID
			if parent.ParentID != nil {
				parentID = parent.ParentID
			} else {
				pid := parent.ID
				parentID = &pid
			}
		}
		res, err := tx.ExecContext(txCtx, `INSERT INTO comments (article_id,user_id,parent_id,reply_to_user_id,content,is_pinned,is_hidden,is_deleted,like_count,version,created_at,updated_at) VALUES (?,?,?,?,?,0,0,0,0,1,?,?)`,
			in.ArticleID, ctx.Viewer.ID, parentID, replyToUserID, content, now, now)
		if err == nil {
			newID, err = res.LastInsertId()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	created, err := getComment(ctx.Context, s.store.d.ReadPool(), newID)
	if err == nil {
		s.submitModeration(ctx, created)
	}
	return created, err
}

func (s *Service) EditComment(ctx *app.Ctx, id int64, in EditCommentInput) (*Comment, error) {
	content, err := validateBody(ctx, in.Content)
	if err != nil {
		return nil, err
	}
	var unchanged *Comment
	now := time.Now().UTC().Format(time.RFC3339Nano)
	err = s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		comment, err := getComment(txCtx, tx, id)
		if err != nil || comment == nil {
			if err == nil {
				err = api.NotFound("评论不存在")
			}
			return err
		}
		if err := requireArticle(txCtx, tx, comment.ArticleID, false); err != nil {
			return err
		}
		if comment.UserID == nil || *comment.UserID != ctx.Viewer.ID {
			return api.Forbidden()
		}
		if err := requireArticle(txCtx, tx, comment.ArticleID, true); err != nil {
			return err
		}
		if !comment.IsHidden && !comment.IsDeleted && content == comment.Content {
			unchanged = comment
			return nil
		}
		res, err := tx.ExecContext(txCtx, `UPDATE comments SET content=?,version=version+1,updated_at=?,edited_at=? WHERE id=? AND user_id=? AND is_deleted=0 AND is_hidden=0`, content, now, now, id, ctx.Viewer.ID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return api.Invalid("评论无法编辑或已被隐藏/删除")
			}
		}
		return err
	})
	if err != nil || unchanged != nil {
		return unchanged, err
	}
	edited, err := getComment(ctx.Context, s.store.d.ReadPool(), id)
	if err == nil {
		s.submitModeration(ctx, edited)
	}
	return edited, err
}

func (s *Service) DeleteComment(ctx *app.Ctx, id int64) error {
	if ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return api.Unauthorized("要先登录")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		c, err := getComment(txCtx, tx, id)
		if err != nil || c == nil {
			if err == nil {
				err = api.NotFound("评论不存在")
			}
			return err
		}
		if err := requireArticle(txCtx, tx, c.ArticleID, false); err != nil {
			return err
		}
		if c.UserID == nil || *c.UserID != ctx.Viewer.ID {
			return api.Forbidden()
		}
		if c.IsHidden {
			return api.Invalid("评论已被管理员隐藏，作者无法删除")
		}
		res, err := tx.ExecContext(txCtx, `UPDATE comments SET is_deleted=1,content='',is_pinned=0,version=version+1,updated_at=? WHERE id=? AND user_id=? AND is_hidden=0 AND is_deleted=0`, now, id, ctx.Viewer.ID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return api.Invalid("评论不存在、已删除或已被管理员隐藏")
			}
		}
		return err
	})
}

func (s *Service) SetHidden(ctx *app.Ctx, id int64, hidden bool) error {
	if !s.isMod(ctx.Viewer) {
		return api.Forbidden()
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		c, err := getComment(txCtx, tx, id)
		if err != nil || c == nil {
			if err == nil {
				err = api.NotFound("评论不存在")
			}
			return err
		}
		if err := requireArticle(txCtx, tx, c.ArticleID, false); err != nil {
			return err
		}
		q := `UPDATE comments SET is_hidden=?,version=version+1,updated_at=? WHERE id=?`
		if hidden {
			q = `UPDATE comments SET is_hidden=?,is_pinned=0,version=version+1,updated_at=? WHERE id=?`
		}
		_, err = tx.ExecContext(txCtx, q, db.BoolInt(hidden), now, id)
		return err
	})
}

func (s *Service) SetPinned(ctx *app.Ctx, articleID, commentID int64, pinned bool) error {
	if !s.isMod(ctx.Viewer) {
		return api.Forbidden()
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		c, err := getComment(txCtx, tx, commentID)
		if err != nil || c == nil || c.ArticleID != articleID {
			if err == nil {
				err = api.NotFound("评论不存在")
			}
			return err
		}
		if err := requireArticle(txCtx, tx, c.ArticleID, false); err != nil {
			return err
		}
		if !pinned {
			_, err = tx.ExecContext(txCtx, `UPDATE comments SET is_pinned=0,version=version+1,updated_at=? WHERE id=? AND article_id=?`, now, commentID, articleID)
			return err
		}
		if _, err = tx.ExecContext(txCtx, `UPDATE comments SET is_pinned=0 WHERE article_id=? AND is_pinned=1`, articleID); err != nil {
			return err
		}
		res, err := tx.ExecContext(txCtx, `UPDATE comments SET is_pinned=1,version=version+1,updated_at=? WHERE id=? AND article_id=? AND parent_id IS NULL AND is_hidden=0 AND is_deleted=0`, now, commentID, articleID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return api.Invalid("只能置顶未隐藏、未删除的顶层评论")
			}
		}
		return err
	})
}

func (s *Service) ToggleLike(ctx *app.Ctx, commentID int64) (bool, int, error) {
	if ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return false, 0, api.Unauthorized("要先登录")
	}
	var isLiked bool
	var count int
	now := time.Now().UTC().Format(time.RFC3339Nano)
	err := s.store.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		c, err := getComment(txCtx, tx, commentID)
		if err != nil || c == nil {
			if err == nil {
				err = api.NotFound("评论不存在")
			}
			return err
		}
		if err := requireArticle(txCtx, tx, c.ArticleID, false); err != nil {
			return err
		}
		if c.IsHidden || c.IsDeleted {
			return api.NotFound("评论不存在或已不可见")
		}
		var exists int
		_ = tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM comment_likes WHERE comment_id=? AND user_id=?`, commentID, ctx.Viewer.ID).Scan(&exists)
		st := tx.Step(txCtx)
		if exists > 0 {
			st.Exec(`DELETE FROM comment_likes WHERE comment_id=? AND user_id=?`, commentID, ctx.Viewer.ID)
			st.Exec(`UPDATE comments SET like_count=MAX(0,like_count-1) WHERE id=?`, commentID)
		} else {
			st.Exec(`INSERT INTO comment_likes (comment_id,user_id,created_at) VALUES (?,?,?)`, commentID, ctx.Viewer.ID, now)
			st.Exec(`UPDATE comments SET like_count=like_count+1 WHERE id=?`, commentID)
			isLiked = true
		}
		if st.Err != nil {
			return st.Err
		}
		return tx.QueryRowContext(txCtx, `SELECT like_count FROM comments WHERE id=?`, commentID).Scan(&count)
	})
	return isLiked, count, err
}

func (s *Service) ListComments(ctx *app.Ctx, articleID int64, in ListCommentsInput) (*ListCommentsResult, error) {
	pool := s.store.d.ReadPool()
	if err := requireArticle(ctx.Context, pool, articleID, false); err != nil {
		return nil, err
	}
	page, pageSize := max(in.Page, 1), in.PageSize
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	isMod := s.isMod(ctx.Viewer)
	where := "WHERE c.article_id=? AND c.parent_id IS NULL" + rootVisibility(isMod)
	var total int
	if err := pool.QueryRowContext(ctx.Context, `SELECT COUNT(*) FROM comments c `+where, articleID).Scan(&total); err != nil {
		return nil, err
	}
	order := " ORDER BY c.is_pinned DESC, c.id DESC"
	if in.SortBy == "top" {
		order = " ORDER BY c.is_pinned DESC, c.like_count DESC, (SELECT COUNT(*) FROM comments sub WHERE sub.parent_id=c.id) DESC, c.id DESC"
	}
	roots, err := db.QueryAll(ctx.Context, pool, func(r db.Scanner) (*Comment, error) {
		c, err := scanComment(r)
		if err == nil && !isMod && (c.IsDeleted || c.IsHidden) {
			c.IsTombstone = true
			if !c.IsDeleted {
				c.Content = "[该评论已隐藏]"
			}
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
	repliesMap := map[int64][]*Comment{}
	allIDs := append([]int64{}, rootIDs...)
	if len(rootIDs) > 0 {
		ph, args := db.InClause(rootIDs)
		rw := "WHERE c.parent_id IN (" + ph + ") AND c.is_deleted=0"
		if !isMod {
			rw += " AND c.is_hidden=0"
		}
		reps, err := db.QueryAll(ctx.Context, pool, scanComment, commentFromSQL+rw+` ORDER BY c.id ASC`, args...)
		if err != nil {
			return nil, err
		}
		for _, rep := range reps {
			if rep.ParentID != nil {
				repliesMap[*rep.ParentID] = append(repliesMap[*rep.ParentID], rep)
				allIDs = append(allIDs, rep.ID)
			}
		}
	}
	myLikes := map[int64]bool{}
	if ctx.Viewer != nil && ctx.Viewer.ID > 0 && len(allIDs) > 0 {
		ph, args := db.InClause(allIDs)
		ids, _ := db.QueryAll(ctx.Context, pool, func(r db.Scanner) (int64, error) {
			var cid int64
			return cid, r.Scan(&cid)
		}, `SELECT comment_id FROM comment_likes WHERE user_id=? AND comment_id IN (`+ph+`)`, append([]any{ctx.Viewer.ID}, args...)...)
		for _, cid := range ids {
			myLikes[cid] = true
		}
	}
	for _, r := range roots {
		r.LikedByMe = myLikes[r.ID]
		reps := repliesMap[r.ID]
		r.ReplyCount, r.Replies = len(reps), reps
		for _, rep := range reps {
			rep.LikedByMe = myLikes[rep.ID]
		}
	}
	return &ListCommentsResult{Total: total, Page: page, PageSize: pageSize, Comments: roots}, nil
}

func (s *Service) ListAdminComments(ctx *app.Ctx, q string, hidden, pinned *bool, page, pageSize int) ([]AdminCommentRow, int, error) {
	if !s.isMod(ctx.Viewer) {
		return nil, 0, api.Forbidden()
	}
	if pageSize < 1 {
		pageSize = 50
	}
	page, pageSize = max(page, 1), min(pageSize, 100)
	var where []string
	var args []any
	if q = strings.TrimSpace(q); q != "" {
		where, args = append(where, "c.content LIKE ?"), append(args, "%"+q+"%")
	}
	if hidden != nil {
		where, args = append(where, "c.is_hidden=?"), append(args, db.BoolInt(*hidden))
	}
	if pinned != nil {
		where, args = append(where, "c.is_pinned=?"), append(args, db.BoolInt(*pinned))
	}
	wc := ""
	if len(where) > 0 {
		wc = "WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := s.store.d.ReadPool().QueryRowContext(ctx.Context, "SELECT COUNT(*) FROM comments c "+wc, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := db.QueryAll(ctx.Context, s.store.d.ReadPool(), func(r db.Scanner) (AdminCommentRow, error) {
		var row AdminCommentRow
		var atStr string
		var pin, hide, del int
		err := r.Scan(&row.ID, &row.ArticleID, &row.ArticleTitle, &row.ArticleSlug, &row.AuthorID, &row.AuthorName,
			&row.Content, &pin, &hide, &del, &row.LikeCount, &atStr, &row.IsTopLevel)
		row.IsPinned, row.IsHidden, row.IsDeleted = pin != 0, hide != 0, del != 0
		if row.CreatedAt, _ = db.ParseUTC(atStr); row.CreatedAt.IsZero() {
			row.CreatedAt, _ = time.Parse(time.RFC3339Nano, atStr)
		}
		return row, err
	}, `SELECT c.id,c.article_id,COALESCE(p.title,''),COALESCE(p.slug,''),COALESCE(c.user_id,0),COALESCE(u.nickname,''),
		c.content,c.is_pinned,c.is_hidden,c.is_deleted,c.like_count,c.created_at,c.parent_id IS NULL
		FROM comments c LEFT JOIN pages p ON p.id=c.article_id LEFT JOIN users u ON u.id=c.user_id `+wc+` ORDER BY c.id DESC LIMIT ? OFFSET ?`,
		append(args, pageSize, (page-1)*pageSize)...)
	return items, total, err
}
