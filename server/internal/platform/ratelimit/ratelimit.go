package ratelimit

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type Kind string

const (
	PerUser Kind = "per_user"
	PerIP   Kind = "per_ip"
	PerKey  Kind = "per_key"
)

type (
	Decl struct {
		Name   string
		Kind   Kind
		N      int
		Window time.Duration
	}
	Limiter interface {
		Allow(ctx context.Context, key string, d Decl) (retryAfter time.Duration, ok bool, err error)
	}
	Enforcer struct {
		db    *db.DB
		clock clock.Clock
	}
)

var (
	AuthSignup               = Decl{Name: "auth_signup", Kind: PerIP, N: 20, Window: time.Minute}
	AuthLogin                = Decl{Name: "auth_login", Kind: PerIP, N: 30, Window: time.Minute}
	AuthLoginFailedKey       = Decl{Name: "auth_login_failed_key", Kind: PerKey, N: 5, Window: 5 * time.Minute}
	AuthVerifyEmail          = Decl{Name: "auth_verify_email", Kind: PerIP, N: 10, Window: time.Minute}
	AuthResendEmailCode      = Decl{Name: "auth_resend_email_code", Kind: PerIP, N: 10, Window: time.Minute}
	AuthResendEmailCodeKey   = Decl{Name: "auth_resend_email_code_key", Kind: PerKey, N: 1, Window: 10 * time.Second}
	AuthResetPassword        = Decl{Name: "auth_reset_password", Kind: PerIP, N: 20, Window: time.Minute}
	AuthResetPasswordKey     = Decl{Name: "auth_reset_password_key", Kind: PerKey, N: 5, Window: time.Minute}
	AuthResetPasswordConfirm = Decl{Name: "auth_reset_password_confirm", Kind: PerIP, N: 20, Window: time.Minute}
	AuthChangePassword       = Decl{Name: "auth_change_password", Kind: PerUser, N: 5, Window: time.Minute}
	AuthReauthenticate       = Decl{Name: "auth_reauthenticate", Kind: PerUser, N: 10, Window: time.Minute}
	AuthManageEmail          = Decl{Name: "auth_manage_email", Kind: PerUser, N: 10, Window: time.Minute}
	AccountDeleteTry         = Decl{Name: "account_delete_try", Kind: PerUser, N: 5, Window: time.Hour}
	CommentCreateMinute      = Decl{Name: "comment_create_minute", Kind: PerUser, N: 3, Window: time.Minute}
	CommentCreateDaily       = Decl{Name: "comment_create_daily", Kind: PerUser, N: 100, Window: 24 * time.Hour}
	CommentVote              = Decl{Name: "comment_vote", Kind: PerUser, N: 60, Window: time.Minute}
	Search                   = Decl{Name: "search", Kind: PerIP, N: 30, Window: time.Minute}
	AccountExport            = Decl{Name: "account_export", Kind: PerUser, N: 5, Window: time.Hour}
	CalendarFeed             = Decl{Name: "calendar_feed", Kind: PerIP, N: 30, Window: time.Minute}
	Unsubscribe              = Decl{Name: "unsubscribe", Kind: PerIP, N: 30, Window: time.Minute}
	AvatarUpload             = Decl{Name: "avatar_upload", Kind: PerUser, N: 5, Window: 24 * time.Hour}
)

func NewEnforcer(d *db.DB, c clock.Clock) *Enforcer {
	if c == nil {
		c = clock.System{}
	}
	return &Enforcer{db: d, clock: c}
}

func sliceInfo(t time.Time, w time.Duration) (string, time.Duration) {
	var fmtStr string
	var unit time.Duration
	switch {
	case w < time.Minute:
		fmtStr, unit = "20060102T150405", w
	case w <= time.Minute:
		fmtStr, unit = "20060102T1504", time.Minute
	case w < 24*time.Hour:
		fmtStr, unit = "20060102T15", time.Hour
	default:
		fmtStr, unit = "20060102", 24*time.Hour
	}
	rem := t.Truncate(unit).Add(unit).Sub(t)
	if rem <= 0 {
		rem = time.Second
	}
	return t.Truncate(unit).Format(fmtStr), rem
}

func (e *Enforcer) Allow(ctx context.Context, key string, d Decl) (time.Duration, bool, error) {
	slice, rem := sliceInfo(e.clock.Now().UTC(), d.Window)
	bucket := d.Name + "|" + slice
	var count int64
	err := e.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		return tx.QueryRowContext(ctx, `INSERT INTO rate_counters (key, bucket, count) VALUES (?, ?, 1) ON CONFLICT (key, bucket) DO UPDATE SET count = count + 1 RETURNING count`, key, bucket).Scan(&count)
	})
	if err != nil {
		return 0, false, err
	}
	if count > int64(d.N) {
		return rem, false, nil
	}
	return 0, true, nil
}

func (e *Enforcer) Count(ctx context.Context, key string, d Decl) (int64, time.Duration, error) {
	slice, rem := sliceInfo(e.clock.Now().UTC(), d.Window)
	var count int64
	err := e.db.ReadPool().QueryRowContext(ctx, `SELECT count FROM rate_counters WHERE key = ? AND bucket = ?`, key, d.Name+"|"+slice).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, rem, nil
	}
	return count, rem, err
}

func ClientKey(r *http.Request, trusted []*net.IPNet, userID int64, kind Kind) string {
	if kind == PerUser && userID > 0 {
		return "u:" + strconv.FormatInt(userID, 10)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip != nil {
		for _, n := range trusted {
			if n.Contains(ip) {
				if real := net.ParseIP(r.Header.Get("X-Real-IP")); real != nil {
					ip = real
				}
				break
			}
		}
	}
	if ip == nil {
		return "ip:unknown"
	}
	if v4 := ip.To4(); v4 != nil {
		return "ip:" + v4.String()
	}
	if v6 := ip.To16(); v6 != nil {
		masked := make(net.IP, net.IPv6len)
		copy(masked, v6[:8])
		return "ip:" + masked.String()
	}
	return "ip:unknown"
}
