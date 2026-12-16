package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
)

const (
	maxBody                                  = int64(1 << 20)
	IdemTTL                                  = 24 * time.Hour
	HealthDiskMinFree                        = 0.20
	HealthHeartbeatStale, HealthBacklogAfter = 120 * time.Second, 10 * time.Minute
	LimitPerUser, LimitPerIP, LimitPerKey    = "per_user", "per_ip", "per_key"
)

type (
	LimitDecl struct {
		Name, Kind string
		N          int
		Window     time.Duration
	}
	Limiter interface {
		Allow(ctx context.Context, key string, d LimitDecl) (retryAfter time.Duration, ok bool, err error)
	}
	LimitEnforcer struct {
		db    *db.DB
		clock clock.Clock
	}
	IdemOutcome int
	IdemReceipt struct {
		Status int
		Body   []byte
	}
	IdemStore struct {
		db    *db.DB
		clock clock.Clock
	}
)

const (
	IdemCreated IdemOutcome = iota
	IdemReplay
	IdemBusy
	IdemMismatch
)

var (
	RLAuthSignup               = LimitDecl{"auth_signup", LimitPerIP, 20, time.Minute}
	RLAuthLogin                = LimitDecl{"auth_login", LimitPerIP, 30, time.Minute}
	RLAuthLoginFailedKey       = LimitDecl{"auth_login_failed_key", LimitPerKey, 5, 5 * time.Minute}
	RLAuthVerifyEmail          = LimitDecl{"auth_verify_email", LimitPerIP, 10, time.Minute}
	RLAuthResendEmailCode      = LimitDecl{"auth_resend_email_code", LimitPerIP, 10, time.Minute}
	RLAuthResendEmailCodeKey   = LimitDecl{"auth_resend_email_code_key", LimitPerKey, 1, 10 * time.Second}
	RLAuthResetPassword        = LimitDecl{"auth_reset_password", LimitPerIP, 20, time.Minute}
	RLAuthResetPasswordKey     = LimitDecl{"auth_reset_password_key", LimitPerKey, 5, 5 * time.Minute}
	RLAuthResetPasswordConfirm = LimitDecl{"auth_reset_password_confirm", LimitPerIP, 20, time.Minute}
	RLAuthChangePassword       = LimitDecl{"auth_change_password", LimitPerUser, 5, time.Minute}
	RLAuthReauthenticate       = LimitDecl{"auth_reauthenticate", LimitPerUser, 10, time.Minute}
	RLAuthManageEmail          = LimitDecl{"auth_manage_email", LimitPerUser, 10, time.Minute}
	RLAccountDeleteTry         = LimitDecl{"account_delete_try", LimitPerUser, 5, time.Hour}
	RLCommentCreateMinute      = LimitDecl{"comment_create_minute", LimitPerUser, 3, time.Minute}
	RLCommentCreateDaily       = LimitDecl{"comment_create_daily", LimitPerUser, 100, 24 * time.Hour}
	RLCommentVote              = LimitDecl{"comment_vote", LimitPerUser, 60, time.Minute}
	RLSearch                   = LimitDecl{"search", LimitPerIP, 30, time.Minute}
	RLAccountExport            = LimitDecl{"account_export", LimitPerUser, 5, time.Hour}
	RLCalendarFeed             = LimitDecl{"calendar_feed", LimitPerIP, 30, time.Minute}
	RLUnsubscribe              = LimitDecl{"unsubscribe", LimitPerIP, 30, time.Minute}
	RLAvatarUpload             = LimitDecl{"avatar_upload", LimitPerUser, 5, 24 * time.Hour}
)

func NewLimiter(d *db.DB, c clock.Clock) *LimitEnforcer {
	return &LimitEnforcer{db: d, clock: If[clock.Clock](c != nil, c, clock.System{})}
}
func sliceInfo(t time.Time, w time.Duration) (string, time.Duration) {
	fmtStr, unit := "20060102", 24*time.Hour
	switch {
	case w < time.Minute:
		fmtStr, unit = "20060102T150405", w
	case w <= time.Minute:
		fmtStr, unit = "20060102T1504", time.Minute
	case w < 24*time.Hour:
		fmtStr, unit = "20060102T15", time.Hour
	}
	return t.Truncate(unit).Format(fmtStr), max(t.Truncate(unit).Add(unit).Sub(t), time.Second)
}
func (e *LimitEnforcer) Allow(ctx context.Context, key string, d LimitDecl) (time.Duration, bool, error) {
	slice, rem := sliceInfo(e.clock.Now().UTC(), d.Window)
	var count int64
	if err := e.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		return tx.QueryRowContext(ctx, `INSERT INTO rate_counters (key, bucket, count) VALUES (?, ?, 1) ON CONFLICT (key, bucket) DO UPDATE SET count = count + 1 RETURNING count`, key, d.Name+"|"+slice).Scan(&count)
	}); err != nil {
		return 0, false, err
	}
	return If(count > int64(d.N), rem, 0), count <= int64(d.N), nil
}
func (e *LimitEnforcer) Count(ctx context.Context, key string, d LimitDecl) (int64, time.Duration, error) {
	slice, rem := sliceInfo(e.clock.Now().UTC(), d.Window)
	var count int64
	err := e.db.ReadPool().QueryRowContext(ctx, `SELECT count FROM rate_counters WHERE key = ? AND bucket = ?`, key, d.Name+"|"+slice).Scan(&count)
	return count, rem, If(errors.Is(err, sql.ErrNoRows), nil, err)
}
func LimitClientKey(r *http.Request, trusted []*net.IPNet, userID int64, kind string) string {
	if kind == LimitPerUser && userID > 0 {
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
	if v4 := ip.To4(); ip != nil && v4 != nil {
		return "ip:" + v4.String()
	} else if v6 := ip.To16(); ip != nil && v6 != nil {
		masked := make(net.IP, net.IPv6len)
		copy(masked, v6[:8])
		return "ip:" + masked.String()
	}
	return "ip:unknown"
}

func NewIdemStore(d *db.DB, c clock.Clock) *IdemStore {
	return &IdemStore{db: d, clock: If[clock.Clock](c != nil, c, clock.System{})}
}
func (s *IdemStore) Claim(ctx context.Context, userID int64, key, method, path string) (IdemOutcome, *IdemReceipt, error) {
	now, outcome := s.clock.Now(), IdemCreated
	var receipt *IdemReceipt
	err := s.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		var status int
		var body, m, p, createdAt string
		err := tx.QueryRowContext(ctx, `SELECT status, response, method, path, created_at FROM idempotency_keys WHERE user_id = ? AND key = ?`, userID, key).Scan(&status, &body, &m, &p, &createdAt)
		if errors.Is(err, sql.ErrNoRows) {
			return db.Exec(ctx, tx, `INSERT INTO idempotency_keys (user_id, key, method, path, status, response, created_at) VALUES (?, ?, ?, ?, 0, '', ?)`, userID, key, method, path, db.FormatUTC(now))
		}
		if err != nil {
			return err
		}
		if created, perr := db.ParseUTC(createdAt); perr == nil && now.Sub(created) > IdemTTL {
			return db.Exec(ctx, tx, `UPDATE idempotency_keys SET method = ?, path = ?, status = 0, response = '', created_at = ? WHERE user_id = ? AND key = ?`, method, path, db.FormatUTC(now), userID, key)
		}
		if m != method || p != path {
			outcome = IdemMismatch
		} else if status == 0 {
			outcome = IdemBusy
		} else {
			outcome, receipt = IdemReplay, &IdemReceipt{Status: status, Body: []byte(body)}
		}
		return nil
	})
	return outcome, receipt, err
}
func (s *IdemStore) Complete(ctx context.Context, userID int64, key string, status int, body []byte) error {
	return s.db.ExecTx(ctx, `UPDATE idempotency_keys SET status = ?, response = ?, created_at = ? WHERE user_id = ? AND key = ? AND status = 0`, status, string(body), db.FormatUTC(s.clock.Now()), userID, key)
}
func (s *IdemStore) Release(ctx context.Context, userID int64, key string) error {
	return s.db.ExecTx(ctx, `DELETE FROM idempotency_keys WHERE user_id = ? AND key = ? AND status = 0`, userID, key)
}

