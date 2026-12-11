package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	netmail "net/mail"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/outbox"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
)

const resetGrantPurpose = "password_reset_grant"

var errBadCode = api.InvalidFields(map[string][]string{"code": {"验证码不正确。"}})

type AvatarUploader interface {
	Upload(ctx *app.Ctx, in media.UploadInput) (*media.Image, error)
	RetireUnusedUserAvatar(ctx *app.Ctx, id int64) error
	DeleteImageFiles(id int64)
}

type Service struct {
	oidcLogin     *oidcLogin
	fontCSSReader func(context.Context) (string, error)
	d             *db.DB
	store         *Store
	clock         clock.Clock
	siteURL       string
	sessions      *auth.Store
	mod           app.ModerationSink
	media         AvatarUploader
	limiter       *ratelimit.Enforcer
	codeGen       func() (code, codeHash string, err error)
}

func NewService(d *db.DB, c clock.Clock, siteURL string, sessions *auth.Store, limiter *ratelimit.Enforcer) *Service {
	if c == nil {
		c = clock.System{}
	}
	if sessions == nil {
		sessions = auth.NewStore(d, c)
	}
	return &Service{d: d, store: NewStore(d), clock: c, siteURL: siteURL, sessions: sessions, limiter: limiter, codeGen: generateEmailCode}
}

func (s *Service) Store() *Store                                             { return s.store }
func (s *Service) SetModeration(m app.ModerationSink)                        { s.mod = m }
func (s *Service) SetMedia(m AvatarUploader)                                 { s.media = m }
func (s *Service) SetFontCSSReader(fn func(context.Context) (string, error)) { s.fontCSSReader = fn }

func (s *Service) baseSiteURL() string {
	if u := strings.TrimRight(s.siteURL, "/"); u != "" {
		return u
	}
	return "https://sjtu.ow-shanghaiuniversity.com"
}

func validateEmail(raw string) bool {
	raw = strings.TrimSpace(raw)
	if len(raw) < 3 || len(raw) > 254 {
		return false
	}
	addr, err := netmail.ParseAddress(raw)
	if err != nil || addr.Address != raw {
		return false
	}
	local, domain, ok := strings.Cut(raw, "@")
	return ok && local != "" && domain != "" && !strings.Contains(domain, "@") &&
		strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

func requireValidEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", api.InvalidFields(map[string][]string{"email": {"请输入邮箱地址。"}})
	}
	if !validateEmail(trimmed) {
		return "", api.InvalidFields(map[string][]string{"email": {"请输入有效的邮箱地址。"}})
	}
	return trimmed, nil
}

