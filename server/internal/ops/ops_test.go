package ops

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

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
	if err := CreateSuperuser(context.Background(), d, SuperuserOptions{Email: "admin@sjtu.edu.cn", Nickname: "站长", Password: "ComplexPassword!2026", IsSJTU: true}); err != nil {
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
