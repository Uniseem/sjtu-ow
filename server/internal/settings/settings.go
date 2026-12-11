package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/crypto"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	pmail "github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
)

type (
	Service struct {
		d                 *db.DB
		siteURL, fieldKey string
	}
	Module struct{ svc *Service }

	SiteSettingsDTO struct {
		MaxGameAccounts         int               `json:"max_game_accounts"`
		ModerationImageEnabled  bool              `json:"moderation_image_enabled"`
		ID                      int64             `json:"id"`
		SiteDescription         string            `json:"site_description"`
		FromName                string            `json:"from_name"`
		EmailSubjectPrefix      string            `json:"email_subject_prefix"`
		SmtpHost                string            `json:"smtp_host"`
		SmtpPort                int               `json:"smtp_port"`
		SmtpSecurity            string            `json:"smtp_security"`
		SmtpUsername            string            `json:"smtp_username"`
		HasSmtpPassword         bool              `json:"has_smtp_password"`
		FromAddress             string            `json:"from_address"`
		FoundedOn               string            `json:"founded_on"`
		DefaultShareImageID     *int64            `json:"default_share_image_id"`
		HeroImageID             *int64            `json:"hero_image_id"`
		BannerNewsID            *int64            `json:"banner_news_id"`
		BannerTournamentsID     *int64            `json:"banner_tournaments_id"`
		BannerMembersID         *int64            `json:"banner_members_id"`
		ImageTitles             map[string]string `json:"image_titles"`
		QQGroupURL              string            `json:"qq_group_url"`
		TournamentReminderHours int               `json:"tournament_reminder_hours"`
		ModerationEnabled       bool              `json:"moderation_enabled"`
		ModerationConfigured    bool              `json:"moderation_configured"`
		ModerationProvider      string            `json:"moderation_provider"`
		HasModerationAPIKey     bool              `json:"has_moderation_api_key"`
		ModerationBaseURL       string            `json:"moderation_base_url"`
		ModerationModel         string            `json:"moderation_model"`
		ModerationMaxTokens     int               `json:"moderation_max_tokens"`
		ModerationTimeoutSecs   int               `json:"moderation_timeout_seconds"`
		ModerationExtraParams   string            `json:"moderation_extra_params"`
		ModerationDailyLimit    int               `json:"moderation_daily_limit"`
		ModerationNotifyEmail   string            `json:"moderation_notify_email"`
		Version                 int64             `json:"version"`
		UpdatedAt               string            `json:"updated_at"`
	}
	SettingsChanges struct {
		MaxGameAccounts         *int    `json:"max_game_accounts,omitempty"`
		ModerationImageEnabled  *bool   `json:"moderation_image_enabled,omitempty"`
		SiteDescription         *string `json:"site_description,omitempty"`
		FromName                *string `json:"from_name,omitempty"`
		EmailSubjectPrefix      *string `json:"email_subject_prefix,omitempty"`
		SmtpHost                *string `json:"smtp_host,omitempty"`
		SmtpPort                *int    `json:"smtp_port,omitempty"`
		SmtpSecurity            *string `json:"smtp_security,omitempty"`
		SmtpUsername            *string `json:"smtp_username,omitempty"`
		FromAddress             *string `json:"from_address,omitempty"`
		FoundedOn               *string `json:"founded_on,omitempty"`
		DefaultShareImageID     *int64  `json:"default_share_image_id,omitempty"`
		HeroImageID             *int64  `json:"hero_image_id,omitempty"`
		BannerNewsID            *int64  `json:"banner_news_id,omitempty"`
		BannerTournamentsID     *int64  `json:"banner_tournaments_id,omitempty"`
		BannerMembersID         *int64  `json:"banner_members_id,omitempty"`
		QQGroupURL              *string `json:"qq_group_url,omitempty"`
		TournamentReminderHours *int    `json:"tournament_reminder_hours,omitempty"`
		ModerationEnabled       *bool   `json:"moderation_enabled,omitempty"`
		ModerationProvider      *string `json:"moderation_provider,omitempty"`
		ModerationBaseURL       *string `json:"moderation_base_url,omitempty"`
		ModerationModel         *string `json:"moderation_model,omitempty"`
		ModerationMaxTokens     *int    `json:"moderation_max_tokens,omitempty"`
		ModerationTimeoutSecs   *int    `json:"moderation_timeout_seconds,omitempty"`
		ModerationExtraParams   *string `json:"moderation_extra_params,omitempty"`
		ModerationDailyLimit    *int    `json:"moderation_daily_limit,omitempty"`
		ModerationNotifyEmail   *string `json:"moderation_notify_email,omitempty"`
	}
	UpdateSettingsInput struct {
		MaxGameAccounts         *int             `json:"max_game_accounts,omitempty"`
		ModerationImageEnabled  *bool            `json:"moderation_image_enabled,omitempty"`
		BaseVersion             *int64           `json:"base_version,omitempty"`
		Changes                 *SettingsChanges `json:"changes,omitempty"`
		SiteDescription         *string          `json:"site_description,omitempty"`
		FromName                *string          `json:"from_name,omitempty"`
		EmailSubjectPrefix      *string          `json:"email_subject_prefix,omitempty"`
		SmtpHost                *string          `json:"smtp_host,omitempty"`
		SmtpPort                *int             `json:"smtp_port,omitempty"`
		SmtpSecurity            *string          `json:"smtp_security,omitempty"`
		SmtpUsername            *string          `json:"smtp_username,omitempty"`
		SmtpPassword            *string          `json:"smtp_password,omitempty"`
		ClearSmtpPassword       *bool            `json:"clear_smtp_password,omitempty"`
		FromAddress             *string          `json:"from_address,omitempty"`
		FoundedOn               *string          `json:"founded_on,omitempty"`
		DefaultShareImageID     *int64           `json:"default_share_image_id,omitempty"`
		HeroImageID             *int64           `json:"hero_image_id,omitempty"`
		BannerNewsID            *int64           `json:"banner_news_id,omitempty"`
		BannerTournamentsID     *int64           `json:"banner_tournaments_id,omitempty"`
		BannerMembersID         *int64           `json:"banner_members_id,omitempty"`
		QQGroupURL              *string          `json:"qq_group_url,omitempty"`
		TournamentReminderHours *int             `json:"tournament_reminder_hours,omitempty"`
		ModerationEnabled       *bool            `json:"moderation_enabled,omitempty"`
		ModerationProvider      *string          `json:"moderation_provider,omitempty"`
		ModerationAPIKey        *string          `json:"moderation_api_key,omitempty"`
		ClearModerationAPIKey   *bool            `json:"clear_moderation_api_key,omitempty"`
		ModerationBaseURL       *string          `json:"moderation_base_url,omitempty"`
		ModerationModel         *string          `json:"moderation_model,omitempty"`
		ModerationMaxTokens     *int             `json:"moderation_max_tokens,omitempty"`
		ModerationTimeoutSecs   *int             `json:"moderation_timeout_seconds,omitempty"`
		ModerationExtraParams   *string          `json:"moderation_extra_params,omitempty"`
		ModerationDailyLimit    *int             `json:"moderation_daily_limit,omitempty"`
		ModerationNotifyEmail   *string          `json:"moderation_notify_email,omitempty"`
	}
	SettingsReceipt struct {
		Settings *SiteSettingsDTO    `json:"settings"`
		Version  int64               `json:"version"`
		Saved    []string            `json:"saved"`
		Fields   map[string][]string `json:"fields,omitempty"`
		Values   *SiteSettingsDTO    `json:"values,omitempty"`
		SavedAt  time.Time           `json:"saved_at"`
	}
	TestEmailOut struct {
		Result  string `json:"result"`
		Message string `json:"message"`
	}
)