func generateEmailCode() (string, string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	return code, sha256Hex(code), nil
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func resetTokenHash(token string) string {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func issueEmailCodeTx(ctx context.Context, tx *db.Tx, purpose, emailNorm, codeHash string, now, expires time.Time) error {
	st := tx.Step(ctx)
	st.Exec(`DELETE FROM email_codes WHERE purpose = ? AND email_norm = ?`, purpose, emailNorm)
	st.Exec(`INSERT INTO email_codes (purpose, email_norm, code_hash, attempts, created_at, expires_at) VALUES (?, ?, ?, 0, ?, ?)`, purpose, emailNorm, codeHash, db.FormatUTC(now), db.FormatUTC(expires))
	return st.Err
}

func clearResetCodesTx(ctx context.Context, tx *db.Tx, emailNorm string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM email_codes WHERE email_norm = ? AND purpose IN ('password_reset', ?)`, emailNorm, resetGrantPurpose)
	return err
}

type ActionOut struct {
	Result  string `json:"result"`
	Message string `json:"message"`
}

type EmailActionOut struct {
	Email   string `json:"email"`
	Message string `json:"message"`
}

type CodeFlowState struct {
	Active bool   `json:"active"`
	Email  string `json:"email,omitempty"`
}

func (s *Service) startCodeFlow(ctx *app.Ctx, purpose, email string) error {
	token, ttl := randToken32(), 15*time.Minute
	if purpose == "password_reset" {
		ttl = 3 * time.Minute
	}
	now := s.clock.Now().UTC()
	expires := now.Add(ttl)
	if err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		if oldHash := resetTokenHash(ctx.CodeFlowTokens[purpose]); oldHash != "" {
			if _, err := tx.ExecContext(c, "DELETE FROM account_code_flows WHERE token_hash=? AND purpose=?", oldHash, purpose); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(c, `INSERT INTO account_code_flows(token_hash,purpose,email_norm,created_at,expires_at) VALUES(?,?,?,?,?)`,
			resetTokenHash(token), purpose, NormalizeEmail(email), db.FormatUTC(now), db.FormatUTC(expires))
		return err
	}); err != nil {
		return err
	}
	ctx.SetCodeFlowCookie(purpose, token, expires)
	return nil
}

func (s *Service) codeFlowState(ctx context.Context, purpose, token string) (CodeFlowState, error) {
	hash := resetTokenHash(token)
	if hash == "" {
		return CodeFlowState{}, nil
	}
	var email string
	err := s.d.ReadPool().QueryRowContext(ctx, `SELECT email_norm FROM account_code_flows WHERE token_hash=? AND purpose=? AND closed=0 AND attempts<3 AND expires_at>?`,
		hash, purpose, db.FormatUTC(s.clock.Now())).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return CodeFlowState{}, nil
	}
	if err != nil {
		return CodeFlowState{}, err
	}
	return CodeFlowState{Active: true, Email: email}, nil
}

func reserveCodeFlow(ctx context.Context, tx *db.Tx, purpose, email, token string, now time.Time) (bool, error) {
	if token == "" {
		return true, nil
	}
	hash := resetTokenHash(token)
	if hash == "" {
		return false, nil
	}
	res, err := tx.ExecContext(ctx, `UPDATE account_code_flows SET attempts=attempts+1,closed=CASE WHEN attempts+1>=3 THEN 1 ELSE 0 END
		WHERE token_hash=? AND purpose=? AND email_norm=? AND closed=0 AND attempts<3 AND expires_at>?`, hash, purpose, email, db.FormatUTC(now))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func closeCodeFlow(ctx context.Context, tx *db.Tx, purpose, token string) error {
	if token == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, "UPDATE account_code_flows SET closed=1 WHERE token_hash=? AND purpose=?", resetTokenHash(token), purpose)
	return err
}

func (s *Service) CleanupCodeFlows(ctx context.Context, now time.Time) (int64, error) {
	var count int64
	err := s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(c, "DELETE FROM account_code_flows WHERE expires_at<=?", db.FormatUTC(now))
		if err != nil {
			return err
		}
		count, err = res.RowsAffected()
		return err
	})
	return count, err
}

func RevokeCodeFlowsForEmail(ctx context.Context, tx *db.Tx, email string) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM account_code_flows WHERE email_norm=?", NormalizeEmail(email))
	return err
}

func matchEmailCodeTx(ctx context.Context, tx *db.Tx, purpose, emailNorm, code string, now time.Time) (*EmailCode, bool, error) {
	c, err := getLatestEmailCode(ctx, tx, purpose, emailNorm)
	if err != nil || c == nil || !now.Before(c.ExpiresAt) || c.Attempts >= 3 {
		return nil, false, err
	}
	if subtle.ConstantTimeCompare([]byte(sha256Hex(code)), []byte(c.CodeHash)) != 1 {
		if c.Attempts+1 >= 3 {
			_, err = tx.ExecContext(ctx, `DELETE FROM email_codes WHERE id = ?`, c.ID)
			return nil, false, err
		}
		_, err = tx.ExecContext(ctx, `UPDATE email_codes SET attempts = attempts + 1 WHERE id = ?`, c.ID)
		return nil, false, err
	}
	return c, true, nil
}

type RegisterInput struct {
	Email            string `json:"email"`
	Nickname         string `json:"nickname"`
	Password         string `json:"password"`
	ConfirmPassword  string `json:"confirm_password"`
	IsSJTU           *bool  `json:"is_sjtu"`
	AgreeTerms       bool   `json:"agree_terms"`
	AgreeCrossBorder bool   `json:"agree_cross_border"`
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (*EmailActionOut, error) {
	fields := map[string][]string{}
	email, nick := strings.TrimSpace(in.Email), strings.TrimSpace(in.Nickname)
	if email == "" {
		fields["email"] = []string{"请输入邮箱地址。"}
	} else if !validateEmail(email) {
		fields["email"] = []string{"请输入有效的邮箱地址。"}
	}
	if nick == "" {
		fields["nickname"] = []string{"请输入昵称。"}
	} else if rl := len([]rune(nick)); rl < 2 || rl > 16 {
		fields["nickname"] = []string{"昵称长度需在 2 到 16 个字符之间。"}
	}
	if in.Password == "" {
		fields["password"] = []string{"请输入密码。"}
	} else if errs := auth.Validate(in.Password, email, nick); len(errs) > 0 {
		fields["password"] = errs
	}
	if in.ConfirmPassword == "" {
		fields["confirm_password"] = []string{"请再次输入密码。"}
	} else if in.ConfirmPassword != in.Password {
		fields["confirm_password"] = []string{"每次输入的密码必须相同。"}
	}
	if in.IsSJTU == nil {
		fields["is_sjtu"] = []string{"请选择是否来自上海交通大学。"}
	}
	if !in.AgreeTerms {
		fields["agree_terms"] = []string{"请阅读并同意用户协议和隐私政策。"}
	}
	if !in.AgreeCrossBorder {
		fields["agree_cross_border"] = []string{"请同意将个人信息存储在境外服务器。"}
	}
	if len(fields) > 0 {
		return nil, api.InvalidFields(fields)
	}
	pwdHash, err := auth.Hash(ctx, in.Password)
	if err != nil {
		return nil, err
	}
	code, codeHash, err := s.codeGen()
	if err != nil {
		return nil, err
	}
	emailNorm, now, siteURL := strings.ToLower(email), s.clock.Now().UTC(), s.baseSiteURL()
	err = s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		existing, err := s.store.GetByEmailNormTx(ctx, tx, emailNorm)
		if err != nil {
			return err
		}
		if existing != nil {
			_, err = outbox.Send(ctx, tx, nil, siteURL, mail.Letter{
				Subject: "这个邮箱已经注册过", Lead: fmt.Sprintf("有人用这个邮箱（%s）在 SJTU-OW 注册，但它已经注册过了，所以没有新建账号。", email),
				Paragraphs: []string{"如果你是本人，只是忘了注册过，可以直接找回密码："}, Action: []string{"找回密码", siteURL + "/accounts/password/reset/"},
				Note: "如果不是你本人的操作，请忽略这封邮件，你的账号不受影响。", Reason: "你收到这封邮件，是因为有人在本站填写了这个邮箱。",
			}, []mail.Person{{Address: email, Name: existing.Nickname}}, now)
			return err
		}
		if _, err := s.store.InsertUser(ctx, tx, &User{
			Email: email, EmailNorm: emailNorm, PasswordHash: pwdHash, Nickname: nick, IsSJTU: *in.IsSJTU,
			AgreedTermsAt: now, AgreedCrossBorderAt: now, PasswordChangedAt: &now, Version: 1, IsActive: true, ShowRank: true, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		if err := issueEmailCodeTx(ctx, tx, "signup", emailNorm, codeHash, now, now.Add(15*time.Minute)); err != nil {
			return err
		}
		_, err = outbox.Send(ctx, tx, nil, siteURL, mail.Letter{
			Subject: "邮箱验证码", Lead: "你正在注册 SJTU-OW，或者给账号换一个邮箱。请在页面上输入下面的验证码：", Code: code,
			Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在本站填写了这个邮箱。",
		}, []mail.Person{{Address: email, Name: nick}}, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &EmailActionOut{Email: email, Message: "验证码已发送至你的邮箱，15 分钟内有效。"}, nil
}

type ResendCodeInput struct {
	Email string `json:"email"`
}

func (s *Service) ResendCode(ctx context.Context, in ResendCodeInput) (*EmailActionOut, error) {
	email, err := requireValidEmail(in.Email)
	if err != nil {
		return nil, err
	}
	emailNorm := strings.ToLower(email)
	if s.limiter != nil {
		retry, ok, err := s.limiter.Allow(ctx, "email:"+emailNorm, ratelimit.AuthResendEmailCodeKey)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, api.TooManyRequests(retry)
		}
	}
	out := &EmailActionOut{Email: email, Message: "验证码已发送至你的邮箱，15 分钟内有效。"}
	u, err := s.store.GetByEmailNorm(ctx, emailNorm)
	if err != nil || u == nil || !u.IsActive {
		return out, err
	}
	now, siteURL := s.clock.Now().UTC(), s.baseSiteURL()
	if u.EmailVerifiedAt != nil {
		err = s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
			_, err := outbox.Send(ctx, tx, nil, siteURL, mail.Letter{
				Subject: "你的邮箱已完成验证", Lead: "有人在 SJTU-OW 尝试为这个邮箱重新发送验证码，但该邮箱此前已经完成了验证，无需再次验证。",
				Action: []string{"登录账号", siteURL + "/accounts/login/"}, Note: "如果你忘记了密码，可以通过找回密码重新设置。如果这不是你本人的操作，请忽略这封邮件，你的账号很安全。",
				Reason: "你收到这封邮件，是因为有人在 SJTU-OW 尝试重新发送邮箱验证码。",
			}, []mail.Person{{Address: u.Email, Name: u.Nickname}}, now)
			return err
		})
		return out, err
	}
	code, codeHash, err := s.codeGen()
	if err != nil {
		return nil, err
	}
	err = s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		if err := issueEmailCodeTx(ctx, tx, "signup", emailNorm, codeHash, now, now.Add(15*time.Minute)); err != nil {
			return err
		}
		_, err := outbox.Send(ctx, tx, nil, siteURL, mail.Letter{
			Subject: "邮箱验证码", Lead: "你的 SJTU-OW 邮箱验证码如下：", Code: code,
			Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在 SJTU-OW 申请重新发送邮箱验证码。",
		}, []mail.Person{{Address: u.Email, Name: u.Nickname}}, now)
		return err
	})
	return out, err
}

type VerifyEmailInput struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type VerifyEmailResult struct {
	Token, Message string
}

func (s *Service) VerifyEmail(ctx context.Context, in VerifyEmailInput, flowTokens ...string) (*VerifyEmailResult, error) {
	email, code := strings.TrimSpace(in.Email), strings.TrimSpace(in.Code)
	fields := map[string][]string{}
	if email == "" {
		fields["email"] = []string{"请输入邮箱地址。"}
	} else if !validateEmail(email) {
		fields["email"] = []string{"请输入有效的邮箱地址。"}
	}
	if code == "" {
		fields["code"] = []string{"请输入验证码。"}
	}
	if len(fields) > 0 {
		return nil, api.InvalidFields(fields)
	}
	emailNorm, now := strings.ToLower(email), s.clock.Now().UTC()
	var codeOK bool
	var userID int64
	err := s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		flow := ""
		if len(flowTokens) > 0 {
			flow = flowTokens[0]
		}
		if active, err := reserveCodeFlow(ctx, tx, "signup", emailNorm, flow, now); err != nil || !active {
			return err
		}
		u, err := s.store.GetByEmailNormTx(ctx, tx, emailNorm)
		if err != nil || u == nil {
			return err
		}
		if _, ok, err := matchEmailCodeTx(ctx, tx, "signup", emailNorm, code, now); err != nil || !ok {
			return err
		}
		ts := db.FormatUTC(now)
		st := tx.Step(ctx)
		st.Exec(`UPDATE users SET email_verified_at = ?, updated_at = ? WHERE id = ?`, ts, ts, u.ID)
		st.Exec(`DELETE FROM email_codes WHERE purpose = 'signup' AND email_norm = ?`, emailNorm)
		if st.Err != nil {
			return st.Err
		}
		if err := closeCodeFlow(ctx, tx, "signup", flow); err != nil {
			return err
		}
		userID, codeOK = u.ID, true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !codeOK {
		return nil, errBadCode
	}
	tok, err := s.sessions.CreateLoginWithNotice(ctx, userID, "欢迎加入社区！先在这里补全游戏 ID 和联系方式，就能报名社区活动了。")
	if err != nil {
		return nil, err
	}
	return &VerifyEmailResult{Token: tok, Message: "邮箱验证成功。接下来补全游戏 ID 和联系方式，就能报名活动了。"}, nil
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResult struct {
	Result, Token, Message string
}

func (s *Service) Login(ctx context.Context, in LoginInput) (*LoginResult, error) {
	email := strings.TrimSpace(in.Email)
	fields := map[string][]string{}
	if email == "" {
		fields["email"] = []string{"请输入邮箱地址。"}
	} else if !validateEmail(email) {
		fields["email"] = []string{"请输入有效的邮箱地址。"}
	}
	if in.Password == "" {
		fields["password"] = []string{"请输入密码。"}
	}
	if len(fields) > 0 {
		return nil, api.InvalidFields(fields)
	}
	emailNorm := strings.ToLower(email)
	if s.limiter != nil {
		if n, retry, err := s.limiter.Count(ctx, "email:"+emailNorm, ratelimit.AuthLoginFailedKey); err == nil && n >= int64(ratelimit.AuthLoginFailedKey.N) {
			return nil, api.TooManyRequests(retry)
		}
	}
	hitFail := func() {
		if s.limiter != nil {
			_, _, _ = s.limiter.Allow(ctx, "email:"+emailNorm, ratelimit.AuthLoginFailedKey)
		}
	}
	u, err := s.store.GetByEmailNorm(ctx, emailNorm)
	if err != nil {
		return nil, err
	}
	if u == nil {
		if _, _, err := auth.Verify(ctx, "", in.Password); err != nil {
			return nil, err
		}
		hitFail()
		return nil, api.Unauthorized("邮箱或密码不正确。")
	}
	ok, upgrade, err := auth.Verify(ctx, u.PasswordHash, in.Password)
	if err != nil {
		return nil, err
	}
	if !ok {
		hitFail()
		return nil, api.Unauthorized("邮箱或密码不正确。")
	}
	if !u.IsActive {
		return nil, api.NewErr(http.StatusForbidden, "account_disabled", "这个账号已被停用，有疑问请联系管理员。")
	}
	now := s.clock.Now().UTC()
	if u.EmailVerifiedAt == nil {
		code, codeHash, err := s.codeGen()
		if err != nil {
			return nil, err
		}
		err = s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
			if err := issueEmailCodeTx(ctx, tx, "signup", emailNorm, codeHash, now, now.Add(15*time.Minute)); err != nil {
				return err
			}
			_, err := outbox.Send(ctx, tx, nil, s.baseSiteURL(), mail.Letter{
				Subject: "邮箱验证码", Lead: "有人用这个邮箱登录 SJTU-OW，但它还没有验证过。请输入下面的验证码完成验证：", Code: code,
				Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在本站用这个邮箱登录。",
			}, []mail.Person{{Address: u.Email, Name: u.Nickname}}, now)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &LoginResult{Result: "verify_required", Message: "这个邮箱还没验证过，新的验证码已发到邮箱。"}, nil
	}
	if upgrade {
		newHash, err := auth.Hash(ctx, in.Password)
		if err != nil {
			return nil, err
		}
		ts := db.FormatUTC(now)
		if err := s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, password_changed_at = ?, updated_at = ? WHERE id = ?`, newHash, ts, ts, u.ID)
			return err
		}); err != nil {
			return nil, err
		}
	}
	tok, err := s.sessions.CreateLoginWithNotice(ctx, u.ID, "")
	if err != nil {
		return nil, err
	}
	return &LoginResult{Result: "ok", Token: tok}, nil
}

