package auth

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/pbkdf2"
)

//go:embed common-passwords.txt.gz
var commonPasswordsGZ []byte

const (
	SessionTTL, ReauthWindow, TouchEvery                         = 14 * 24 * time.Hour, 5 * time.Minute, time.Hour
	CookieName, ResetCookieName                                  = "ow_session", "ow_password_reset"
	SignupFlowCookieName, ResetCodeFlowCookieName                = "ow_signup_flow", "ow_reset_code_flow"
	argonTime, argonMemory, argonThreads, argonKeyLen, argonSalt = 2, 102400, 8, 32, 16
	argonTimeMax                                                 = 4
)

var (
	argonSlots = make(chan struct{}, 2)
	errBadHash = errors.New("认不出的密码哈希")
	commonOnce sync.Once
	commonSet  map[string]struct{}
)

type (
	Session struct {
		UserID                                   int64
		CreatedAt, ExpiresAt, ReauthAt, LastSeen time.Time
	}
	Store struct {
		db    *db.DB
		clock clock.Clock
	}
)

func setLaxCookie(w http.ResponseWriter, name, value string, maxAge int, expires time.Time, secure bool) {
	c := &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode}
	if !expires.IsZero() {
		c.Expires = expires
	}
	http.SetCookie(w, c)
}
func cookieVal(r *http.Request, name string) string {
	if c, err := r.Cookie(name); err == nil {
		return c.Value
	}
	return ""
}
func SetCookie(w http.ResponseWriter, token string, secure bool) {
	setLaxCookie(w, CookieName, token, int(SessionTTL.Seconds()), time.Time{}, secure)
}
func ClearCookie(w http.ResponseWriter, secure bool) {
	setLaxCookie(w, CookieName, "", -1, time.Time{}, secure)
}
func TokenFromRequest(r *http.Request) string      { return cookieVal(r, CookieName) }
func ResetTokenFromRequest(r *http.Request) string { return cookieVal(r, ResetCookieName) }
func IsUsable(encoded string) bool                 { return encoded != "" && !strings.HasPrefix(encoded, "!") }
func SetResetCookie(w http.ResponseWriter, token string, expires, now time.Time, secure bool) {
	setExpiringCookie(w, ResetCookieName, token, int(math.Ceil(expires.Sub(now).Seconds())), expires, secure)
}
func codeFlowName(purpose string) string {
	return map[string]string{"signup": SignupFlowCookieName, "password_reset": ResetCodeFlowCookieName}[purpose]
}
func setExpiringCookie(w http.ResponseWriter, name, token string, age int, expires time.Time, secure bool) {
	if token == "" || age <= 0 {
		token, age = "", -1
	}
	setLaxCookie(w, name, token, age, expires, secure)
}
func CodeFlowTokensFromRequest(r *http.Request) map[string]string {
	tokens := map[string]string{}
	for _, p := range []string{"signup", "password_reset"} {
		if v := cookieVal(r, codeFlowName(p)); v != "" {
			tokens[p] = v
		}
	}
	return tokens
}
func SetCodeFlowCookie(w http.ResponseWriter, purpose, token string, expires, now time.Time, secure bool) {
	if name := codeFlowName(purpose); name != "" {
		setExpiringCookie(w, name, token, int(expires.Sub(now).Seconds()), expires, secure)
	}
}
func withArgon2(ctx context.Context, fn func()) error {
	select {
	case argonSlots <- struct{}{}:
		defer func() { <-argonSlots }()
		fn()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSalt)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	var sum []byte
	if err := withArgon2(ctx, func() {
		sum = argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	}); err != nil {
		return "", err
	}
	return fmt.Sprintf("argon2$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonTime, argonThreads, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(sum)), nil
}
func Verify(ctx context.Context, encoded, password string) (bool, bool, error) {
	burn := func() (bool, bool, error) {
		return false, false, withArgon2(ctx, func() {
			_ = argon2.IDKey([]byte("unusable"), []byte("timing-pad-salt!"), argonTime, argonMemory, argonThreads, argonKeyLen)
		})
	}
	if password == "" || !IsUsable(encoded) {
		return burn()
	}
	switch {
	case strings.HasPrefix(encoded, "argon2$"):
		salt, want, tc, mem, thr, err := parseArgon2(encoded)
		if err != nil {
			return false, false, nil
		}
		var got []byte
		if err := withArgon2(ctx, func() {
			got = argon2.IDKey([]byte(password), salt, tc, mem, thr, uint32(len(want)))
		}); err != nil {
			return false, false, err
		}
		ok := subtle.ConstantTimeCompare(got, want) == 1
		return ok, ok && (tc != argonTime || mem != argonMemory || thr != argonThreads || len(want) != argonKeyLen), nil
	case strings.HasPrefix(encoded, "pbkdf2_sha256$"):
		parts := strings.Split(encoded, "$")
		if len(parts) != 4 {
			return false, false, nil
		}
		iter, err := strconv.Atoi(parts[1])
		want, err2 := base64.StdEncoding.DecodeString(parts[3])
		if err != nil || err2 != nil || iter < 1 || iter > 5_000_000 || len(want) == 0 {
			return false, false, nil
		}
		ok := subtle.ConstantTimeCompare(pbkdf2.Key([]byte(password), []byte(parts[2]), iter, len(want), sha256.New), want) == 1
		return ok, ok, nil
	default:
		return burn()
	}
}
func parseArgon2(encoded string) (salt, sum []byte, tc, mem uint32, thr uint8, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "argon2" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return nil, nil, 0, 0, 0, errBadHash
	}
	var gotM, gotT, gotP bool
	for _, part := range strings.Split(parts[3], ",") {
		k, v, ok := strings.Cut(part, "=")
		n, nerr := strconv.ParseUint(v, 10, 32)
		if !ok || nerr != nil {
			return nil, nil, 0, 0, 0, errBadHash
		}
		switch k {
		case "m":
			mem, gotM = uint32(n), true
		case "t":
			tc, gotT = uint32(n), true
		case "p":
			if n > 255 {
				return nil, nil, 0, 0, 0, errBadHash
			}
			thr, gotP = uint8(n), true
		default:
			return nil, nil, 0, 0, 0, errBadHash
		}
	}
	if !gotM || !gotT || !gotP || mem == 0 || mem > argonMemory || tc == 0 || tc > argonTimeMax || thr == 0 || thr > argonThreads {
		return nil, nil, 0, 0, 0, errBadHash
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	sum, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(salt) == 0 || len(sum) == 0 {
		return nil, nil, 0, 0, 0, errBadHash
	}
	return salt, sum, tc, mem, thr, nil
}
func Validate(password, email, nickname string) []string {
	commonOnce.Do(func() {
		commonSet = map[string]struct{}{}
		r, err := gzip.NewReader(bytes.NewReader(commonPasswordsGZ))
		if err != nil {
			panic("常见密码表读不出来：" + err.Error())
		}
		body, _ := io.ReadAll(r)
		for _, line := range strings.Split(string(body), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				commonSet[line] = struct{}{}
			}
		}
	})
	_, common := commonSet[strings.ToLower(strings.TrimSpace(password))]
	var msgs []string
	for _, c := range []struct {
		bad bool
		msg string
	}{
		{len([]rune(password)) < 8, "此密码太短，至少要包含 8 个字符。"},
		{common, "这个密码太常见了。"},
		{password != "" && !strings.ContainsFunc(password, func(r rune) bool { return !unicode.IsDigit(r) }), "这个密码完全是数字。"},
		{tooSimilar(password, email), "密码与邮箱太相似。"},
		{tooSimilar(password, nickname), "密码与昵称太相似。"},
	} {
		if c.bad {
			msgs = append(msgs, c.msg)
		}
	}
	return msgs
}
func tooSimilar(password, value string) bool {
	if value == "" || password == "" {
		return false
	}
	pwd, val := []rune(strings.ToLower(password)), strings.ToLower(value)
	for _, p := range append(strings.FieldsFunc(val, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) }), val) {
		if p == "" {
			continue
		}
		b := []rune(p)
		cnt, matches := make(map[rune]int, len(b)), 0
		for _, r := range b {
			cnt[r]++
		}
		for _, r := range pwd {
			if cnt[r] > 0 {
				cnt[r]--
				matches++
			}
		}
		if len(pwd)+len(b) == 0 || 2*float64(matches)/float64(len(pwd)+len(b)) >= 0.7 {
			return true
		}
	}
	return false
}
func (s *Session) RecentlyReauthed(now time.Time) bool {
	return s != nil && !s.ReauthAt.IsZero() && !now.Before(s.ReauthAt) && !now.After(s.ReauthAt.Add(ReauthWindow))
}
func NewStore(d *db.DB, c clock.Clock) *Store {
	if c == nil {
		c = clock.System{}
	}
	return &Store{db: d, clock: c}
}
func decodeHash(cookie string) (string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(cookie)
	if err != nil || len(raw) != 32 {
		return "", false
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), true
}
func (s *Store) Create(ctx context.Context, userID int64) (string, error) {
	return s.createWithNotice(ctx, userID, "", false)
}
func (s *Store) CreateLoginWithNotice(ctx context.Context, userID int64, notice string) (string, error) {
	return s.createWithNotice(ctx, userID, notice, true)
}
func (s *Store) createWithNotice(ctx context.Context, userID int64, notice string, login bool) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	sum, now := sha256.Sum256(raw), s.clock.Now().UTC()
	ts := db.FormatUTC(now)
	err := s.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		st := tx.Step(ctx)
		st.Exec(`INSERT INTO sessions (token_hash, user_id, created_at, expires_at, reauth_at, last_seen_at, flash_message) VALUES (?, ?, ?, ?, '', ?, ?)`,
			hex.EncodeToString(sum[:]), userID, ts, db.FormatUTC(now.Add(SessionTTL)), ts, notice)
		var n int64
		if login {
			st.ExecRows(&n, `UPDATE users SET last_login_at=? WHERE id=? AND is_active=1`, ts, userID)
			if st.Err == nil && n != 1 {
				return fmt.Errorf("账号不存在或已停用")
			}
		}
		return st.Err
	})
	return base64.RawURLEncoding.EncodeToString(raw), err
}
func (s *Store) Lookup(ctx context.Context, cookie string) (*Session, error) {
	key, ok := decodeHash(cookie)
	if !ok {
		return nil, nil
	}
	var uid int64
	var cStr, eStr, rStr, sStr string
	if err := s.db.ReadPool().QueryRowContext(ctx, `SELECT user_id, created_at, expires_at, reauth_at, last_seen_at FROM sessions WHERE token_hash = ?`, key).Scan(&uid, &cStr, &eStr, &rStr, &sStr); errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	c, err1 := db.ParseUTC(cStr)
	e, err2 := db.ParseUTC(eStr)
	ls, err3 := db.ParseUTC(sStr)
	var r time.Time
	var err4 error
	if rStr != "" {
		r, err4 = db.ParseUTC(rStr)
	}
	if err := errors.Join(err1, err2, err3, err4); err != nil || !s.clock.Now().Before(e) {
		return nil, err
	}
	return &Session{UserID: uid, CreatedAt: c, ExpiresAt: e, ReauthAt: r, LastSeen: ls}, nil
}
func (s *Store) Delete(ctx context.Context, cookie string) error {
	if key, ok := decodeHash(cookie); ok {
		return s.db.ExecTx(ctx, `DELETE FROM sessions WHERE token_hash = ?`, key)
	}
	return nil
}
func (s *Store) DeleteOthersTx(ctx context.Context, tx *db.Tx, userID int64, keepCookie string) error {
	if key, ok := decodeHash(keepCookie); ok {
		return db.Exec(ctx, tx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, key)
	}
	return s.DeleteAllTx(ctx, tx, userID)
}
func (s *Store) DeleteAllTx(ctx context.Context, tx *db.Tx, userID int64) error {
	return db.Exec(ctx, tx, `DELETE FROM sessions WHERE user_id = ?`, userID)
}
func (s *Store) MarkReauth(ctx context.Context, cookie string) error {
	if key, ok := decodeHash(cookie); ok {
		return s.db.ExecTx(ctx, `UPDATE sessions SET reauth_at = ? WHERE token_hash = ?`, db.FormatUTC(s.clock.Now().UTC()), key)
	}
	return nil
}
func (s *Store) SetNoticeTx(ctx context.Context, tx *db.Tx, userID int64, cookie, notice string) error {
	if key, ok := decodeHash(cookie); ok {
		return db.Exec(ctx, tx, `UPDATE sessions SET flash_message = ? WHERE token_hash = ? AND user_id = ?`, notice, key, userID)
	}
	return nil
}
func (s *Store) PopNotice(ctx context.Context, cookie string) (string, error) {
	key, ok := decodeHash(cookie)
	if !ok {
		return "", nil
	}
	now := db.FormatUTC(s.clock.Now())
	var notice string
	if err := s.db.ReadPool().QueryRowContext(ctx, `SELECT flash_message FROM sessions WHERE token_hash = ? AND expires_at > ?`, key, now).Scan(&notice); err != nil || notice == "" {
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return "", err
	}
	return notice, s.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT flash_message FROM sessions WHERE token_hash = ? AND expires_at > ?`, key, now).Scan(&notice); errors.Is(err, sql.ErrNoRows) || notice == "" {
			notice = ""
			return nil
		} else if err != nil {
			return err
		}
		return db.Exec(ctx, tx, `UPDATE sessions SET flash_message = '' WHERE token_hash = ?`, key)
	})
}
