package search

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func newTestDB(t *testing.T) *db.DB {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test_search.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestSearchServiceAndMembers(t *testing.T) {
	d := newTestDB(t)
	ctx := context.Background()
	svc := NewService(d)

	if emptyRes, err := svc.Search(ctx, "   "); err != nil || len(emptyRes.Articles) != 0 {
		t.Fatalf("空查询应当返回空结果: %+v", emptyRes)
	}
	if longRes, err := svc.Search(ctx, strings.Repeat("词", 51)); err != nil || longRes.Query != strings.Repeat("词", 50) {
		t.Fatalf("超长查询未截断: %+v, %v", longRes, err)
	}

	now := "2026-10-09T00:00:00.000000Z"
	if err := d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(txCtx, `INSERT INTO article_categories (id, name, slug, created_at, updated_at) VALUES (1, '社团公告', 'notices', ?, ?)`, now, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `INSERT INTO pages (id, kind, slug, title, live, first_published_at, created_at, updated_at) VALUES (101, 'article', 'ow-cup', '守望先锋高校赛', 1, ?, ?, ?)`, now, now, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `INSERT INTO articles (page_id, category_id, summary, body_plain) VALUES (101, 1, '交大杯高校赛圆满落幕', 'sjtu ow 线下总决赛圆满成功')`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `INSERT INTO pages (id, kind, slug, title, live, created_at, updated_at) VALUES (102, 'article', 'draft-article', '守望先锋未发布草稿', 0, ?, ?)`, now, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `INSERT INTO articles (page_id, category_id, summary) VALUES (102, 1, '草稿摘要')`); err != nil {
			return err
		}
		for _, u := range []struct {
			id       int64
			nick     string
			active   int
			verified any
		}{{1, "Dva小姐", 1, now}, {2, "停用的Dva", 0, now}, {3, "没验证的Dva", 1, nil}} {
			if _, err := tx.ExecContext(txCtx, `INSERT INTO users (id, email, email_norm, password_hash, nickname, is_sjtu, agreed_terms_at, agreed_cross_border_at, email_verified_at, is_active, motto, created_at, updated_at) VALUES (?, ?, ?, 'h', ?, 1, ?, ?, ?, ?, '座右铭', ?, ?)`,
				u.id, u.nick+"@x.com", u.nick+"@x.com", u.nick, now, now, u.verified, u.active, now, now); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	res, err := svc.Search(ctx, "SJTU 守望")
	if err != nil || len(res.Articles) != 1 || res.Articles[0].ID != 101 || res.Articles[0].CategoryName != "社团公告" {
		t.Fatalf("大写 SJTU 应搜出文章 101: %+v err=%v", res, err)
	}
	resMem, err := svc.Search(ctx, "dva")
	if err != nil || len(resMem.Members) != 1 || resMem.Members[0].ID != 1 || resMem.Members[0].Motto != "座右铭" {
		t.Fatalf("成员：只有已加入的，大小写不分：%+v err=%v", resMem, err)
	}
	if resMotto, _ := svc.Search(ctx, "座右铭"); len(resMotto.Members) != 0 {
		t.Fatalf("成员只搜昵称：%+v", resMotto.Members)
	}
}