type ResetPasswordInput struct {
	Email string `json:"email"`
}

type ResetPasswordConfirmInput struct {
	Email           string `json:"email"`
	Code            string `json:"code"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirm_password"`
}

type ResetPasswordConfirmResult struct {
	Result, Message string
}

type ResetCodeInput struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type ResetGrant struct {
	Token     string
	ExpiresAt time.Time
}

type CompleteResetInput struct {
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirm_password"`
}

type ResetState struct {
	Verified bool   `json:"verified"`
	Email    string `json:"email,omitempty"`
}

func (s *Service) RequestPasswordReset(ctx context.Context, in ResetPasswordInput) (*EmailActionOut, error) {
	email, err := requireValidEmail(in.Email)
	if err != nil {
		return nil, err
	}
	emailNorm := strings.ToLower(email)
	if s.limiter != nil {
		retry, ok, err := s.limiter.Allow(ctx, "email:"+emailNorm, ratelimit.AuthResetPasswordKey)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, api.TooManyRequests(retry)
		}
	}
	out := &EmailActionOut{Email: email, Message: "如果该邮箱已注册，我们已向其发送了找回密码验证码。"}
	now, siteURL := s.clock.Now().UTC(), s.baseSiteURL()
	u, err := s.store.GetByEmailNorm(ctx, emailNorm)
	if err != nil {
		return nil, err
	}
	if u == nil {
		err = s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
			_, err := outbox.Send(ctx, tx, nil, siteURL, mail.Letter{
				Subject: "这个邮箱还没有注册", Lead: "有人用这个邮箱在 SJTU-OW 申请了账号操作（比如找回密码），但这个邮箱还没有注册过。",
				Paragraphs: []string{"如果不是你本人的操作，请忽略这封邮件。想加入的话，可以用这个邮箱注册："}, Action: []string{"注册", siteURL + "/accounts/signup/"},
				Note: "如果这不是你本人的操作，请忽略这封邮件。", Reason: "你收到这封邮件，是因为有人在本站填写了这个邮箱。",
			}, []mail.Person{{Address: email, Name: ""}}, now)
			return err
		})
		return out, err
	}
	if !u.IsActive {
		return out, nil
	}
	code, codeHash, err := s.codeGen()
	if err != nil {
		return nil, err
	}
	err = s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		if err := clearResetCodesTx(ctx, tx, emailNorm); err != nil {
			return err
		}
		if err := issueEmailCodeTx(ctx, tx, "password_reset", emailNorm, codeHash, now, now.Add(3*time.Minute)); err != nil {
			return err
		}
		_, err := outbox.Send(ctx, tx, nil, siteURL, mail.Letter{
			Subject: "找回密码验证码", Lead: "你正在重置 SJTU-OW 账号的密码。请在页面上输入下面的验证码：", Code: code,
			Note: "验证码 3 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，你的密码不会改变。", Reason: "你收到这封邮件，是因为有人用这个邮箱申请了找回密码。",
		}, []mail.Person{{Address: u.Email, Name: u.Nickname}}, now)
		return err
	})
	return out, err
}