type ID int64

var (
	idPattern = regexp.MustCompile(`^[0-9]{1,18}$`)
	timeType  = reflect.TypeOf(time.Time{})
)

func ParseID(s string) (ID, bool) {
	if !idPattern.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return ID(n), err == nil
}
func WalkFields(t reflect.Type, fn func(reflect.StructField, []int)) {
	var walk func(reflect.Type, []int)
	walk = func(cur reflect.Type, prefix []int) {
		for cur.Kind() == reflect.Pointer {
			cur = cur.Elem()
		}
		if cur.Kind() != reflect.Struct {
			return
		}
		for i := range cur.NumField() {
			f, idx := cur.Field(i), append(append([]int(nil), prefix...), i)
			if f.Anonymous && f.Tag.Get("json") == "" && f.Type.Kind() == reflect.Struct && f.Type != timeType {
				walk(f.Type, idx)
			} else {
				fn(f, idx)
			}
		}
	}
	walk(t, nil)
}
func LegacyErrorPage(w http.ResponseWriter, status int) {
	title, body := If(status == http.StatusForbidden, "没有权限", "页面不存在"), If(status == http.StatusForbidden, `<h1>没有权限</h1><p>你没有权限查看这个页面。</p><p>如果尚未登录，请先登录后再试。</p><div class="actions"><a href="/accounts/login/">去登录</a><a class="secondary" href="/">回到首页</a></div>`, `<h1>页面不存在</h1><p>内容可能已经下线，或者网址有误。</p><div class="actions"><a href="/">回到首页</a><a class="secondary" href="/tournaments/">查看赛事</a><a class="secondary" href="/teams/">浏览战队</a></div>`)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="zh-Hans"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="theme-color" content="#151c2e"><title>%s · SJTU-OW</title><link rel="icon" href="/assets/ow/crest-favicon.svg" type="image/svg+xml" sizes="any"><link rel="icon" href="/assets/ow/crest-favicon.ico" sizes="48x48"><link rel="stylesheet" href="/static/css/error.css"></head><body><header><a href="/" class="brand"><svg class="mark" viewBox="0 0 256 256" aria-hidden="true"><circle cx="128" cy="128" r="128" fill="#fff"/><circle cx="128" cy="128" r="124" fill="none" stroke="#1F4E9E" stroke-width="3.2"/><circle cx="128" cy="128" r="119" fill="none" stroke="#1F4E9E" stroke-width="1.8"/><circle cx="128" cy="128" r="78" fill="none" stroke="#1F4E9E" stroke-width="13" stroke-dasharray="6.2 6.05"/><circle cx="128" cy="128" r="74.5" fill="none" stroke="#1F4E9E" stroke-width="6.2"/><path fill="#F99E1A" d="M87.49 70.49A70.35 70.35 0 0 1 168.51 70.49L156.69 85.95A50.90 50.90 0 0 0 99.31 85.95Z"/><path fill="#41454B" d="M172.88 73.83A70.35 70.35 0 1 1 83.12 73.83L94.95 89.29A50.90 50.90 0 0 0 83.53 152.77L116.50 119.80L125.95 91.20L125.95 136.60L95.43 167.12A50.90 50.90 0 0 0 160.57 167.12L130.05 136.60L130.05 91.20L139.50 119.80L172.47 152.77A50.90 50.90 0 0 0 161.05 89.29Z"/></svg>SJTU-OW</a></header><main><p class="code" aria-hidden="true">%d</p>%s</main></body></html>`, title, status, body)
}

type (
	Error struct {
		Status        int
		Code, Message string
		Fields        map[string][]string
		Current       any
		Header        http.Header
	}
	FieldErrors map[string][]string
	Check       struct{ Err error }
	IDIn        struct {
		ID ID `path:"id"`
	}
	BaseVersionIn struct {
		BaseVersion int64 `json:"base_version"`
	}
	IDVersionIn struct {
		IDIn
		BaseVersion int64 `json:"base_version"`
	}
	PatchFor[T any] struct {
		ID          ID    `path:"id"`
		BaseVersion int64 `json:"base_version"`
		Changes     T     `json:"changes"`
	}
	BodyPatchFor[T any] struct {
		BaseVersion int64 `json:"base_version"`
		Changes     T     `json:"changes"`
	}
	PatchIn        = PatchFor[map[string]any]
	BodyPatchIn    = BodyPatchFor[map[string]any]
	PageOut[T any] struct {
		Items    []T `json:"items"`
		Total    int `json:"total"`
		Page     int `json:"page"`
		PageSize int `json:"page_size"`
	}
	ResultOut struct {
		Result string `json:"result"`
	}
	ActionOut struct {
		Result  string `json:"result"`
		Message string `json:"message"`
	}
	Current[T any] struct {
		Version int64 `json:"version"`
		Values  T     `json:"values"`
	}
	PatchOut[T any] struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		Values  T                   `json:"values"`
		SavedAt time.Time           `json:"saved_at"`
	}
	OptPatchOut[T any] struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		Values  *T                  `json:"values,omitempty"`
		SavedAt time.Time           `json:"saved_at"`
	}
	Gate interface {
		check(v *app.Viewer) *Error
		Describe() string
	}
	fnGate struct {
		desc string
		fn   func(*app.Viewer) *Error
	}
	ViewerResolver func(*http.Request) *app.Viewer
	RouteOption    func(*Route)
	HandlerOption  func(*handlerCfg)
	rawRoute       struct {
		method, pattern string
		limits          []LimitDecl
		h               http.HandlerFunc
	}
	Registry struct {
		routes []*Route
		raws   []*rawRoute
	}
	Route struct {
		BodyBytesLimit                   int64
		Method, Pattern, NoLimitStr, Nav string
		Gate                             Gate
		Budget                           int
		Limits                           []LimitDecl
		PathParams                       []string
		InType, OutType                  reflect.Type
		bind                             func(handlerCfg) http.HandlerFunc
	}
	handlerCfg struct {
		resolve       ViewerResolver
		limiter       Limiter
		idem          *IdemStore
		trusted       []*net.IPNet
		secureCookies bool
		db            *db.DB
		siteURL       string
	}
)

func (e *Error) Error() string {
	return If(len(e.Fields) > 0, fmt.Sprintf("api %d %s: %s %v", e.Status, e.Code, e.Message, e.Fields), fmt.Sprintf("api %d %s: %s", e.Status, e.Code, e.Message))
}
func NewErr(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}
func Invalid(msg string) *Error      { return NewErr(http.StatusBadRequest, "invalid", msg) }
func Unauthorized(msg string) *Error { return NewErr(http.StatusUnauthorized, "unauthorized", msg) }
func Forbidden() *Error              { return NewErr(http.StatusForbidden, "forbidden", "没有权限做这件事") }
func NotFound(msg string) *Error     { return NewErr(http.StatusNotFound, "not_found", msg) }
func Stale(cur any) *Error {
	return &Error{Status: http.StatusConflict, Code: "stale", Message: "另一个人刚改过，已换成最新内容。", Current: cur}
}
func InvalidFields(f map[string][]string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "invalid_fields", Message: "有几处要改", Fields: f}
}
func FieldErr(key, msg string) *Error { return InvalidFields(map[string][]string{key: {msg}}) }
func TooManyRequests(retry time.Duration) *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "太快了，稍后再试", Header: http.Header{"Retry-After": []string{strconv.Itoa(max(int(math.Ceil(retry.Seconds())), 1))}}}
}
func Found(err error, msg string) error {
	return If[error](errors.Is(err, sql.ErrNoRows), NotFound(msg), err)
}
func ExecOne(ctx context.Context, q db.DBTX, notFoundMsg, query string, args ...any) error {
	n, err := db.ExecRows(ctx, q, query, args...)
	return If[error](err == nil && n == 0, NotFound(notFoundMsg), err)
}
func DecodeDataURL(raw, errMsg string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "data:") {
		if _, after, ok := strings.Cut(s, ","); ok {
			s = after
		}
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) == 0 {
		return nil, Invalid(errMsg)
	}
	return b, nil
}
func Require[T any](v *T, err error, msg string) (*T, error) {
	if err == nil && v == nil {
		return nil, NotFound(msg)
	}
	return v, err
}
func ErrOr(err, fallback error) error { return If(err != nil, err, fallback) }
func OK(err error) (ResultOut, error) { return ResultOut{Result: "ok"}, err }
func Action(msg string, err error) (*ActionOut, error) {
	return If(err != nil, nil, &ActionOut{Result: "ok", Message: msg}), err
}
func SetHeaders(w http.ResponseWriter, kv ...string) {
	for i := 0; i+1 < len(kv); i += 2 {
		w.Header().Set(kv[i], kv[i+1])
	}
}
func If[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}
func ClampPage(page, size, defSize, maxSize int) (int, int) {
	return max(page, 1), min(If(size < 1, defSize, size), maxSize)
}
func RequireLogin(ctx *app.Ctx) (*app.Viewer, error) {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return nil, Unauthorized("要先登录")
	}
	return ctx.Viewer, nil
}
func RequireCap(ctx *app.Ctx, cap app.Cap) (*app.Viewer, error) {
	v, err := RequireLogin(ctx)
	if err != nil || !v.HasCap(cap) {
		return nil, ErrOr(err, Forbidden())
	}
	return v, nil
}
func RequireSuper(ctx *app.Ctx) (*app.Viewer, error) {
	v, err := RequireLogin(ctx)
	if err != nil || !v.Superuser {
		return nil, ErrOr(err, Forbidden())
	}
	return v, nil
}
func (f FieldErrors) AddIf(cond bool, key string, msgs ...string) bool {
	if cond && len(msgs) > 0 {
		f[key] = msgs
		return true
	}
	return false
}
func (f FieldErrors) CheckErr(key string, err error) bool {
	return err != nil && f.AddIf(true, key, err.Error())
}
func (f FieldErrors) Err() error { return If[error](len(f) > 0, InvalidFields(f), nil) }
func (c *Check) Set(err error) bool {
	if c.Err == nil && err != nil {
		c.Err = err
	}
	return c.Err != nil
}
func (c *Check) If(bad bool, err error) bool {
	if c.Err == nil && bad {
		c.Err = err
	}
	return c.Err != nil
}
func (c *Check) Bad(bad bool, msg string) bool { return c.If(bad, Invalid(msg)) }
func writeError(w http.ResponseWriter, err *Error) {
	w.Header().Set("Content-Type", "application/json")
	for k, vs := range err.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(err.Status)
	payload := map[string]any{"error": map[string]string{"code": err.Code, "message": err.Message}}
	if len(err.Fields) > 0 {
		payload["fields"] = err.Fields
	}
	if err.Current != nil {
		payload["current"] = err.Current
	}
	_ = json.NewEncoder(w).Encode(payload)
}
func (g fnGate) check(v *app.Viewer) *Error { return g.fn(v) }
func (g fnGate) Describe() string           { return g.desc }

var (
	Public Gate = fnGate{"Public（公开）", func(*app.Viewer) *Error { return nil }}
	Member Gate = fnGate{"Member（登录成员）", func(v *app.Viewer) *Error {
		return If(v == nil || v.Disabled || v.ID <= 0, Unauthorized("要先登录"), nil)
	}}
	Verified Gate = fnGate{"Verified（已验证成员）", func(v *app.Viewer) *Error {
		if err := Member.check(v); err != nil {
			return err
		}
		return If(!v.EmailVerified && !v.Superuser, Forbidden(), nil)
	}}
	Superuser Gate = fnGate{"Superuser（超级管理员）", func(v *app.Viewer) *Error {
		if err := Member.check(v); err != nil {
			return err
		}
		return If(!v.Superuser, Forbidden(), nil)
	}}
)

func Feature(f app.Feature) Gate {
	return fnGate{fmt.Sprintf("Feature(%s)", f), func(v *app.Viewer) *Error {
		if err := Member.check(v); err != nil {
			return err
		}
		return If(!v.CanUse(f), Forbidden(), nil)
	}}
}
func Cap(caps ...app.Cap) Gate {
	names := make([]string, len(caps))
	for i, c := range caps {
		names[i] = string(c)
	}
	return fnGate{fmt.Sprintf("Cap(%s)", strings.Join(names, ", ")), func(v *app.Viewer) *Error {
		if err := Member.check(v); err != nil {
			return err
		}
		for _, c := range caps {
			if !v.HasCap(c) {
				return Forbidden()
			}
		}
		return nil
	}}
}
func Raw(g *Registry, method, pattern string, limits []LimitDecl, h http.HandlerFunc) {
	g.raws = append(g.raws, &rawRoute{method: method, pattern: pattern, limits: limits, h: h})
}
func BodyLimit(bytes int64) RouteOption {
	if bytes < 1 || bytes > 16<<20 {
		panic("API request body limit must be between 1 and 16MB")
	}
	return func(r *Route) { r.BodyBytesLimit = bytes }
}
func Budget(n int) RouteOption                        { return func(r *Route) { r.Budget = n } }
func Limit(d ...LimitDecl) RouteOption                { return func(r *Route) { r.Limits = append(r.Limits, d...) } }
func NoLimit(reason string) RouteOption               { return func(r *Route) { r.NoLimitStr = reason } }
func Nav(section, tab string) RouteOption             { return func(r *Route) { r.Nav = section + "/" + tab } }
func WithLimiter(l Limiter) HandlerOption             { return func(c *handlerCfg) { c.limiter = l } }
func WithIdempotency(s *IdemStore) HandlerOption      { return func(c *handlerCfg) { c.idem = s } }
func WithTrustedProxies(n []*net.IPNet) HandlerOption { return func(c *handlerCfg) { c.trusted = n } }
func WithLetters(d *db.DB, siteURL string) HandlerOption {
	return func(c *handlerCfg) { c.db, c.siteURL = d, siteURL }
}
func WithSecureCookies(on bool) HandlerOption { return func(c *handlerCfg) { c.secureCookies = on } }
func (g *Registry) Routes() []*Route          { return g.routes }
func (r *Route) Allowed(v *app.Viewer) bool {
	return r != nil && r.Gate != nil && r.Gate.check(v) == nil
}
func Get[In, Out any](g *Registry, p string, gate Gate, h func(*app.Ctx, In) (Out, error), opts ...RouteOption) {
	handle(g, http.MethodGet, p, gate, h, opts...)
}
func Post[In, Out any](g *Registry, p string, gate Gate, h func(*app.Ctx, In) (Out, error), opts ...RouteOption) {
	handle(g, http.MethodPost, p, gate, h, opts...)
}
func Patch[In, Out any](g *Registry, p string, gate Gate, h func(*app.Ctx, In) (Out, error), opts ...RouteOption) {
	handle(g, http.MethodPatch, p, gate, h, opts...)
}
func Put[In, Out any](g *Registry, p string, gate Gate, h func(*app.Ctx, In) (Out, error), opts ...RouteOption) {
	handle(g, http.MethodPut, p, gate, h, opts...)
}
func Delete[In, Out any](g *Registry, p string, gate Gate, h func(*app.Ctx, In) (Out, error), opts ...RouteOption) {
	handle(g, http.MethodDelete, p, gate, h, opts...)
}
func handle[In, Out any](g *Registry, method, pattern string, gate Gate, h func(*app.Ctx, In) (Out, error), opts ...RouteOption) {
	if gate == nil {
		panic("接口没声明门：" + method + " " + pattern)
	}
	rt := &Route{Method: method, Pattern: pattern, Gate: gate, PathParams: pathParamsOf(pattern), InType: reflect.TypeOf(*new(In)), OutType: reflect.TypeOf(*new(Out))}
	validateIn[In](rt)
	for _, opt := range opts {
		opt(rt)
	}
	if method != http.MethodGet && len(rt.Limits) == 0 && rt.NoLimitStr == "" {
		panic("写接口没声明限流（api.Limit 或 api.NoLimit）：" + method + " " + pattern)
	}
	rt.bind = func(cfg handlerCfg) http.HandlerFunc {
		return func(w http.ResponseWriter, req *http.Request) {
			viewer := cfg.resolve(req)
			if rt.Pattern == "/api/auth/verify-email/state" || rt.Pattern == "/api/auth/reset-password/code-state" {
				w.Header().Set("Cache-Control", "no-store")
			}
			var rid [8]byte
			_, _ = rand.Read(rid[:])
			ctx := &app.Ctx{Context: req.Context(), Viewer: viewer, Clock: clock.System{}, RequestID: hex.EncodeToString(rid[:]), SessionToken: auth.TokenFromRequest(req), ResetToken: auth.ResetTokenFromRequest(req), CodeFlowTokens: auth.CodeFlowTokensFromRequest(req)}
			if err := gate.check(viewer); err != nil {
				writeError(w, err)
				return
			}
			if method != http.MethodGet && viewer != nil && viewer.ID > 0 && !viewer.Disabled {
				ctx.Letters = mail.Open(viewer.ID)
			}
			if cfg.limiter != nil {
				var uid int64
				if viewer != nil {
					uid = viewer.ID
				}
				for _, d := range rt.Limits {
					if retry, ok, err := cfg.limiter.Allow(ctx.Context, LimitClientKey(req, cfg.trusted, uid, d.Kind), d); err != nil || !ok {
						writeError(w, If(err != nil, asAPIError(err), TooManyRequests(retry)))
						return
					}
				}
			}
			claimed, idemKey := false, ""
			if cfg.idem != nil && rt.Method != http.MethodGet && viewer != nil {
				if idemKey = req.Header.Get("Idempotency-Key"); idemKey != "" {
					outcome, receipt, err := cfg.idem.Claim(ctx.Context, viewer.ID, idemKey, rt.Method, req.URL.Path)
					if err != nil {
						writeError(w, asAPIError(err))
						return
					}
					switch outcome {
					case IdemReplay:
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(receipt.Status)
						_, _ = w.Write(receipt.Body)
						return
					case IdemBusy:
						writeError(w, NewErr(http.StatusConflict, "duplicate", "同样的请求还在处理，等它一下"))
						return
					case IdemMismatch:
						writeError(w, Invalid("这个幂等键用过别的地址"))
						return
					}
					claimed = true
				}
			}
			var in In
			err := bindRequest(w, req, rt, &in)
			var out Out
			if err == nil {
				out, err = h(ctx, in)
			}
			var body []byte
			if err == nil {
				body, err = json.Marshal(nonNil(out))
			}
			if err != nil {
				if claimed {
					if rErr := cfg.idem.Release(ctx.Context, viewer.ID, idemKey); rErr != nil {
						slog.Error("幂等认领没释放掉", "err", rErr.Error())
					}
				}
				writeError(w, asAPIError(err))
				return
			}
			if ctx.Letters != nil && ctx.Letters.Held > 0 {
				body = settleLetters(cfg, ctx, body)
			}
			if claimed {
				if err := cfg.idem.Complete(ctx.Context, viewer.ID, idemKey, http.StatusOK, body); err != nil {
					slog.Error("幂等回执没存上", "err", err.Error())
				}
			}
			if ctx.ShouldClearSessionCookie() {
				auth.ClearCookie(w, cfg.secureCookies)
			}
			for _, tok := range ctx.DrainSessionCookies() {
				auth.SetCookie(w, tok, cfg.secureCookies)
			}
			for _, cookie := range ctx.DrainCodeFlowCookies() {
				auth.SetCodeFlowCookie(w, cookie.Purpose, cookie.Token, cookie.ExpiresAt, ctx.Now(), cfg.secureCookies)
			}
			if cookie := ctx.DrainResetCookie(); cookie != nil {
				auth.SetResetCookie(w, cookie.Token, cookie.ExpiresAt, ctx.Now(), cfg.secureCookies)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
		}
	}
	g.routes = append(g.routes, rt)
}
func (g *Registry) Handler(resolve ViewerResolver, opts ...HandlerOption) http.Handler {
	cfg := handlerCfg{resolve: resolve}
	for _, opt := range opts {
		opt(&cfg)
	}
	mux := http.NewServeMux()
	for _, rt := range g.routes {
		mux.HandleFunc(rt.Method+" "+rt.Pattern, rt.bind(cfg))
	}
	for _, rr := range g.raws {
		mux.HandleFunc(rr.method+" "+rr.pattern, func(w http.ResponseWriter, req *http.Request) {
			if cfg.limiter != nil {
				for _, d := range rr.limits {
					retry, ok, err := cfg.limiter.Allow(req.Context(), LimitClientKey(req, cfg.trusted, 0, d.Kind), d)
					if err != nil {
						slog.Error("限流出错", "err", err.Error())
						http.Error(w, "服务器开小差了，稍后再试", http.StatusInternalServerError)
						return
					}
					if !ok {
						w.Header().Set("Retry-After", strconv.Itoa(max(int(retry.Seconds()), 1)))
						http.Error(w, "请求太频繁，稍后再试", http.StatusTooManyRequests)
						return
					}
				}
			}
			rr.h(w, req)
		})
	}
	return http.NewCrossOriginProtection().Handler(mux)
}
func asAPIError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	slog.Error("接口内部错误", "err", err.Error())
	return NewErr(http.StatusInternalServerError, "internal", "服务器开小差了，稍后再试")
}
func pathParamsOf(pattern string) []string {
	var names []string
	for rest := pattern; ; {
		i := strings.IndexByte(rest, '{')
		j := If(i >= 0, strings.IndexByte(rest[max(i, 0):], '}'), -1)
		if i < 0 || j < 0 {
			return names
		}
		names, rest = append(names, rest[i+1:i+j]), rest[i+j+1:]
	}
}
func validateIn[In any](rt *Route) {
	t := reflect.TypeOf(*new(In))
	if t.Kind() != reflect.Struct {
		panic("In 必须是结构体：" + rt.Method + " " + rt.Pattern)
	}
	WalkFields(t, func(f reflect.StructField, _ []int) {
		if p, ok := f.Tag.Lookup("path"); ok {
			if f.Type != reflect.TypeOf(ID(0)) && f.Type.Kind() != reflect.String {
				panic("path 字段的类型必须是 api.ID 或 string：" + rt.Method + " " + rt.Pattern + " 字段 " + f.Name)
			}
			if !slices.Contains(rt.PathParams, p) {
				panic("path 标签的参数不在地址里：" + rt.Method + " " + rt.Pattern + " 字段 " + f.Name)
			}
		} else if _, hasJSON := f.Tag.Lookup("json"); hasJSON && rt.Method == http.MethodGet {
			panic("GET 的 In 不许有 json 字段（GET 不收请求体）：" + rt.Pattern + " 字段 " + f.Name)
		}
	})
}
func bindRequest(w http.ResponseWriter, req *http.Request, rt *Route, in any) error {
	v := reflect.ValueOf(in)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return Invalid("请求解析失败")
	}
	v = v.Elem()
	hasBody := false
	WalkFields(v.Type(), func(f reflect.StructField, _ []int) {
		_, p := f.Tag.Lookup("path")
		_, q := f.Tag.Lookup("query")
		_, j := f.Tag.Lookup("json")
		hasBody = hasBody || (!p && !q && j)
	})
	if hasBody {
		limit := If(rt.BodyBytesLimit > 0, rt.BodyBytesLimit, maxBody)
		if !strings.HasPrefix(req.Header.Get("Content-Type"), "application/json") {
			return Invalid("请求体得是 JSON（Content-Type: application/json）")
		}
		if req.Body == nil || req.ContentLength == 0 {
			return Invalid("请求体是空的")
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, req.Body, limit))
		dec.DisallowUnknownFields()
		if err := dec.Decode(in); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				return Invalid("请求体太大，最多 " + strconv.FormatInt(limit/(1<<20), 10) + " MB")
			}
			msg, _, _ := strings.Cut(err.Error(), ":")
			return Invalid("请求体读不懂：" + strings.TrimPrefix(msg, "json "))
		}
	}
	q := req.URL.Query()
	var bindErr error
	WalkFields(v.Type(), func(f reflect.StructField, idx []int) {
		if bindErr != nil {
			return
		}
		fv := v.FieldByIndex(idx)
		if key, ok := f.Tag.Lookup("query"); ok {
			if val := q.Get(key); val != "" {
				switch fv.Kind() {
				case reflect.String:
					fv.SetString(val)
				case reflect.Int, reflect.Int64:
					if n, err := strconv.ParseInt(val, 10, 64); err == nil {
						fv.SetInt(n)
					}
				case reflect.Bool:
					fv.SetBool(val == "true" || val == "1")
				}
			}
		}
		if p, ok := f.Tag.Lookup("path"); ok {
			rawVal := req.PathValue(p)
			if f.Type == reflect.TypeOf(ID(0)) {
				if id, ok := ParseID(rawVal); ok {
					fv.SetInt(int64(id))
				} else {
					bindErr = NotFound("地址不对")
				}
			} else if f.Type.Kind() == reflect.String {
				if rawVal == "" {
					bindErr = NotFound("地址不对")
				} else {
					fv.SetString(rawVal)
				}
			}
		}
	})
	return bindErr
}
func settleLetters(cfg handlerCfg, ctx *app.Ctx, body []byte) []byte {
	batch := ctx.Letters
	if ctx.ShouldClearSessionCookie() {
		if cfg.db != nil {
			if err := cfg.db.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
				_, _, err := mail.SendAll(txCtx, tx, batch.Key, cfg.siteURL, ctx.Now())
				return err
			}); err != nil {
				slog.Error("待发信没有代发出去", "err", err.Error())
			}
		}
		return body
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil || obj == nil {
		return body
	}
	obj["letters"], _ = json.Marshal(map[string]any{"batch": batch.Key, "count": batch.Held})
	if merged, err := json.Marshal(obj); err == nil {
		return merged
	}
	return body
}
func nonNil(out any) any {
	v := reflect.ValueOf(out)
	if !v.IsValid() {
		return out
	}
	cp := reflect.New(v.Type()).Elem()
	cp.Set(v)
	fillNil(cp, 0)
	return cp.Interface()
}
func fillNil(v reflect.Value, depth int) {
	if depth > 32 {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			fillNil(v.Elem(), depth+1)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() {
				fillNil(f, depth+1)
			}
		}
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return
		}
		if v.IsNil() && v.CanSet() {
			v.Set(reflect.MakeSlice(v.Type(), 0, 0))
		}
		for i := range v.Len() {
			fillNil(v.Index(i), depth+1)
		}
	case reflect.Map:
		if v.IsNil() && v.CanSet() {
			v.Set(reflect.MakeMap(v.Type()))
		}
	}
}

type (
	AuditEntry struct {
		ID         int64           `json:"id"`
		ActorID    *int64          `json:"actor_id"`
		Action     string          `json:"action"`
		ObjectType string          `json:"object_type"`
		ObjectID   int64           `json:"object_id"`
		Data       json.RawMessage `json:"data"`
		CreatedAt  time.Time       `json:"created_at"`
	}
	AuditEntryWithActor struct {
		Label string `json:"label"`
		AuditEntry
		ActorNickname string `json:"actor_nickname"`
		ActorEmail    string `json:"actor_email"`
	}
	AuditQueryInput struct {
		Action, ObjectType string
		ActorID            *int64
		Since, Until       *time.Time
		Page, PageSize     int
	}
	AuditQueryResult struct {
		Actions []string `json:"actions"`
		PageOut[AuditEntryWithActor]
	}
	ListLogIn struct {
		Action     string `query:"action"`
		ActorID    *int64 `query:"actor_id"`
		ObjectType string `query:"object_type"`
		Since      string `query:"since"`
		Until      string `query:"until"`
		Page       int    `query:"page"`
		PageSize   int    `query:"page_size"`
	}
)

var AuditActionCatalog = []string{
	"tournaments.publish", "tournaments.finish", "tournaments.cancel", "tournaments.announce", "articles.announce",
	"users.deactivate", "users.reactivate", "tournaments.notify_participants", "moderation.handle", "moderation.ask_author",
	"wagtail.create", "wagtail.edit", "wagtail.delete", "wagtail.apitoken.create", "wagtail.apitoken.revoke",
	"wagtail.publish", "wagtail.publish.scheduled", "wagtail.unpublish", "wagtail.unpublish.scheduled",
	"wagtail.lock", "wagtail.unlock", "wagtail.moderation.approve", "wagtail.moderation.reject",
	"wagtail.rename", "wagtail.revert", "wagtail.copy", "wagtail.copy_for_translation", "wagtail.create_alias", "wagtail.convert_alias", "wagtail.move", "wagtail.reorder",
	"wagtail.publish.schedule", "wagtail.schedule.cancel", "wagtail.view_restriction.create", "wagtail.view_restriction.edit", "wagtail.view_restriction.delete",
	"wagtail.comments.create", "wagtail.comments.edit", "wagtail.comments.delete", "wagtail.comments.resolve",
	"wagtail.comments.create_reply", "wagtail.comments.edit_reply", "wagtail.comments.delete_reply",
	"wagtail.workflow.start", "wagtail.workflow.approve", "wagtail.workflow.reject", "wagtail.workflow.resume", "wagtail.workflow.cancel",
}

func Audit(ctx context.Context, tx *db.Tx, actor int64, action, objectType string, objectID int64, data any, at time.Time) error {
	raw := []byte("{}")
	if data != nil {
		var err error
		if raw, err = json.Marshal(data); err != nil {
			return err
		}
	}
	return db.Exec(ctx, tx, `INSERT INTO audit_log (actor_id, action, object_type, object_id, data, created_at) VALUES (?, ?, ?, ?, ?, ?)`, If[any](actor > 0, actor, nil), action, objectType, objectID, string(raw), db.FormatUTC(at))
}
func AuditFor(ctx context.Context, q db.DBTX, objectType string, objectID int64) ([]AuditEntry, error) {
	return db.QueryAll(ctx, q, func(sc db.Scanner) (e AuditEntry, err error) {
		var data, at string
		err = sc.Scan(&e.ID, &e.ActorID, &e.Action, &e.ObjectType, &e.ObjectID, &data, &at)
		e.Data, e.CreatedAt = json.RawMessage(data), db.MustTime(at)
		return e, err
	}, `SELECT id, actor_id, action, object_type, object_id, data, created_at FROM audit_log WHERE object_type = ? AND object_id = ? ORDER BY id`, objectType, objectID)
}
func AuditQuery(ctx context.Context, q db.DBTX, in AuditQueryInput) (*AuditQueryResult, error) {
	page, pageSize := ClampPage(in.Page, in.PageSize, 50, 100)
	var where []string
	var args []any
	add := func(cond bool, sql string, val any) {
		if cond {
			where, args = append(where, sql), append(args, val)
		}
	}
	add(in.Action != "", "a.action = ?", in.Action)
	if in.ActorID != nil && *in.ActorID > 0 {
		add(true, "a.actor_id = ?", *in.ActorID)
	}
	add(in.ObjectType != "", "a.object_type = ?", in.ObjectType)
	if in.Since != nil && !in.Since.IsZero() {
		add(true, "a.created_at >= ?", db.FormatUTC(*in.Since))
	}
	if in.Until != nil && !in.Until.IsZero() {
		add(true, "a.created_at < ?", db.FormatUTC(*in.Until))
	}
	wc := If(len(where) > 0, "WHERE "+strings.Join(where, " AND "), "")
	total, err := db.Count(ctx, q, "SELECT COUNT(*) FROM audit_log a "+wc, args...)
	if err != nil {
		return nil, fmt.Errorf("统计审计日志总数失败: %w", err)
	}
	items, err := db.QueryAll(ctx, q, func(sc db.Scanner) (it AuditEntryWithActor, err error) {
		aid, dStr, atStr := sql.NullInt64{}, "", ""
		err = sc.Scan(&it.ID, &aid, &it.Action, &it.ObjectType, &it.ObjectID, &dStr, &atStr, &it.ActorNickname, &it.ActorEmail, &it.Label)
		it.ActorID, it.Data, it.CreatedAt = db.NullInt64(aid), json.RawMessage(dStr), db.MustTime(atStr)
		return it, err
	}, `SELECT a.id,a.actor_id,a.action,a.object_type,a.object_id,a.data,a.created_at,COALESCE(u.nickname,''),COALESCE(u.email,''),COALESCE(json_extract(a.data,'$.label'),json_extract(a.data,'$.title'),json_extract(a.data,'$.name'),CASE a.object_type WHEN 'article' THEN (SELECT title FROM pages WHERE id=a.object_id) WHEN 'page' THEN (SELECT title FROM pages WHERE id=a.object_id) WHEN 'user' THEN (SELECT nickname FROM users WHERE id=a.object_id) WHEN 'tournament' THEN (SELECT title FROM tournaments WHERE id=a.object_id) WHEN 'member_group' THEN (SELECT name FROM member_groups WHERE id=a.object_id) WHEN 'font' THEN (SELECT display_name FROM font_families WHERE id=a.object_id) ELSE NULL END,a.object_type || ' #' || a.object_id) FROM audit_log a LEFT JOIN users u ON u.id=a.actor_id `+wc+` ORDER BY a.created_at DESC,COALESCE(json_extract(a.data,'$.legacy_id'),a.id) DESC,a.id DESC LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return nil, fmt.Errorf("查询审计日志列表失败: %w", err)
	}
	actions, known := append([]string{}, AuditActionCatalog...), map[string]bool{}
	for _, a := range actions {
		known[a] = true
	}
	extra, err := db.QueryCol[string](ctx, q, `SELECT DISTINCT action FROM audit_log ORDER BY action`)
	if err != nil {
		return nil, err
	}
	for _, a := range extra {
		if !known[a] {
			actions, known[a] = append(actions, a), true
		}
	}
	return &AuditQueryResult{Actions: actions, PageOut: PageOut[AuditEntryWithActor]{Items: items, Total: total, Page: page, PageSize: pageSize}}, nil
}
func parseAuditBound(raw string, addDay bool) *time.Time {
	if raw == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return &t
	}
	if t, err := time.ParseInLocation("2006-01-02", raw, time.FixedZone("Asia/Shanghai", 8*3600)); err == nil {
		if addDay {
			t = t.Add(24 * time.Hour)
		}
		return &t
	}
	return nil
}
func AuditRoutes(r *Registry, d *db.DB) {
	Get(r, "/api/admin/log", Superuser, func(ctx *app.Ctx, in ListLogIn) (*AuditQueryResult, error) {
		return AuditQuery(ctx.Context, d.ReadPool(), AuditQueryInput{Action: in.Action, ActorID: in.ActorID, ObjectType: in.ObjectType, Since: parseAuditBound(in.Since, false), Until: parseAuditBound(in.Until, true), Page: in.Page, PageSize: in.PageSize})
	}, Nav("settings", "log"))
}