func NewService(d *db.DB, siteURL, fieldKey string) *Service {
	return &Service{d: d, siteURL: siteURL, fieldKey: fieldKey}
}
func NewModule(svc *Service) *Module { return &Module{svc: svc} }
func (s *Service) Get(ctx context.Context) (*SiteSettingsDTO, error) {
	return s.getWith(ctx, s.d.ReadPool())
}

func (s *Service) getWith(ctx context.Context, q db.DBTX) (*SiteSettingsDTO, error) {
	var dto SiteSettingsDTO
	var smtpPass, modKey string
	var modEn, modCfg int
	var defShare, hero, bNews, bTourn, bMemb sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT max_game_accounts,moderation_image_enabled,id,site_description,from_name,email_subject_prefix,
		smtp_host,smtp_port,smtp_security,smtp_username,smtp_password,from_address,founded_on,default_share_image_id,hero_image_id,
		banner_news_id,banner_tournaments_id,banner_members_id,qq_group_url,tournament_reminder_hours,
		moderation_enabled,moderation_configured,moderation_provider,moderation_api_key,moderation_base_url,moderation_model,
		moderation_max_tokens,moderation_timeout_seconds,moderation_extra_params,moderation_daily_limit,moderation_notify_email,version,updated_at
		FROM site_settings WHERE id=1`).Scan(
		&dto.MaxGameAccounts, &dto.ModerationImageEnabled, &dto.ID, &dto.SiteDescription, &dto.FromName, &dto.EmailSubjectPrefix,
		&dto.SmtpHost, &dto.SmtpPort, &dto.SmtpSecurity, &dto.SmtpUsername, &smtpPass, &dto.FromAddress, &dto.FoundedOn, &defShare, &hero,
		&bNews, &bTourn, &bMemb, &dto.QQGroupURL, &dto.TournamentReminderHours, &modEn, &modCfg, &dto.ModerationProvider, &modKey,
		&dto.ModerationBaseURL, &dto.ModerationModel, &dto.ModerationMaxTokens, &dto.ModerationTimeoutSecs,
		&dto.ModerationExtraParams, &dto.ModerationDailyLimit, &dto.ModerationNotifyEmail, &dto.Version, &dto.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("读取全站设置失败: %w", err)
	}
	dto.HasSmtpPassword, dto.HasModerationAPIKey = smtpPass != "", modKey != ""
	dto.ModerationEnabled, dto.ModerationConfigured = modEn != 0, modCfg != 0
	dto.DefaultShareImageID, dto.HeroImageID = db.NullInt64(defShare), db.NullInt64(hero)
	dto.BannerNewsID, dto.BannerTournamentsID, dto.BannerMembersID = db.NullInt64(bNews), db.NullInt64(bTourn), db.NullInt64(bMemb)
	dto.ImageTitles = map[string]string{}
	_, err := db.QueryAll(ctx, q, func(r db.Scanner) (int64, error) {
		var id int64
		var title string
		err := r.Scan(&id, &title)
		dto.ImageTitles[fmt.Sprint(id)] = title
		return id, err
	}, `SELECT id,title FROM images WHERE id IN (?,?,?,?,?)`, defShare, hero, bNews, bTourn, bMemb)
	return &dto, err
}

func (s *Service) patchFields(ctx *app.Ctx, base *int64, ch SettingsChanges) (*SettingsReceipt, error) {
	if ctx.Viewer == nil || ctx.Viewer.Disabled || !ctx.Viewer.Superuser {
		return nil, api.Forbidden()
	}
	if base == nil || *base < 1 {
		return nil, api.Invalid("保存版本无效，请重新打开页面。")
	}
	now := ctx.Now().UTC()
	receipt := &SettingsReceipt{Saved: []string{}, Fields: map[string][]string{}, SavedAt: now}
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		cur, err := s.getWith(txCtx, tx)
		if err != nil {
			return err
		}
		if cur.Version != *base {
			return api.Stale(struct {
				Version int64            `json:"version"`
				Values  *SiteSettingsDTO `json:"values"`
			}{Version: cur.Version, Values: cur})
		}
		var sets []string
		var args []any
		set := func(f string, v any) {
			sets, args, receipt.Saved = append(sets, f+"=?"), append(args, v), append(receipt.Saved, f)
		}
		rej := func(f, m string) { receipt.Fields[f] = []string{m} }
		text := func(f string, v *string, lim int) {
			if v != nil {
				if norm := strings.TrimSpace(*v); utf8.RuneCountInString(norm) > lim {
					rej(f, fmt.Sprintf("最多 %d 个字符。", lim))
				} else {
					set(f, norm)
				}
			}
		}
		num := func(f string, v *int, lo, hi int) {
			if v != nil {
				if *v < lo || *v > hi {
					rej(f, fmt.Sprintf("请输入 %d 到 %d 之间的整数。", lo, hi))
				} else {
					set(f, *v)
				}
			}
		}
		email := func(f string, v *string) {
			if v != nil {
				norm := strings.TrimSpace(*v)
				if norm != "" {
					if a, err := mail.ParseAddress(norm); err != nil || a.Address != norm {
						rej(f, "请输入有效的邮箱地址。")
						return
					}
				}
				set(f, norm)
			}
		}
		img := func(f string, v *int64) {
			if v == nil {
				return
			}
			if *v <= 0 {
				set(f, nil)
				return
			}
			var ex int
			if err := tx.QueryRowContext(txCtx, `SELECT COUNT(*) FROM images WHERE id=?`, *v).Scan(&ex); err != nil || ex != 1 {
				rej(f, "图片不存在，请重新选择。")
			} else {
				set(f, *v)
			}
		}
		text("site_description", ch.SiteDescription, 500)
		text("from_name", ch.FromName, 100)
		text("email_subject_prefix", ch.EmailSubjectPrefix, 100)
		text("smtp_username", ch.SmtpUsername, 254)
		email("from_address", ch.FromAddress)
		num("smtp_port", ch.SmtpPort, 1, 65535)
		if ch.SmtpHost != nil {
			if h := strings.TrimSpace(*ch.SmtpHost); strings.ContainsAny(h, "/\\\r\n\t ") {
				rej("smtp_host", "请输入服务器域名，不要填写网址或空格。")
			} else {
				set("smtp_host", h)
			}
		}
		if ch.SmtpSecurity != nil {
			switch *ch.SmtpSecurity {
			case "ssl", "tls", "none", "starttls":
				set("smtp_security", *ch.SmtpSecurity)
			default:
				rej("smtp_security", "请选择有效的连接安全方式。")
			}
		}
		if ch.FoundedOn != nil {
			if d := strings.TrimSpace(*ch.FoundedOn); d != "" {
				if _, err := time.Parse("2006-01-02", d); err != nil {
					rej("founded_on", "请输入有效的成立日期。")
				} else {
					set("founded_on", d)
				}
			} else {
				set("founded_on", "")
			}
		}
		if ch.QQGroupURL != nil {
			a := strings.TrimSpace(*ch.QQGroupURL)
			if p, err := url.Parse(a); a != "" && (err != nil || p.Scheme != "https" || p.Hostname() == "" || p.User != nil) {
				rej("qq_group_url", "QQ 群链接必须是有效的 https:// 地址。")
			} else {
				set("qq_group_url", a)
			}
		}
		for _, p := range []struct {
			f string
			v *int64
		}{{"default_share_image_id", ch.DefaultShareImageID}, {"hero_image_id", ch.HeroImageID}, {"banner_news_id", ch.BannerNewsID}, {"banner_tournaments_id", ch.BannerTournamentsID}, {"banner_members_id", ch.BannerMembersID}} {
			img(p.f, p.v)
		}
		num("max_game_accounts", ch.MaxGameAccounts, 0, 2147483647)
		if ch.ModerationImageEnabled != nil {
			set("moderation_image_enabled", *ch.ModerationImageEnabled)
		}
		num("tournament_reminder_hours", ch.TournamentReminderHours, 0, 8760)
		text("moderation_provider", ch.ModerationProvider, 64)
		text("moderation_model", ch.ModerationModel, 128)
		num("moderation_max_tokens", ch.ModerationMaxTokens, 1, 100000)
		num("moderation_timeout_seconds", ch.ModerationTimeoutSecs, 1, 300)
		num("moderation_daily_limit", ch.ModerationDailyLimit, 0, 100000)
		email("moderation_notify_email", ch.ModerationNotifyEmail)
		if ch.ModerationEnabled != nil {
			set("moderation_enabled", *ch.ModerationEnabled)
		}
		if ch.ModerationBaseURL != nil {
			a := strings.TrimSpace(*ch.ModerationBaseURL)
			if p, err := url.Parse(a); a != "" && (err != nil || p.Hostname() == "" || p.User != nil || (p.Scheme != "http" && p.Scheme != "https")) {
				rej("moderation_base_url", "请输入有效的接口地址。")
			} else {
				set("moderation_base_url", a)
			}
		}
		if ch.ModerationExtraParams != nil {
			raw := strings.TrimSpace(*ch.ModerationExtraParams)
			obj := map[string]json.RawMessage{}
			if len(raw) > 10000 || (raw != "" && (json.Unmarshal([]byte(raw), &obj) != nil || obj == nil)) {
				rej("moderation_extra_params", "请填写 JSON 对象，或留空。")
			} else {
				set("moderation_extra_params", raw)
			}
		}
		if len(sets) > 0 {
			sets, args = append(sets, "version=version+1", "updated_at=?"), append(args, db.FormatUTC(now))
			if _, err := tx.ExecContext(txCtx, `UPDATE site_settings SET `+strings.Join(sets, ",")+` WHERE id=1`, args...); err != nil {
				return err
			}
			sort.Strings(receipt.Saved)
			if err := audit.Record(txCtx, tx, ctx.Viewer.ID, "site_settings.update", "site_settings", 1, map[string]any{"fields": receipt.Saved}, now); err != nil {
				return err
			}
		}
		vals, err := s.getWith(txCtx, tx)
		receipt.Version, receipt.Values, receipt.Settings = vals.Version, vals, vals
		return err
	})
	if len(receipt.Fields) == 0 {
		receipt.Fields = nil
	}
	return receipt, err
}

func (s *Service) Update(ctx *app.Ctx, in UpdateSettingsInput) (*SiteSettingsDTO, error) {
	if ctx.Viewer == nil || !ctx.Viewer.Superuser {
		return nil, api.Forbidden()
	}
	if in.MaxGameAccounts != nil && (*in.MaxGameAccounts < 0 || *in.MaxGameAccounts > 2147483647) {
		return nil, api.InvalidFields(map[string][]string{"max_game_accounts": {"请输入有效的非负整数。"}})
	}
	if in.QQGroupURL != nil && *in.QQGroupURL != "" && !strings.HasPrefix(strings.ToLower(strings.TrimSpace(*in.QQGroupURL)), "https://") {
		return nil, api.InvalidFields(map[string][]string{"qq_group_url": {"QQ 群链接必须以 https:// 开头。"}})
	}
	if in.TournamentReminderHours != nil && *in.TournamentReminderHours < 0 {
		return nil, api.InvalidFields(map[string][]string{"tournament_reminder_hours": {"提醒小时数不能为负数。"}})
	}
	now := ctx.Now().UTC()
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var curPass, curModKey, curModBase string
		if err := tx.QueryRowContext(txCtx, `SELECT smtp_password, moderation_api_key, moderation_base_url FROM site_settings WHERE id=1`).Scan(&curPass, &curModKey, &curModBase); err != nil {
			return err
		}
		encSecret := func(cur string, clear *bool, next *string) (string, error) {
			if clear != nil && *clear {
				return "", nil
			}
			if next != nil && *next != "" {
				return crypto.Encrypt(s.fieldKey, *next)
			}
			return cur, nil
		}
		newPass, err := encSecret(curPass, in.ClearSmtpPassword, in.SmtpPassword)
		if err != nil {
			return err
		}
		newModKey, err := encSecret(curModKey, in.ClearModerationAPIKey, in.ModerationAPIKey)
		if err != nil {
			return err
		}
		if in.ModerationBaseURL != nil {
			curModBase = strings.TrimSpace(*in.ModerationBaseURL)
		}
		cols := []string{"updated_at=?", "version=version+1", "smtp_password=?", "moderation_api_key=?", "moderation_configured=?"}
		args := []any{db.FormatUTC(now), newPass, newModKey, db.BoolInt(newModKey != "" || curModBase != "")}
		for _, f := range []struct {
			col string
			p   *string
		}{
			{"site_description", in.SiteDescription}, {"from_name", in.FromName}, {"email_subject_prefix", in.EmailSubjectPrefix},
			{"smtp_host", in.SmtpHost}, {"smtp_security", in.SmtpSecurity}, {"smtp_username", in.SmtpUsername},
			{"from_address", in.FromAddress}, {"founded_on", in.FoundedOn}, {"qq_group_url", in.QQGroupURL},
			{"moderation_provider", in.ModerationProvider}, {"moderation_base_url", in.ModerationBaseURL},
			{"moderation_model", in.ModerationModel}, {"moderation_extra_params", in.ModerationExtraParams},
			{"moderation_notify_email", in.ModerationNotifyEmail},
		} {
			if f.p != nil {
				cols, args = append(cols, f.col+"=?"), append(args, strings.TrimSpace(*f.p))
			}
		}
		for _, f := range []struct {
			col string
			p   *int
		}{
			{"smtp_port", in.SmtpPort}, {"max_game_accounts", in.MaxGameAccounts}, {"tournament_reminder_hours", in.TournamentReminderHours},
			{"moderation_max_tokens", in.ModerationMaxTokens}, {"moderation_timeout_seconds", in.ModerationTimeoutSecs}, {"moderation_daily_limit", in.ModerationDailyLimit},
		} {
			if f.p != nil {
				cols, args = append(cols, f.col+"=?"), append(args, *f.p)
			}
		}
		for _, f := range []struct {
			col string
			p   *int64
		}{
			{"default_share_image_id", in.DefaultShareImageID}, {"hero_image_id", in.HeroImageID},
			{"banner_news_id", in.BannerNewsID}, {"banner_tournaments_id", in.BannerTournamentsID}, {"banner_members_id", in.BannerMembersID},
		} {
			if f.p != nil {
				cols, args = append(cols, f.col+"=?"), append(args, db.IDArg(f.p))
			}
		}
		if in.ModerationImageEnabled != nil {
			cols, args = append(cols, "moderation_image_enabled=?"), append(args, *in.ModerationImageEnabled)
		}
		if in.ModerationEnabled != nil {
			cols, args = append(cols, "moderation_enabled=?"), append(args, db.BoolInt(*in.ModerationEnabled))
		}
		if _, err := tx.ExecContext(txCtx, "UPDATE site_settings SET "+strings.Join(cols, ",")+" WHERE id=1", args...); err != nil {
			return err
		}
		raw, _ := json.Marshal(in)
		m := map[string]json.RawMessage{}
		_ = json.Unmarshal(raw, &m)
		names := make([]string, 0, len(m))
		for k := range m {
			names = append(names, k)
		}
		return audit.Record(txCtx, tx, ctx.Viewer.ID, "site_settings.update", "site_settings", 1, map[string]any{"fields": names}, now)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx.Context)
}

func (s *Service) MailConfig(ctx context.Context, fallback pmail.SMTP) (pmail.SMTP, error) {
	var cfg pmail.SMTP
	var enc string
	if err := s.d.ReadPool().QueryRowContext(ctx, `SELECT smtp_host,smtp_port,smtp_security,smtp_username,smtp_password,from_address,from_name,email_subject_prefix FROM site_settings WHERE id=1`).
		Scan(&cfg.Host, &cfg.Port, &cfg.Security, &cfg.Username, &enc, &cfg.FromAddr, &cfg.FromName, &cfg.Prefix); err != nil {
		return pmail.SMTP{}, err
	}
	if cfg.Host == "" && cfg.FromAddr == "" {
		return fallback, nil
	}
	if enc != "" {
		var err error
		if cfg.Password, err = crypto.Decrypt(s.fieldKey, enc); err != nil {
			return pmail.SMTP{}, fmt.Errorf("无法解密已保存的 SMTP 密码，请重新保存密钥。")
		}
	}
	if strings.EqualFold(cfg.Security, "tls") {
		cfg.Security = "starttls"
	} else if cfg.Security == "none" {
		cfg.Security = "plain"
	}
	cfg.Allowlist, cfg.Timeout = fallback.Allowlist, fallback.Timeout
	return cfg, nil
}

func (s *Service) SendTestEmail(ctx *app.Ctx) (string, error) {
	if ctx.Viewer == nil || !ctx.Viewer.Superuser {
		return "", api.Forbidden()
	}
	cfg, err := s.MailConfig(ctx.Context, pmail.SMTP{Timeout: 15 * time.Second})
	if err != nil {
		return "", err
	}
	if cfg.Host == "" || cfg.FromAddr == "" {
		return "", errors.New("后台尚未配置 SMTP 服务器或发件地址，请先在全站设置中填写并保存。")
	}
	if ctx.Viewer.Email == "" {
		return "", errors.New("当前账号没有绑定邮箱，无法发送测试邮件。")
	}
	letter := pmail.Letter{
		Subject:    "测试邮件",
		Lead:       "这是一封来自 SJTU-OW 管理后台的测试邮件。看到这封信说明网站的 SMTP 发信配置一切正常。",
		Paragraphs: []string{"测试时间：" + ctx.Now().In(time.FixedZone("Asia/Shanghai", 8*3600)).Format("2006-01-02 15:04:05")},
	}
	skipped, err := pmail.Deliver(ctx.Context, cfg, letter, pmail.Person{Name: ctx.Viewer.Nickname, Address: ctx.Viewer.Email}, s.siteURL, ctx.Now())
	if err != nil {
		return "", fmt.Errorf("发信失败：%w", err)
	}
	if skipped {
		return "", errors.New("由于邮箱白名单限制，测试邮件被跳过未发送。")
	}
	return fmt.Sprintf("测试邮件已成功发送到 %s。", ctx.Viewer.Email), nil
}

func (m *Module) Routes(r *api.Registry) {
	m.backupRoutes(r)
	nav := api.Nav("settings", "site")
	api.Get(r, "/api/admin/settings", api.Superuser, func(ctx *app.Ctx, _ struct{}) (struct {
		Settings *SiteSettingsDTO `json:"settings"`
	}, error) {
		s, err := m.svc.Get(ctx.Context)
		return struct {
			Settings *SiteSettingsDTO `json:"settings"`
		}{Settings: s}, err
	}, nav)
	api.Patch(r, "/api/admin/settings", api.Superuser, func(ctx *app.Ctx, in UpdateSettingsInput) (SettingsReceipt, error) {
		if in.Changes != nil {
			res, err := m.svc.patchFields(ctx, in.BaseVersion, *in.Changes)
			if err != nil {
				return SettingsReceipt{}, err
			}
			return *res, nil
		}
		s, err := m.svc.Update(ctx, in)
		if err != nil {
			return SettingsReceipt{}, err
		}
		return SettingsReceipt{Settings: s, Version: s.Version, Saved: []string{}, SavedAt: ctx.Now().UTC()}, nil
	}, nav, api.NoLimit("超管修改设置"))
	api.Post(r, "/api/admin/settings/test-email", api.Superuser, func(ctx *app.Ctx, _ struct{}) (TestEmailOut, error) {
		msg, err := m.svc.SendTestEmail(ctx)
		return TestEmailOut{Result: "ok", Message: msg}, err
	}, nav, api.NoLimit("超管测试发信"))
}
