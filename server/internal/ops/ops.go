package ops

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	_ "modernc.org/sqlite"
)

type (
	Manifest struct {
		CreatedAt        string `json:"created_at"`
		SchemaVersion    int64  `json:"schema_version"`
		DatabaseChecksum string `json:"database_checksum"`
		DatabaseSize     int64  `json:"database_size"`
		MediaFilesCount  int    `json:"media_files_count"`
	}
	BackupOptions struct {
		DataDir, MediaDir, OutPath string
	}
	RestoreOptions struct {
		ArchivePath, DataDir, MediaDir string
		Apply                          bool
	}
	RestoreResult struct {
		Manifest      *Manifest
		IntegrityOK   bool
		FKCheckOK     bool
		FilesRestored int
		DryRun        bool
	}
	ReconcileResult struct {
		IntegrityOK  bool             `json:"integrity_ok"`
		FKCheckOK    bool             `json:"fk_check_ok"`
		FKViolations []string         `json:"fk_violations,omitempty"`
		UserStats    map[string]int64 `json:"user_stats"`
		DomainStats  map[string]int64 `json:"domain_stats"`
		OverallOK    bool             `json:"overall_ok"`
	}
	SuperuserOptions struct {
		Email, Nickname, Password string
		IsSJTU                    bool
	}
)

func resolveDirs(dataDir, mediaDir string) (string, string) {
	if dataDir == "" {
		dataDir = "data"
	}
	if mediaDir == "" {
		mediaDir = filepath.Join(dataDir, "media")
	}
	return dataDir, mediaDir
}

func fileSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

func safeJoin(base, rel string) (string, error) {
	clean := filepath.Clean(rel)
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("非法路径越界: %s", rel)
	}
	return filepath.Join(base, clean), nil
}

func writeTarEntry(tw *tar.Writer, name string, content []byte, mode int64) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(content)), ModTime: time.Now()}); err != nil {
		return err
	}
	_, err := tw.Write(content)
	return err
}