func (s *Service) VerifyPasswordResetCode(ctx context.Context, in ResetCodeInput, flowTokens ...string) (*ResetGrant, error) {
	email, code := NormalizeEmail(in.Email), strings.TrimSpace(in.Code)
	fields := map[string][]string{}
	if !validateEmail(email) {
		fields["email"] = []string{"请输入有效的邮箱地址。"}
	}
	if code == "" {
		fields["code"] = []string{"请输入验证码。"}
	}
	if len(fields) > 0 {
		return nil, api.InvalidFields(fields)
	}
	token, now, passed := randToken32(), s.clock.Now().UTC(), false
	var expiry time.Time
	err := s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		flow := ""
		if len(flowTokens) > 0 {
			flow = flowTokens[0]
		}
		if active, err := reserveCodeFlow(ctx, tx, "password_reset", email, flow, now); err != nil || !active {
			return err
		}
		u, err := s.store.GetByEmailNormTx(ctx, tx, email)
		if err != nil || u == nil || !u.IsActive {
			return err
		}
		c, ok, err := matchEmailCodeTx(ctx, tx, "password_reset", email, code, now)
		if err != nil || !ok {
			return err
		}
		if err := clearResetCodesTx(ctx, tx, email); err != nil {
			return err
		}
		if err := issueEmailCodeTx(ctx, tx, resetGrantPurpose, email, resetTokenHash(token), now, c.ExpiresAt); err != nil {
			return err
		}
		if err := closeCodeFlow(ctx, tx, "password_reset", flow); err != nil {
			return err
		}
		passed, expiry = true, c.ExpiresAt
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !passed {
		return nil, errBadCode
	}
	return &ResetGrant{Token: token, ExpiresAt: expiry}, nil
}