type (
	HealthResult struct {
		Status string                 `json:"status"`
		Checks map[string]HealthCheck `json:"checks"`
		OK     bool                   `json:"-"`
	}
	HealthCheck struct {
		OK     bool   `json:"ok"`
		Detail string `json:"detail,omitempty"`
	}
	probeRollback struct{}
)

func (probeRollback) Error() string { return "health probe rollback" }

var readDisk = func(path string) (uint64, uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), uint64(st.Blocks) * uint64(st.Bsize), nil
}

func HealthReport(ctx context.Context, d *db.DB, dataDir string, now time.Time, detail bool) HealthResult {
	checks := map[string]HealthCheck{"database": checkDatabase(ctx, d), "disk": checkDisk(dataDir), "worker_heartbeat": checkHeartbeat(ctx, d, now), "task_backlog": checkBacklog(ctx, d, now)}
	ok := true
	for name, c := range checks {
		ok = ok && c.OK
		if !detail {
			c.Detail = ""
			checks[name] = c
		}
	}
	return HealthResult{Status: If(ok, "ok", "error"), Checks: checks, OK: ok}
}
func checkDatabase(ctx context.Context, d *db.DB) HealthCheck {
	err := d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		st := tx.Step(ctx)
		var n int
		st.Exec(`INSERT INTO health_probe (token) VALUES ('__healthz__')`)
		st.Count(&n, `SELECT COUNT(*) FROM health_probe WHERE token = '__healthz__'`)
		if st.Err != nil {
			return st.Err
		}
		return If[error](n == 1, probeRollback{}, fmt.Errorf("database write did not persist"))
	})
	if errors.Is(err, probeRollback{}) {
		return HealthCheck{OK: true, Detail: "ok"}
	}
	return HealthCheck{OK: false, Detail: If(err == nil, "probe committed", err.Error())}
}
func checkDisk(path string) HealthCheck {
	free, total, err := readDisk(path)
	if err != nil {
		return HealthCheck{OK: false, Detail: err.Error()}
	}
	ratio := If(total > 0, float64(free)/float64(total), 0.0)
	if total == 0 || free*5 <= total {
		return HealthCheck{OK: false, Detail: fmt.Sprintf("free space %.1f%% is at or below %.0f%%", ratio*100, HealthDiskMinFree*100)}
	}
	return HealthCheck{OK: true, Detail: fmt.Sprintf("free space %.1f%%", ratio*100)}
}
func checkHeartbeat(ctx context.Context, d *db.DB, now time.Time) HealthCheck {
	var raw string
	if d.ReadPool().QueryRowContext(ctx, `SELECT heartbeat_at FROM worker_status WHERE id = 1`).Scan(&raw) != nil {
		return HealthCheck{OK: false, Detail: "心跳缺失"}
	}
	stamp, err := db.ParseUTC(raw)
	if err != nil {
		return HealthCheck{OK: false, Detail: "心跳无效"}
	}
	age := now.Sub(stamp)
	return HealthCheck{OK: age <= HealthHeartbeatStale, Detail: If(age > HealthHeartbeatStale, fmt.Sprintf("心跳过期（%d 秒未更新）", int(age.Seconds())), fmt.Sprintf("ok (%ds ago)", int(age.Seconds())))}
}
func checkBacklog(ctx context.Context, d *db.DB, now time.Time) HealthCheck {
	n, err := db.Count(ctx, d.ReadPool(), `SELECT COUNT(*) FROM jobs WHERE status = 'ready' AND run_after < ?`, db.FormatUTC(now.Add(-HealthBacklogAfter)))
	if err != nil {
		return HealthCheck{OK: false, Detail: err.Error()}
	}
	return HealthCheck{OK: n == 0, Detail: If(n > 0, fmt.Sprintf("%d 个任务等待超过 10 分钟", n), "ok")}
}
func HealthHandler(d *db.DB, dataDir string, now func() time.Time, detail func(*http.Request) bool) http.Handler {
	if now == nil {
		now = time.Now
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		res := HealthReport(r.Context(), d, dataDir, now().UTC(), detail != nil && detail(r))
		SetHeaders(w, "Content-Type", "application/json", "Cache-Control", "no-store")
		if !res.OK {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(res)
	})
}
func ServeMux(d *db.DB, dataDir string, reg *Registry, resolve ViewerResolver, opts ...HandlerOption) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", HealthHandler(d, dataDir, nil, func(r *http.Request) bool {
		v := If(resolve != nil, resolve, func(*http.Request) *app.Viewer { return nil })(r)
		return v != nil && v.Superuser && !v.Disabled
	}))
	mux.Handle("/", reg.Handler(resolve, opts...))
	return mux
}
func SuperViewer(on bool) ViewerResolver {
	return func(*http.Request) *app.Viewer { return If(on, &app.Viewer{ID: 1, Superuser: true}, nil) }
}