func Backup(ctx context.Context, d *db.DB, opts BackupOptions) (*Manifest, error) {
	if d == nil {
		return nil, fmt.Errorf("数据库连接为空")
	}
	dataDir, mediaDir := resolveDirs(opts.DataDir, opts.MediaDir)
	tmpDir, err := os.MkdirTemp(dataDir, ".staging-backup-*")
	if err != nil {
		if tmpDir, err = os.MkdirTemp("", "sjtuow-backup-*"); err != nil {
			return nil, fmt.Errorf("创建临时目录失败: %w", err)
		}
	}
	defer os.RemoveAll(tmpDir)

	tempDB := filepath.Join(tmpDir, "sjtuow.sqlite3")
	if _, err := d.WritePool().ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", strings.ReplaceAll(tempDB, "'", "''"))); err != nil {
		return nil, fmt.Errorf("执行 VACUUM INTO 备份失败: %w", err)
	}
	dbChecksum, dbSize, err := fileSHA256(tempDB)
	if err != nil {
		return nil, err
	}
	schemaVer, _ := db.Version(ctx, d)
	originalsDir, mediaCount := filepath.Join(dataDir, "originals"), 0
	for _, dir := range []string{originalsDir, mediaDir} {
		_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				mediaCount++
			}
			return nil
		})
	}
	manifest := &Manifest{
		CreatedAt:     time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.RFC3339),
		SchemaVersion: schemaVer, DatabaseChecksum: dbChecksum, DatabaseSize: dbSize, MediaFilesCount: mediaCount,
	}

	var outWriter io.Writer = os.Stdout
	var targetFile *os.File
	var tempOut string
	if opts.OutPath != "-" && opts.OutPath != "" {
		if err := os.MkdirAll(filepath.Dir(opts.OutPath), 0755); err != nil {
			return nil, err
		}
		tempOut = opts.OutPath + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
		if targetFile, err = os.Create(tempOut); err != nil {
			return nil, fmt.Errorf("创建输出文件失败: %w", err)
		}
		outWriter = targetFile
		defer func() {
			if targetFile != nil {
				_ = targetFile.Close()
				_ = os.Remove(tempOut)
			}
		}()
	}

	gw := gzip.NewWriter(outWriter)
	tw := tar.NewWriter(gw)
	mb, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeTarEntry(tw, "manifest.json", mb, 0644); err != nil {
		return nil, err
	}
	dbData, err := os.ReadFile(tempDB)
	if err != nil {
		return nil, err
	}
	if err := writeTarEntry(tw, "sjtuow.sqlite3", dbData, 0644); err != nil {
		return nil, err
	}
	for _, p := range [][2]string{{originalsDir, "originals"}, {mediaDir, "media"}} {
		if _, err := os.Stat(p[0]); os.IsNotExist(err) {
			continue
		}
		if err := filepath.Walk(p[0], func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(p[0], path)
			if err != nil {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return writeTarEntry(tw, filepath.ToSlash(filepath.Join(p[1], rel)), data, 0644)
		}); err != nil {
			return nil, fmt.Errorf("打包 %s 目录失败: %w", p[1], err)
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	if targetFile != nil {
		if err := targetFile.Sync(); err != nil {
			return nil, fmt.Errorf("fsync 失败: %w", err)
		}
		if err := targetFile.Close(); err != nil {
			return nil, err
		}
		targetFile = nil
		if err := os.Rename(tempOut, opts.OutPath); err != nil {
			_ = os.Remove(tempOut)
			return nil, fmt.Errorf("原子重命名失败: %w", err)
		}
	}
	return manifest, nil
}

func Restore(ctx context.Context, opts RestoreOptions) (*RestoreResult, error) {
	dataDir, mediaDir := resolveDirs(opts.DataDir, opts.MediaDir)
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	stagingDir, err := os.MkdirTemp(dataDir, ".staging-restore-*")
	if err != nil {
		return nil, fmt.Errorf("创建私有解包目录失败: %w", err)
	}
	_ = os.Chmod(stagingDir, 0700)
	defer os.RemoveAll(stagingDir)

	var inReader io.Reader = os.Stdin
	if opts.ArchivePath != "-" && opts.ArchivePath != "" {
		f, err := os.Open(opts.ArchivePath)
		if err != nil {
			return nil, fmt.Errorf("打开备份归档文件失败: %w", err)
		}
		defer f.Close()
		inReader = f
	}
	gr, err := gzip.NewReader(inReader)
	if err != nil {
		return nil, fmt.Errorf("解压 gzip 失败: %w", err)
	}
	defer gr.Close()

	tr, filesCount := tar.NewReader(gr), 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("读取归档条目失败: %w", err)
		}
		targetPath, err := safeJoin(stagingDir, hdr.Name)
		if err != nil {
			return nil, fmt.Errorf("归档条目路径非法: %w", err)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, 0755); err != nil {
				return nil, err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
				return nil, err
			}
			f, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
			if err != nil {
				return nil, err
			}
			_, err = io.Copy(f, tr)
			_ = f.Close()
			if err != nil {
				return nil, err
			}
			filesCount++
		}
	}

	mData, err := os.ReadFile(filepath.Join(stagingDir, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("备份归档缺少 manifest.json: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(mData, &manifest); err != nil {
		return nil, fmt.Errorf("解析 manifest.json 失败: %w", err)
	}
	stagingDB := filepath.Join(stagingDir, "sjtuow.sqlite3")
	actualChecksum, _, err := fileSHA256(stagingDB)
	if err != nil {
		return nil, fmt.Errorf("备份归档缺少 sjtuow.sqlite3: %w", err)
	}
	if !strings.EqualFold(actualChecksum, manifest.DatabaseChecksum) {
		return nil, fmt.Errorf("数据库 SHA256 校验和不匹配: 期望 %s, 实际 %s", manifest.DatabaseChecksum, actualChecksum)
	}

	dbConn, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro", stagingDB))
	if err != nil {
		return nil, fmt.Errorf("打开解包数据库失败: %w", err)
	}
	var integrity string
	err = dbConn.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&integrity)
	if err != nil || integrity != "ok" {
		_ = dbConn.Close()
		return nil, fmt.Errorf("PRAGMA integrity_check 校验失败: %s (err: %v)", integrity, err)
	}
	fkOK := true
	if fkRows, err := dbConn.QueryContext(ctx, "PRAGMA foreign_key_check;"); err == nil {
		if fkRows.Next() {
			fkOK = false
		}
		_ = fkRows.Close()
	}
	_ = dbConn.Close()

	res := &RestoreResult{Manifest: &manifest, IntegrityOK: true, FKCheckOK: fkOK, FilesRestored: filesCount, DryRun: !opts.Apply}
	if !opts.Apply {
		return res, nil
	}

	targetDB := filepath.Join(dataDir, "sjtuow.sqlite3")
	if _, err := os.Stat(targetDB); err == nil {
		_ = os.Remove(targetDB + "-wal")
		_ = os.Remove(targetDB + "-shm")
		_ = os.Rename(targetDB, fmt.Sprintf("%s.bak-%s", targetDB, time.Now().Format("20060102150405")))
	}
	if err := copyOrMoveFile(stagingDB, targetDB); err != nil {
		return nil, fmt.Errorf("还原数据库文件失败: %w", err)
	}
	for _, p := range [][2]string{{filepath.Join(stagingDir, "originals"), filepath.Join(dataDir, "originals")}, {filepath.Join(stagingDir, "media"), mediaDir}} {
		if _, err := os.Stat(p[0]); err == nil {
			if err := copyDir(p[0], p[1]); err != nil {
				return nil, err
			}
		}
	}
	return res, nil
}

func copyOrMoveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func copyDir(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return err
	}
	return filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dstDir, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		return copyOrMoveFile(path, target)
	})
}

func Reconcile(ctx context.Context, d *db.DB) (*ReconcileResult, error) {
	if d == nil {
		return nil, fmt.Errorf("数据库连接为空")
	}
	q := d.ReadPool()
	res := &ReconcileResult{UserStats: map[string]int64{}, DomainStats: map[string]int64{}, OverallOK: true}
	var integrity string
	if err := q.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&integrity); err != nil || integrity != "ok" {
		res.OverallOK = false
		return res, fmt.Errorf("PRAGMA integrity_check 失败: %s (err: %v)", integrity, err)
	}
	res.IntegrityOK, res.FKCheckOK = true, true
	vios, err := db.QueryAll(ctx, q, func(sc db.Scanner) (string, error) {
		var table, parent string
		var rowid, fkid int64
		err := sc.Scan(&table, &rowid, &parent, &fkid)
		return fmt.Sprintf("表 %s rowid=%d 父表 %s", table, rowid, parent), err
	}, "PRAGMA foreign_key_check")
	if err != nil {
		return res, err
	}
	if len(vios) > 0 {
		res.FKCheckOK, res.OverallOK, res.FKViolations = false, false, vios
	}
	for _, m := range []struct {
		name, query string
		user        bool
	}{
		{"total_users", "SELECT count(*) FROM users", true},
		{"active_users", "SELECT count(*) FROM users WHERE is_active=1", true},
		{"superusers", "SELECT count(*) FROM users WHERE is_superuser=1", true},
		{"articles_published", "SELECT count(*) FROM articles a JOIN pages p ON p.id=a.page_id WHERE p.live=1", false},
		{"tournaments_active", "SELECT count(*) FROM tournaments WHERE status='published'", false},
		{"individual_signups", "SELECT count(*) FROM individual_signups", false},
		{"comments_normal", "SELECT count(*) FROM comments WHERE is_hidden=0", false},
	} {
		n, err := db.Count(ctx, q, m.query)
		if err != nil {
			return res, fmt.Errorf("健康检查指标 %s 读取失败: %w", m.name, err)
		}
		if m.user {
			res.UserStats[m.name] = int64(n)
		} else {
			res.DomainStats[m.name] = int64(n)
		}
	}
	return res, nil
}

func (r *ReconcileResult) FormatReport() string {
	badge := func(ok bool) string {
		if ok {
			return "[PASS]"
		}
		return "[FAIL]"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "=== SJTU-OW 数据库一致性报告 ===\n综合自检结果: %s\nPRAGMA integrity_check: %s\nPRAGMA foreign_key_check: %s\n",
		badge(r.OverallOK), badge(r.IntegrityOK), badge(r.FKCheckOK))
	for _, v := range r.FKViolations {
		sb.WriteString("  - " + v + "\n")
	}
	sb.WriteString("--- 业务领域状态指标 ---\n")
	for k, v := range r.DomainStats {
		fmt.Fprintf(&sb, "  %-22s: %d\n", k, v)
	}
	return sb.String()
}

func CreateSuperuser(ctx context.Context, d *db.DB, opts SuperuserOptions) error {
	if d == nil {
		return fmt.Errorf("数据库连接为空")
	}
	email, nickname := strings.TrimSpace(opts.Email), strings.TrimSpace(opts.Nickname)
	if email == "" || !strings.Contains(email, "@") {
		return fmt.Errorf("邮箱格式无效：%q", email)
	}
	if nickname == "" {
		nickname = "超级管理员"
	}
	if opts.Password == "" {
		return fmt.Errorf("密码不能为空")
	}
	if msgs := auth.Validate(opts.Password, email, nickname); len(msgs) > 0 {
		return fmt.Errorf("密码不满足安全要求：%s", strings.Join(msgs, "；"))
	}
	hash, err := auth.Hash(ctx, opts.Password)
	if err != nil {
		return fmt.Errorf("计算密码哈希失败: %w", err)
	}
	norm, nowStr := accounts.NormalizeEmail(email), db.FormatUTC(time.Now().UTC())
	return d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		if n, err := db.Count(txCtx, tx, "SELECT COUNT(*) FROM users WHERE email_norm = ?", norm); err != nil {
			return err
		} else if n > 0 {
			return fmt.Errorf("邮箱已被注册：%s", email)
		}
		_, err := tx.ExecContext(txCtx, `INSERT INTO users (email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,password_changed_at,version,is_active,is_superuser,deactivation_note,motto,main_role,flex_roles,show_rank,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,NULL,1,1,1,'','','','',0,?,?)`,
			email, norm, hash, nickname, db.BoolInt(opts.IsSJTU), nowStr, nowStr, nowStr, nowStr, nowStr)
		return err
	})
}