func (s *Service) PasswordResetState(ctx context.Context, token string) (*ResetState, error) {
	hash := resetTokenHash(token)
	if hash == "" {
		return &ResetState{}, nil
	}
	var email string
	err := s.d.ReadPool().QueryRowContext(ctx, `SELECT u.email FROM email_codes c JOIN users u ON u.email_norm = c.email_norm
		WHERE c.purpose = ? AND c.code_hash = ? AND c.expires_at > ? AND u.is_active = 1`, resetGrantPurpose, hash, db.FormatUTC(s.clock.Now())).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return &ResetState{}, nil
	}
	if err != nil {
		return nil, err
	}
	return &ResetState{Verified: true, Email: email}, nil
}

func (s *Service) applyPasswordResetTx(ctx context.Context, tx *db.Tx, u *User, pwdHash string, now time.Time) error {
	ts := db.FormatUTC(now)
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, password_changed_at = ?, email_verified_at = COALESCE(email_verified_at, ?), updated_at = ? WHERE id = ?`, pwdHash, ts, ts, ts, u.ID); err != nil {
		return err
	}
	if err := clearResetCodesTx(ctx, tx, u.EmailNorm); err != nil {
		return err
	}
	return s.sessions.DeleteAllTx(ctx, tx, u.ID)
}

func (s *Service) CompletePasswordReset(ctx context.Context, token string, in CompleteResetInput) (*ResetPasswordConfirmResult, error) {
	state, err := s.PasswordResetState(ctx, token)
	if err != nil {
		return nil, err
	}
	if !state.Verified {
		return nil, errBadCode
	}
	fields := map[string][]string{}
	if in.Password == "" {
		fields["password"] = []string{"请输入新密码。"}
	} else if errs := auth.Validate(in.Password, state.Email, ""); len(errs) > 0 {
		fields["password"] = errs
	}
	if in.Password != in.ConfirmPassword {
		fields["confirm_password"] = []string{"每次输入的密码必须相同。"}
	}
	if len(fields) > 0 {
		return nil, api.InvalidFields(fields)
	}
	pwdHash, err := auth.Hash(ctx, in.Password)
	if err != nil {
		return nil, err
	}
	now, passed := s.clock.Now().UTC(), false
	err = s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		u, err := s.store.GetByEmailNormTx(ctx, tx, NormalizeEmail(state.Email))
		if err != nil || u == nil || !u.IsActive {
			return err
		}
		grant, err := getLatestEmailCode(ctx, tx, resetGrantPurpose, u.EmailNorm)
		if err != nil || grant == nil || !now.Before(grant.ExpiresAt) || subtle.ConstantTimeCompare([]byte(grant.CodeHash), []byte(resetTokenHash(token))) != 1 {
			return err
		}
		if err := s.applyPasswordResetTx(ctx, tx, u, pwdHash, now); err != nil {
			return err
		}
		passed = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !passed {
		return nil, errBadCode
	}
	return &ResetPasswordConfirmResult{Result: "ok", Message: "密码重置成功，请使用新密码登录。"}, nil
}

func (s *Service) ResetPasswordConfirm(ctx context.Context, in ResetPasswordConfirmInput) (*ResetPasswordConfirmResult, error) {
	email, code := strings.TrimSpace(in.Email), strings.TrimSpace(in.Code)
	fields := map[string][]string{}
	if email == "" {
		fields["email"] = []string{"请输入邮箱地址。"}
	} else if !validateEmail(email) {
		fields["email"] = []string{"请输入有效的邮箱地址。"}
	}
	if code == "" {
		fields["code"] = []string{"请输入验证码。"}
	}
	if in.Password == "" {
		fields["password"] = []string{"请输入新密码。"}
	} else if in.Password != in.ConfirmPassword {
		fields["confirm_password"] = []string{"每次输入的密码必须相同。"}
	} else if errs := auth.Validate(in.Password, email, ""); len(errs) > 0 {
		fields["password"] = errs
	}
	if len(fields) > 0 {
		return nil, api.InvalidFields(fields)
	}
	pwdHash, err := auth.Hash(ctx, in.Password)
	if err != nil {
		return nil, err
	}
	emailNorm, now, codeOK := strings.ToLower(email), s.clock.Now().UTC(), false
	err = s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		u, err := s.store.GetByEmailNormTx(ctx, tx, emailNorm)
		if err != nil || u == nil || !u.IsActive {
			return err
		}
		if _, ok, err := matchEmailCodeTx(ctx, tx, "password_reset", emailNorm, code, now); err != nil || !ok {
			return err
		}
		if err := s.applyPasswordResetTx(ctx, tx, u, pwdHash, now); err != nil {
			return err
		}
		codeOK = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !codeOK {
		return nil, errBadCode
	}
	return &ResetPasswordConfirmResult{Result: "ok", Message: "密码重置成功，请使用新密码登录。"}, nil
}

type ChangePasswordInput struct {
	OldPassword     string `json:"old_password"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirm_password"`
}

