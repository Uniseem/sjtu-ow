package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/crypto"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/storage"
)

var backupName = regexp.MustCompile(`^(?:sjtuow|sjtu-ow)-([0-9]{8}-[0-9]{6})\.tar\.gz(?:\.enc)?$`)

type (
	BackupStatus struct {
		FinishedAt   time.Time `json:"finished_at"`
		Archive      string    `json:"archive"`
		Size         int64     `json:"size"`
		Offsite      string    `json:"offsite"`
		Error        string    `json:"error,omitempty"`
		PruneWarning string    `json:"prune_warning,omitempty"`
	}
	OffsiteOptions struct {
		ArchivePath   string
		EncryptionKey string
		Config        storage.Config
		Enabled       bool
		Skip          bool
		RetentionDays int
		Now           time.Time
	}
)

func CompleteBackup(ctx context.Context, opts OffsiteOptions) (*BackupStatus, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	info, err := os.Stat(opts.ArchivePath)
	if err != nil {
		return nil, err
	}
	st := &BackupStatus{FinishedAt: now, Archive: filepath.Base(opts.ArchivePath), Size: info.Size(), Offsite: "off"}
	root := filepath.Dir(opts.ArchivePath)
	var opErr error
	if opts.Enabled {
		st.Offsite = "skipped"
		if !opts.Skip {
			st.Offsite = "failed"
			if opErr = uploadBackup(ctx, opts); opErr != nil {
				st.Error = opErr.Error()
			} else {
				st.Offsite = "uploaded"
				if opts.RetentionDays > 0 {
					if c, err := storage.New(opts.Config, nil); err != nil {
						st.PruneWarning = err.Error()
					} else if _, err := pruneOffsite(ctx, c, opts.Config.Prefix, now.Add(-time.Duration(opts.RetentionDays)*24*time.Hour)); err != nil {
						st.PruneWarning = err.Error()
					}
				}
			}
		}
	}
	if opts.RetentionDays > 0 {
		if _, err := PruneLocalBackups(root, now.Add(-time.Duration(opts.RetentionDays)*24*time.Hour), opts.ArchivePath); err != nil {
			if st.PruneWarning != "" {
				st.PruneWarning += "；"
			}
			st.PruneWarning += err.Error()
		}
	}
	if err := WriteBackupStatus(root, *st); err != nil {
		return st, fmt.Errorf("备份已生成，但状态未能保存：%w", err)
	}
	if opErr != nil {
		return st, fmt.Errorf("本地备份已生成，但异地上传失败：%w", opErr)
	}
	return st, nil
}

func uploadBackup(ctx context.Context, opts OffsiteOptions) error {
	c, err := storage.New(opts.Config, nil)
	if err != nil {
		return err
	}
	if opts.EncryptionKey == "" {
		return errors.New("没有设置 BACKUP_ENCRYPTION_KEY，不能上传未加密的备份。")
	}
	tmp, err := os.CreateTemp(filepath.Dir(opts.ArchivePath), ".sjtuow-offsite-*")
	if err != nil {
		return err
	}
	enc := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(enc)
		return err
	}
	defer os.Remove(enc)
	if err := crypto.EncryptFile(ctx, opts.EncryptionKey, opts.ArchivePath, enc); err != nil {
		return err
	}
	f, err := os.Open(enc)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	prefix, err := storage.NormalizePrefix(opts.Config.Prefix)
	if err != nil {
		return err
	}
	return c.PutFile(ctx, prefix+filepath.Base(opts.ArchivePath)+".enc", f, info.Size())
}

func backupTime(name string) (time.Time, bool) {
	m := backupName.FindStringSubmatch(name)
	if len(m) != 2 {
		return time.Time{}, false
	}
	if strings.HasPrefix(name, "sjtu-ow-") {
		zone, err := time.LoadLocation("Asia/Shanghai")
		if err != nil {
			return time.Time{}, false
		}
		t, err := time.ParseInLocation("20060102-150405", m[1], zone)
		return t, err == nil
	}
	t, err := time.Parse("20060102-150405", m[1])
	return t, err == nil
}

func PruneLocalBackups(root string, cutoff time.Time, preserve string) (int, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	removed := 0
	preserved, _ := filepath.Abs(preserve)
	for _, e := range entries {
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasSuffix(e.Name(), ".enc") {
			continue
		}
		if t, ok := backupTime(e.Name()); !ok || !t.Before(cutoff) {
			continue
		}
		p := filepath.Join(root, e.Name())
		if abs, _ := filepath.Abs(p); abs == preserved {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return removed, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(p); err != nil {
			return removed, fmt.Errorf("清理本地旧备份失败：%w", err)
		}
		removed++
	}
	return removed, nil
}

func pruneOffsite(ctx context.Context, c *storage.Client, rawPrefix string, cutoff time.Time) (int, error) {
	prefix, err := storage.NormalizePrefix(rawPrefix)
	if err != nil {
		return 0, err
	}
	next, seen, removed := "", map[string]bool{}, 0
	for range 1000 {
		if err := ctx.Err(); err != nil {
			return removed, err
		}
		page, err := c.List(ctx, prefix, next)
		if err != nil {
			return removed, err
		}
		for _, obj := range page.Items {
			if !strings.HasPrefix(obj.Key, prefix) {
				continue
			}
			name := strings.TrimPrefix(obj.Key, prefix)
			if strings.Contains(name, "/") || !strings.HasSuffix(name, ".tar.gz.enc") {
				continue
			}
			if t, ok := backupTime(name); ok && t.Before(cutoff) {
				if err := c.Delete(ctx, obj.Key); err != nil {
					return removed, err
				}
				removed++
			}
		}
		if page.Next == "" {
			return removed, nil
		}
		if seen[page.Next] {
			return removed, errors.New("对象存储返回重复分页标识，已停止清理。")
		}
		seen[page.Next], next = true, page.Next
	}
	return removed, errors.New("对象存储分页过多，已停止清理。")
}

func WriteBackupStatus(root string, st BackupStatus) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(root, ".backup-status-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	defer f.Close()
	if err := f.Chmod(0600); err != nil {
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(root, "last-backup.json"))
}

func ReadBackupStatus(root string) (*BackupStatus, error) {
	data, err := os.ReadFile(filepath.Join(root, "last-backup.json"))
	if err != nil {
		return nil, err
	}
	if len(data) > 64*1024 {
		return nil, errors.New("备份状态文件过大。")
	}
	var st BackupStatus
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	if st.FinishedAt.IsZero() {
		return nil, errors.New("备份完成时间缺失。")
	}
	return &st, nil
}
