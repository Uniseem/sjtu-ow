package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/content"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestConfigValidation(t *testing.T) {
	if _, err := loadConfig(func(string) string { return "" }); err == nil {
		t.Fatal("expected missing env failure")
	}
	env := map[string]string{
		"SITE_URL":             "https://ow.sjtu.edu.cn",
		"SIGNING_KEY":          "0123456789abcdef0123456789abcdef",
		"FIELD_ENCRYPTION_KEY": "fedcba9876543210fedcba9876543210",
		"SJTUOW_ENV":           "prod",
		"TRUSTED_PROXIES":      "127.0.0.0/8",
		"TEST_ENVIRONMENT":     "true",
	}
	cfg, err := loadConfig(func(k string) string { return env[k] })
	if err != nil || !cfg.Prod || !cfg.TestEnvironment || len(cfg.TrustedProxies) != 1 || cfg.DataDir != "data" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
}

type node struct {
	ID       int64  `json:"id"`
	Children []node `json:"children"`
}

func TestRenderTSNavAndMarkdown(t *testing.T) {
	reg := &api.Registry{}
	api.Get(reg, "/api/tree/{id}", api.Public, func(_ *app.Ctx, _ struct {
		ID api.ID `path:"id"`
		Q  string `query:"q"`
	}) (node, error) {
		return node{}, nil
	}, api.Nav("content", "tree"))
	idx, nav := renderTS(reg)
	if !strings.Contains(idx, "export function getApiTreeId") || !strings.Contains(idx, "Node_") || !strings.Contains(nav, `section: "content"`) {
		t.Fatalf("idx=%s\nnav=%s", idx, nav)
	}
	if md := renderMarkdown(reg); !strings.Contains(md, "`/api/tree/{id}`") {
		t.Fatalf("md=%s", md)
	}
}

func TestBackupRestoreReconcileSuperuserAndPrune(t *testing.T) {
	dir := t.TempDir()
	dataDir, mediaDir := filepath.Join(dir, "data"), filepath.Join(dir, "data", "media")
	_ = os.MkdirAll(mediaDir, 0755)
	_ = os.WriteFile(filepath.Join(mediaDir, "sample.txt"), []byte("hello"), 0644)

	d, err := db.Open(filepath.Join(dataDir, "sjtuow.sqlite3"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	// 335: no createsuperuser any more; an old superuser row still counts.
	if err := d.ExecTx(context.Background(), `INSERT INTO users (email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_superuser,created_at,updated_at) VALUES ('admin@sjtu.edu.cn','admin@sjtu.edu.cn','!','站长',1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z',1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	rec, err := Reconcile(context.Background(), d)
	if err != nil || !rec.OverallOK || rec.UserStats["superusers"] != 1 {
		t.Fatalf("reconcile=%+v err=%v", rec, err)
	}

	bdir := filepath.Join(dataDir, "backups")
	_ = os.MkdirAll(bdir, 0755)
	oldPath := filepath.Join(bdir, "sjtuow-20250101-010101.tar.gz")
	_ = os.WriteFile(oldPath, []byte("old"), 0644)
	curPath := filepath.Join(bdir, "sjtuow-20261010-120000.tar.gz")
	m, err := Backup(context.Background(), d, BackupOptions{DataDir: dataDir, MediaDir: mediaDir, OutPath: curPath})
	if err != nil || m.MediaFilesCount != 1 {
		t.Fatalf("backup=%+v err=%v", m, err)
	}
	_ = d.Close()

	st, err := CompleteBackup(context.Background(), OffsiteOptions{ArchivePath: curPath, RetentionDays: 7, Now: time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)})
	if err != nil || st.Offsite != "off" {
		t.Fatalf("complete=%+v err=%v", st, err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("expected old local backup pruned")
	}
	if got, err := ReadBackupStatus(bdir); err != nil || got.Archive != filepath.Base(curPath) {
		t.Fatalf("status=%+v err=%v", got, err)
	}

	restoreDir := filepath.Join(dir, "restored")
	dry, err := Restore(context.Background(), RestoreOptions{ArchivePath: curPath, DataDir: restoreDir, Apply: false})
	if err != nil || !dry.DryRun || !dry.IntegrityOK {
		t.Fatalf("dry=%+v err=%v", dry, err)
	}
	appRes, err := Restore(context.Background(), RestoreOptions{ArchivePath: curPath, DataDir: restoreDir, Apply: true})
	if err != nil || appRes.DryRun {
		t.Fatalf("apply=%+v err=%v", appRes, err)
	}
	if b, err := os.ReadFile(filepath.Join(restoreDir, "media", "sample.txt")); err != nil || string(b) != "hello" {
		t.Fatalf("restored media=%q err=%v", string(b), err)
	}
}

// 336: a fresh database gets the empty skeleton (news column, four open
// categories, about/terms/privacy with empty bodies); a second run adds
// nothing; the public pages answer instead of 404.
func TestBootstrapMakesTheEmptySkeletonOnce(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "fresh.sqlite3"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	if n, err := Bootstrap(context.Background(), d, now); err != nil || n != 12 {
		t.Fatalf("first run adds 4 pages, their 4 bodies and 4 categories: %d %v", n, err)
	}
	if n, err := Bootstrap(context.Background(), d, now); err != nil || n != 0 {
		t.Fatalf("second run adds nothing: %d %v", n, err)
	}
	var cats, open, filledBodies, users int
	_ = d.ReadPool().QueryRow(`SELECT COUNT(*), SUM(allow_submission) FROM article_categories`).Scan(&cats, &open)
	_ = d.ReadPool().QueryRow(`SELECT COUNT(*) FROM site_pages WHERE body_md<>'' AND body_html<>''`).Scan(&filledBodies)
	_ = d.ReadPool().QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users)
	if cats != 4 || open != 4 || filledBodies != 3 || users != 0 {
		t.Fatalf("categories=%d open=%d filledBodies=%d users=%d", cats, open, filledBodies, users)
	}
	svc := content.NewService(content.NewStore(d), "https://sjtu.example")
	ctx := &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now)}
	news, err := svc.NewsPage(ctx, content.NewsListIn{})
	if err != nil || len(news.Categories) != 4 {
		t.Fatalf("the news page answers with the four categories: %+v %v", news, err)
	}
}