func (s *Service) ChangePassword(ctx *app.Ctx, in ChangePasswordInput) (*ActionOut, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	fields := map[string][]string{}
	if in.OldPassword == "" {
		fields["old_password"] = []string{"请输入当前密码。"}
	}
	if in.Password == "" {
		fields["password"] = []string{"请输入新密码。"}
	}
	if in.ConfirmPassword == "" {
		fields["confirm_password"] = []string{"请再次输入新密码。"}
	} else if in.Password != in.ConfirmPassword {
		fields["confirm_password"] = []string{"每次输入的密码必须相同。"}
	}
	if in.OldPassword != "" && in.Password != "" && in.OldPassword == in.Password {
		fields["password"] = []string{"新密码不能与当前密码相同。"}
	}
	if len(fields) > 0 {
		return nil, api.InvalidFields(fields)
	}
	u, err := s.store.GetByID(ctx.Context, ctx.Viewer.ID)
	if err != nil {
		return nil, err
	}
	if u == nil || !u.IsActive {
		return nil, api.Unauthorized("要先登录")
	}
	ok, _, err := auth.Verify(ctx.Context, u.PasswordHash, in.OldPassword)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, api.InvalidFields(map[string][]string{"old_password": {"请输入当前密码。"}})
	}
	if errs := auth.Validate(in.Password, u.Email, u.Nickname); len(errs) > 0 {
		return nil, api.InvalidFields(map[string][]string{"password": errs})
	}
	pwdHash, err := auth.Hash(ctx.Context, in.Password)
	if err != nil {
		return nil, err
	}
	ts := db.FormatUTC(s.clock.Now().UTC())
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(txCtx, `UPDATE users SET password_hash = ?, password_changed_at = ?, updated_at = ? WHERE id = ?`, pwdHash, ts, ts, u.ID); err != nil {
			return err
		}
		if err := clearResetCodesTx(txCtx, tx, u.EmailNorm); err != nil {
			return err
		}
		if err := s.sessions.DeleteOthersTx(txCtx, tx, u.ID, ctx.SessionToken); err != nil {
			return err
		}
		return s.sessions.SetNoticeTx(txCtx, tx, u.ID, ctx.SessionToken, "密码已修改，其他设备上的登录已退出。")
	}); err != nil {
		return nil, err
	}
	return &ActionOut{Result: "ok", Message: "密码修改成功。"}, nil
}

