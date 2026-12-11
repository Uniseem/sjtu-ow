package search

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestSearchArticlesEventsMembersAndCaseFold(t *testing.T) {
	if caseFold("Straße \uFB03") != "strasse ffi" {
		t.Fatalf("caseFold=%q", caseFold("Straße \uFB03"))
	}
	d, err := db.Open(filepath.Join(t.TempDir(), "search.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	ts, fut := db.FormatUTC(now), db.FormatUTC(now.Add(24*time.Hour))
	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		st := tx.Step(ctx)
		st.Exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,motto,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (1,'a@sjtu.edu.cn','a@sjtu.edu.cn','h','OverwatchStar','欢迎约局',1,?,?,?,1,?,?)`, ts, ts, ts, ts, ts)
		st.Exec(`INSERT INTO pages (id,slug,title,kind,live,is_public,search_public,first_published_at,last_published_at,created_at,updated_at) VALUES (10,'ow-cup','Overwatch 校内杯','article',1,1,1,?,?,?,?)`, ts, ts, ts, ts)
		st.Exec(`INSERT INTO articles (page_id,author_id,summary,body_md,body_html,body_plain,reading_time) VALUES (10,1,'摘要','正文','<p>正文</p>','正文',1)`)
		st.Exec(`INSERT INTO tournaments (id,title,summary,description_plain,status,registration_opens_at,registration_closes_at,created_at,updated_at) VALUES (1,'Overwatch 周末赛','活动简介','详情','published',?,?,?,?)`, ts, fut, ts, ts)
		return st.Err
	}); err != nil {
		t.Fatal(err)
	}
	res, err := NewService(d).Search(context.Background(), "overwatch")
	if err != nil || len(res.Articles) != 1 || len(res.Tournaments) != 1 || len(res.Members) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
