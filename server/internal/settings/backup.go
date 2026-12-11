package settings

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/crypto"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/storage"
)

type (
	BackupValues struct {
		Enabled            bool   `json:"enabled"`
		Endpoint           string `json:"endpoint"`
		Region             string `json:"region"`
		Bucket             string `json:"bucket"`
		Prefix             string `json:"prefix"`
		AccessKeyID        string `json:"access_key_id"`
		HasSecretAccessKey bool   `json:"has_secret_access_key"`
		RetentionDays      int    `json:"retention_days"`
	}
	BackupPage struct {
		Version int64        `json:"version"`
		Values  BackupValues `json:"values"`
	}
	BackupChanges struct {
		Enabled       *bool   `json:"enabled,omitempty"`
		Endpoint      *string `json:"endpoint,omitempty"`
		Region        *string `json:"region,omitempty"`
		Bucket        *string `json:"bucket,omitempty"`
		Prefix        *string `json:"prefix,omitempty"`
		AccessKeyID   *string `json:"access_key_id,omitempty"`
		RetentionDays *int    `json:"retention_days,omitempty"`
	}
	BackupPatchIn struct {
		BaseVersion int64         `json:"base_version"`
		Changes     BackupChanges `json:"changes"`
	}
	BackupReceipt struct {
		Version int64               `json:"version"`
		Values  BackupValues        `json:"values"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		SavedAt time.Time           `json:"saved_at"`
	}
	BackupSecretIn struct {
		SecretAccessKey string `json:"secret_access_key"`
		Clear           bool   `json:"clear"`
	}
	BackupSecretOut struct {
		HasSecretAccessKey bool   `json:"has_secret_access_key"`
		Version            int64  `json:"version"`
		Message            string `json:"message"`
	}
)

func (s *Service) getBackupWith(ctx context.Context, q db.DBTX) (*BackupPage, string, error) {
	var p BackupPage
	var secret string
	err := q.QueryRowContext(ctx, `SELECT version,enabled,endpoint,region,bucket,prefix,access_key_id,secret_access_key,retention_days FROM backup_settings WHERE id=1`).
		Scan(&p.Version, &p.Values.Enabled, &p.Values.Endpoint, &p.Values.Region, &p.Values.Bucket, &p.Values.Prefix, &p.Values.AccessKeyID, &secret, &p.Values.RetentionDays)
	p.Values.HasSecretAccessKey = secret != ""
	return &p, secret, err
}

func (s *Service) patchBackup(ctx *app.Ctx, in BackupPatchIn) (*BackupReceipt, error) {
	if ctx.Viewer == nil || ctx.Viewer.Disabled || !ctx.Viewer.Superuser {
		return nil, api.Forbidden()
	}
	if in.BaseVersion < 1 {
		return nil, api.Invalid("保存版本无效。")
	}
	now := ctx.Now().UTC()
	receipt := &BackupReceipt{Saved: []string{}, Fields: map[string][]string{}, SavedAt: now}
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		cur, _, err := s.getBackupWith(txCtx, tx)
		if err != nil {
			return err
		}
		if cur.Version != in.BaseVersion {
			return api.Stale(cur)
		}
		vals, sets, args := cur.Values, []string{}, []any{}
		set := func(f string, v any) {
			sets, args, receipt.Saved = append(sets, f+"=?"), append(args, v), append(receipt.Saved, f)
		}
		rej := func(f, m string) { receipt.Fields[f] = []string{m} }
		text := func(f string, v *string, lim int, dst *string) {
			if v != nil {
				if norm := strings.TrimSpace(*v); utf8.RuneCountInString(norm) > lim || strings.ContainsAny(norm, "\x00\r\n") {
					rej(f, fmt.Sprintf("最多 %d 个字符，不能包含换行。", lim))
				} else {
					*dst = norm
					set(f, norm)
				}
			}
		}
		if in.Changes.Endpoint != nil {
			ep := strings.TrimSpace(*in.Changes.Endpoint)
			if a, err := url.Parse(ep); ep != "" && (err != nil || a.Scheme != "https" || a.Hostname() == "" || a.User != nil || a.RawQuery != "" || a.Fragment != "" || (a.Path != "" && a.Path != "/")) {
				rej("endpoint", "请填写不带路径、参数的 HTTPS 对象存储地址。")
			} else {
				vals.Endpoint = ep
				set("endpoint", ep)
			}
		}
		text("region", in.Changes.Region, 32, &vals.Region)
		text("bucket", in.Changes.Bucket, 64, &vals.Bucket)
		text("access_key_id", in.Changes.AccessKeyID, 128, &vals.AccessKeyID)
		if in.Changes.Prefix != nil {
			if p, err := storage.NormalizePrefix(*in.Changes.Prefix); err != nil {
				rej("prefix", err.Error())
			} else {
				vals.Prefix = p
				set("prefix", p)
			}
		}
		if in.Changes.RetentionDays != nil {
			if *in.Changes.RetentionDays < 1 || *in.Changes.RetentionDays > 365 {
				rej("retention_days", "保留天数必须在 1 到 365 之间。")
			} else {
				vals.RetentionDays = *in.Changes.RetentionDays
				set("retention_days", vals.RetentionDays)
			}
		}
		if in.Changes.Enabled != nil {
			if *in.Changes.Enabled && (vals.Endpoint == "" || vals.Bucket == "" || vals.AccessKeyID == "" || !vals.HasSecretAccessKey) {
				rej("enabled", "请先保存地址、存储桶和访问密钥，再开启异地备份。")
			} else {
				vals.Enabled = *in.Changes.Enabled
				set("enabled", vals.Enabled)
			}
		}
		if len(sets) > 0 {
			sets, args = append(sets, "version=version+1", "updated_at=?"), append(args, db.FormatUTC(now))
			if _, err := tx.ExecContext(txCtx, `UPDATE backup_settings SET `+strings.Join(sets, ",")+` WHERE id=1`, args...); err != nil {
				return err
			}
			if err := audit.Record(txCtx, tx, ctx.Viewer.ID, "backup_settings.update", "backup_settings", 1, map[string]any{"fields": receipt.Saved}, now); err != nil {
				return err
			}
		}
		latest, _, err := s.getBackupWith(txCtx, tx)
		receipt.Version, receipt.Values = latest.Version, latest.Values
		return err
	})
	if len(receipt.Fields) == 0 {
		receipt.Fields = nil
	}
	return receipt, err
}

func (s *Service) StorageConfig(ctx context.Context) (storage.Config, bool, int, error) {
	page, enc, err := s.getBackupWith(ctx, s.d.ReadPool())
	if err != nil {
		return storage.Config{}, false, 0, err
	}
	secret := ""
	if enc != "" {
		if secret, err = crypto.Decrypt(s.fieldKey, enc); err != nil {
			return storage.Config{}, false, 0, fmt.Errorf("无法解密对象存储密钥")
		}
	}
	return storage.Config{Endpoint: page.Values.Endpoint, Region: page.Values.Region, Bucket: page.Values.Bucket, Prefix: page.Values.Prefix, AccessKeyID: page.Values.AccessKeyID, SecretAccessKey: secret}, page.Values.Enabled, page.Values.RetentionDays, nil
}

func (m *Module) backupRoutes(r *api.Registry) {
	nav := api.Nav("settings", "site")
	api.Get(r, "/api/admin/settings/backup", api.Superuser, func(ctx *app.Ctx, _ struct{}) (*BackupPage, error) {
		p, _, err := m.svc.getBackupWith(ctx.Context, m.svc.d.ReadPool())
		return p, err
	}, nav)
	api.Patch(r, "/api/admin/settings/backup", api.Superuser, m.svc.patchBackup, nav, api.NoLimit("超管版本化自动保存"))
	api.Post(r, "/api/admin/settings/backup/secret", api.Superuser, func(ctx *app.Ctx, in BackupSecretIn) (*BackupSecretOut, error) {
		if ctx.Viewer == nil || ctx.Viewer.Disabled || !ctx.Viewer.Superuser {
			return nil, api.Forbidden()
		}
		if len(in.SecretAccessKey) > 4096 || strings.ContainsAny(in.SecretAccessKey, "\r\n\x00") {
			return nil, api.InvalidFields(map[string][]string{"secret_access_key": {"密钥格式无效。"}})
		}
		var out BackupSecretOut
		err := m.svc.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
			page, cur, err := m.svc.getBackupWith(txCtx, tx)
			if err != nil {
				return err
			}
			secret := cur
			if in.Clear {
				secret = ""
			} else if in.SecretAccessKey != "" {
				if secret, err = crypto.Encrypt(m.svc.fieldKey, in.SecretAccessKey); err != nil {
					return fmt.Errorf("加密备份密钥失败：%w", err)
				}
			}
			if secret != cur {
				if _, err := tx.ExecContext(txCtx, `UPDATE backup_settings SET secret_access_key=?,version=version+1,enabled=CASE WHEN ?='' THEN 0 ELSE enabled END,updated_at=? WHERE id=1`, secret, secret, db.FormatUTC(ctx.Now().UTC())); err != nil {
					return err
				}
				if err := audit.Record(txCtx, tx, ctx.Viewer.ID, "backup_settings.secret", "backup_settings", 1, map[string]bool{"cleared": in.Clear, "set": !in.Clear && in.SecretAccessKey != ""}, ctx.Now().UTC()); err != nil {
					return err
				}
				page.Version++
			}
			out = BackupSecretOut{HasSecretAccessKey: secret != "", Version: page.Version, Message: "访问密钥已保存。"}
			return nil
		})
		return &out, err
	}, nav, api.NoLimit("超管显式只写密钥"))
	api.Post(r, "/api/admin/settings/test-storage", api.Superuser, func(ctx *app.Ctx, _ struct{}) (TestEmailOut, error) {
		cfg, _, _, err := m.svc.StorageConfig(ctx.Context)
		if err != nil {
			return TestEmailOut{}, err
		}
		client, err := storage.New(cfg, nil)
		if err != nil {
			return TestEmailOut{}, api.Invalid(err.Error())
		}
		dl, cancel := context.WithTimeout(ctx.Context, 60*time.Second)
		defer cancel()
		if err := client.Probe(dl); err != nil {
			return TestEmailOut{}, api.Invalid(err.Error())
		}
		return TestEmailOut{Result: "ok", Message: "对象存储测试成功：已写入、读取并删除测试文件。"}, nil
	}, nav, api.NoLimit("超管测试保存的对象存储设置"))
}