func (s *Service) Logout(ctx *app.Ctx) (*ActionOut, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	if ctx.SessionToken != "" {
		if err := s.sessions.Delete(ctx.Context, ctx.SessionToken); err != nil {
			return nil, err
		}
	}
	ctx.ClearSessionCookie()
	return &ActionOut{Result: "ok", Message: "已退出登录。"}, nil
}

func (s *Service) BuildViewer(ctx context.Context, userID int64) (*app.Viewer, error) {
	if userID <= 0 {
		return nil, nil
	}
	u, err := s.store.GetByID(ctx, userID)
	if err != nil || u == nil {
		return nil, err
	}
	if !u.IsActive {
		return &app.Viewer{ID: u.ID, Disabled: true}, nil
	}
	storedRoles, err := s.store.GetUserRoles(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	userRules, err := s.store.GetFeatureUserRules(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	roleRestrs, err := s.store.GetFeatureRoleRestrictions(ctx)
	if err != nil {
		return nil, err
	}
	canSubmit, _ := CanUse(u, FeatureArticleSubmit, userRules, roleRestrs, storedRoles)
	caps, rolesMap, deniedMap := map[app.Cap]struct{}{}, map[string]struct{}{}, map[app.Feature]struct{}{}
	for _, r := range append(append([]string(nil), storedRoles...), DerivedRoles(u.IsSJTU, u.IsActive, u.EmailVerified(), canSubmit)...) {
		rolesMap[r] = struct{}{}
		for _, c := range CapsForRole(r) {
			caps[c] = struct{}{}
		}
	}
	for feat := range allFeatures {
		if allowed, _ := CanUse(u, feat, userRules, roleRestrs, storedRoles); !allowed {
			deniedMap[feat] = struct{}{}
		}
	}
	return &app.Viewer{
		ID: u.ID, Nickname: u.Nickname, Email: visibleAccountEmail(u.Email),
		EmailVerified: u.EmailVerified(), Superuser: u.IsSuperuser,
		Caps: caps, Roles: rolesMap, FeatureDenied: deniedMap,
	}, nil
}

type ReauthInput struct {
	Password string `json:"password"`
}

func (s *Service) Reauthenticate(ctx *app.Ctx, in ReauthInput) (*ActionOut, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	if match, _, err := auth.Verify(ctx.Context, u.PasswordHash, in.Password); err != nil || !match {
		return nil, api.InvalidFields(map[string][]string{"password": {"密码不正确。"}})
	}
	if ctx.SessionToken != "" {
		if err := s.sessions.MarkReauth(ctx.Context, ctx.SessionToken); err != nil {
			return nil, err
		}
	}
	return &ActionOut{Result: "ok", Message: "重新认证成功。"}, nil
}

type EmailState struct {
	Email           string `json:"email"`
	PendingEmail    string `json:"pending_email,omitempty"`
	Reauthenticated bool   `json:"reauthenticated"`
}

type RequestEmailChangeInput struct {
	NewEmail string `json:"new_email"`
}

type ConfirmEmailChangeInput struct {
	Code string `json:"code"`
}

func (s *Service) EmailChangeState(ctx *app.Ctx) (*EmailState, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	sess, err := s.sessions.Lookup(ctx.Context, ctx.SessionToken)
	if err != nil {
		return nil, err
	}
	out := &EmailState{Email: visibleAccountEmail(u.Email), Reauthenticated: sess != nil && sess.UserID == u.ID && sess.RecentlyReauthed(s.clock.Now())}
	ec, err := scanEmailChange(s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT user_id, new_email, new_email_norm, code_hash, attempts, created_at, expires_at FROM email_changes WHERE user_id = ?`, u.ID))
	if err != nil {
		return nil, err
	}
	if ec != nil && s.clock.Now().Before(ec.ExpiresAt) && ec.Attempts < 3 {
		out.PendingEmail = ec.NewEmail
	}
	return out, nil
}

func (s *Service) RequestEmailChange(ctx *app.Ctx, in RequestEmailChangeInput) (*ActionOut, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	sess, err := s.sessions.Lookup(ctx.Context, ctx.SessionToken)
	if err != nil {
		return nil, err
	}
	if sess == nil || sess.UserID != ctx.Viewer.ID || !sess.RecentlyReauthed(s.clock.Now()) {
		return nil, api.NewErr(400, "reauth_required", "请先重新认证当前密码（5 分钟内有效）。")
	}
	trimmed := strings.TrimSpace(in.NewEmail)
	if !validateEmail(trimmed) {
		return nil, api.InvalidFields(map[string][]string{"new_email": {"请输入有效的邮箱地址。"}})
	}
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	norm := NormalizeEmail(trimmed)
	if norm == u.EmailNorm {
		return nil, api.InvalidFields(map[string][]string{"new_email": {"新邮箱不能与当前邮箱相同。"}})
	}
	code, codeHash, err := s.codeGen()
	if err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		existing, err := s.store.GetByEmailNormTx(txCtx, tx, norm)
		if err != nil {
			return err
		}
		occupied := existing != nil && existing.ID != u.ID
		storedHash := codeHash
		if occupied {
			storedHash = ""
		}
		if _, err := tx.ExecContext(txCtx, `INSERT INTO email_changes (user_id, new_email, new_email_norm, code_hash, attempts, created_at, expires_at)
			VALUES (?, ?, ?, ?, 0, ?, ?) ON CONFLICT (user_id) DO UPDATE SET
			new_email=excluded.new_email, new_email_norm=excluded.new_email_norm, code_hash=excluded.code_hash, attempts=0, created_at=excluded.created_at, expires_at=excluded.expires_at`,
			u.ID, trimmed, norm, storedHash, db.FormatUTC(now), db.FormatUTC(now.Add(15*time.Minute))); err != nil || occupied {
			return err
		}
		_, err = outbox.Send(txCtx, tx, nil, s.siteURL, mail.Letter{
			Subject: "验证你的新邮箱", Lead: "你正在更换 SJTU-OW 账号的登录邮箱。请在页面上输入下面的验证码：", Code: code,
			Note: "验证码 15 分钟内有效、最多尝试 3 次。如果这不是你本人的操作，请忽略这封邮件。", Reason: "你收到这封邮件，是因为有人申请将此邮箱绑定为 SJTU-OW 账号。",
		}, []mail.Person{{Address: trimmed, Name: u.Nickname}}, now)
		return err
	}); err != nil {
		return nil, err
	}
	return &ActionOut{Result: "ok", Message: "验证码已发送至新邮箱。"}, nil
}

func (s *Service) CancelEmailChange(ctx *app.Ctx) (*ActionOut, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled {
		return nil, api.Unauthorized("要先登录")
	}
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(txCtx, `DELETE FROM email_changes WHERE user_id = ?`, ctx.Viewer.ID)
		return err
	}); err != nil {
		return nil, err
	}
	return &ActionOut{Result: "ok", Message: "已取消修改邮箱。"}, nil
}

func (s *Service) ConfirmEmailChange(ctx *app.Ctx, in ConfirmEmailChangeInput) (*ActionOut, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, api.Unauthorized("要先登录")
	}
	code := strings.TrimSpace(in.Code)
	if len(code) != 6 {
		return nil, api.InvalidFields(map[string][]string{"code": {"请输入 6 位数字验证码。"}})
	}
	now := s.clock.Now().UTC()
	var validation error
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		ec, err := scanEmailChange(tx.QueryRowContext(txCtx, `SELECT user_id, new_email, new_email_norm, code_hash, attempts, created_at, expires_at FROM email_changes WHERE user_id = ?`, ctx.Viewer.ID))
		if err != nil {
			return err
		}
		delEC := func() error {
			_, e := tx.ExecContext(txCtx, `DELETE FROM email_changes WHERE user_id = ?`, ctx.Viewer.ID)
			return e
		}
		if ec == nil || !now.Before(ec.ExpiresAt) || ec.Attempts >= 3 {
			validation = api.InvalidFields(map[string][]string{"code": {"验证码已失效，请重新申请。"}})
			return delEC()
		}
		if subtle.ConstantTimeCompare([]byte(sha256Hex(code)), []byte(ec.CodeHash)) != 1 {
			validation = api.InvalidFields(map[string][]string{"code": {"验证码不正确。"}})
			if ec.Attempts+1 >= 3 {
				return delEC()
			}
			_, e := tx.ExecContext(txCtx, `UPDATE email_changes SET attempts = attempts + 1 WHERE user_id = ?`, ctx.Viewer.ID)
			return e
		}
		u, err := s.store.GetByIDTx(txCtx, tx, ctx.Viewer.ID)
		if err != nil {
			return err
		}
		if u == nil || !u.IsActive {
			return api.Unauthorized("账号不存在或已停用")
		}
		existing, err := s.store.GetByEmailNormTx(txCtx, tx, ec.NewEmailNorm)
		if err != nil {
			return err
		}
		if existing != nil && existing.ID != u.ID {
			return api.InvalidFields(map[string][]string{"code": {"该邮箱已被占用。"}})
		}
		ts := db.FormatUTC(now)
		if _, err := tx.ExecContext(txCtx, `UPDATE users SET email=?, email_norm=?, email_verified_at=?, updated_at=? WHERE id=?`, ec.NewEmail, ec.NewEmailNorm, ts, ts, u.ID); err != nil {
			return err
		}
		if err := clearResetCodesTx(txCtx, tx, u.EmailNorm); err != nil {
			return err
		}
		if err := s.sessions.SetNoticeTx(txCtx, tx, u.ID, ctx.SessionToken, "邮箱修改成功。"); err != nil {
			return err
		}
		return delEC()
	})
	if err != nil {
		return nil, err
	}
	if validation != nil {
		return nil, validation
	}
	return &ActionOut{Result: "ok", Message: "邮箱修改成功。"}, nil
}

func (s *Service) VerifyUserEmailDirectly(ctx context.Context, email string) error {
	u, err := s.store.GetByEmailNorm(ctx, NormalizeEmail(email))
	if err != nil {
		return err
	}
	if u == nil {
		return fmt.Errorf("用户 %s 不存在", email)
	}
	ts := db.FormatUTC(s.clock.Now().UTC())
	return s.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(txCtx, `UPDATE users SET email_verified_at = ?, updated_at = ? WHERE id = ?`, ts, ts, u.ID)
		return err
	})
}
