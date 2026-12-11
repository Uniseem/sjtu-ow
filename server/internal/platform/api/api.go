package api

import (
	"context"
	"crypto/rand"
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
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/idempotency"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/outbox"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
)

const maxBody = 1 << 20

type ID int64

var idPattern = regexp.MustCompile(`^[0-9]{1,18}$`)

func ParseID(s string) (ID, bool) {
	if !idPattern.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return ID(n), err == nil
}

func LegacyErrorPage(w http.ResponseWriter, status int) {
	title, body := "页面不存在", `<h1>页面不存在</h1><p>内容可能已经下线，或者网址有误。</p><div class="actions"><a href="/">回到首页</a><a class="secondary" href="/tournaments/">查看赛事</a><a class="secondary" href="/teams/">浏览战队</a></div>`
	if status == http.StatusForbidden {
		title, body = "没有权限", `<h1>没有权限</h1><p>你没有权限查看这个页面。</p><p>如果尚未登录，请先登录后再试。</p><div class="actions"><a href="/accounts/login/">去登录</a><a class="secondary" href="/">回到首页</a></div>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="zh-Hans"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="theme-color" content="#ffffff" media="(prefers-color-scheme: light)"><meta name="theme-color" content="#171a20" media="(prefers-color-scheme: dark)"><title>%s · SJTU-OW</title><link rel="stylesheet" href="/static/css/error.css"></head><body><header><a href="/" class="brand"><svg class="mark" viewBox="0 0 32 32" aria-hidden="true"><rect width="32" height="32" rx="9" fill="#a4161a"/><path d="M8 21.5l8-8 8 8" fill="none" stroke="#fff" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round"/></svg>SJTU-OW</a></header><main><p class="code" aria-hidden="true">%d</p>%s</main><footer>学生社团自办网站 · 不是上海交通大学官方网站</footer></body></html>`, title, status, body)
}

type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string][]string
	Current any
	Header  http.Header
}

func (e *Error) Error() string {
	if len(e.Fields) > 0 {
		return fmt.Sprintf("api %d %s: %s %v", e.Status, e.Code, e.Message, e.Fields)
	}
	return fmt.Sprintf("api %d %s: %s", e.Status, e.Code, e.Message)
}

func NewErr(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}
func Invalid(msg string) *Error      { return NewErr(http.StatusBadRequest, "invalid", msg) }
func Unauthorized(msg string) *Error { return NewErr(http.StatusUnauthorized, "unauthorized", msg) }
func Forbidden() *Error              { return NewErr(http.StatusForbidden, "forbidden", "没有权限做这件事") }
func NotFound(msg string) *Error     { return NewErr(http.StatusNotFound, "not_found", msg) }
func InvalidFields(f map[string][]string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "invalid_fields", Message: "有几处要改", Fields: f}
}
func Stale(cur any) *Error {
	e := NewErr(http.StatusConflict, "stale", "另一个人刚改过，已换成最新内容。")
	e.Current = cur
	return e
}

func TooManyRequests(retry time.Duration) *Error {
	s := max(int(math.Ceil(retry.Seconds())), 1)
	e := NewErr(http.StatusTooManyRequests, "rate_limited", "太快了，稍后再试")
	e.Header = http.Header{"Retry-After": []string{strconv.Itoa(s)}}
	return e
}

func writeError(w http.ResponseWriter, err *Error) {
	w.Header().Set("Content-Type", "application/json")
	for k, vs := range err.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(err.Status)
	_ = json.NewEncoder(w).Encode(struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Fields  map[string][]string `json:"fields,omitempty"`
		Current any                 `json:"current,omitempty"`
	}{
		Error: struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}{Code: err.Code, Message: err.Message},
		Fields: err.Fields, Current: err.Current,
	})
}

type Gate interface {
	check(v *app.Viewer) *Error
	Describe() string
}

type fnGate struct {
	desc string
	fn   func(*app.Viewer) *Error
}

func (g fnGate) check(v *app.Viewer) *Error { return g.fn(v) }
func (g fnGate) Describe() string           { return g.desc }

var (
	Public Gate = fnGate{"Public（公开）", func(*app.Viewer) *Error { return nil }}
	Member Gate = fnGate{"Member（登录成员）", func(v *app.Viewer) *Error {
		if v == nil || v.Disabled || v.ID <= 0 {
			return Unauthorized("要先登录")
		}
		return nil
	}}
	Verified Gate = fnGate{"Verified（已验证成员）", func(v *app.Viewer) *Error {
		if err := Member.check(v); err != nil {
			return err
		}
		if !v.EmailVerified && !v.Superuser {
			return Forbidden()
		}
		return nil
	}}
	Superuser Gate = fnGate{"Superuser（超级管理员）", func(v *app.Viewer) *Error {
		if err := Member.check(v); err != nil {
			return err
		}
		if !v.Superuser {
			return Forbidden()
		}
		return nil
	}}
)

func Feature(f app.Feature) Gate {
	return fnGate{fmt.Sprintf("Feature(%s)", f), func(v *app.Viewer) *Error {
		if err := Member.check(v); err != nil {
			return err
		}
		if !v.CanUse(f) {
			return Forbidden()
		}
		return nil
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

type (
	ViewerResolver func(*http.Request) *app.Viewer
	RouteOption    func(*Route)
	HandlerOption  func(*handlerCfg)
	rawRoute       struct {
		method, pattern string
		limits          []ratelimit.Decl
		h               http.HandlerFunc
	}
	Registry struct {
		routes []*Route
		raws   []*rawRoute
	}
	Route struct {
		BodyBytesLimit int64
		Method         string
		Pattern        string
		Gate           Gate
		Budget         int
		Limits         []ratelimit.Decl
		NoLimitStr     string
		Nav            string
		PathParams     []string
		InType         reflect.Type
		OutType        reflect.Type
		bind           func(handlerCfg) http.HandlerFunc
	}
	handlerCfg struct {
		resolve       ViewerResolver
		limiter       ratelimit.Limiter
		idem          *idempotency.Store
		trusted       []*net.IPNet
		secureCookies bool
		db            *db.DB
		siteURL       string
	}
)

func Raw(g *Registry, method, pattern string, limits []ratelimit.Decl, h http.HandlerFunc) {
	g.raws = append(g.raws, &rawRoute{method: method, pattern: pattern, limits: limits, h: h})
}

func BodyLimit(bytes int64) RouteOption {
	if bytes < 1 || bytes > 16<<20 {
		panic("API request body limit must be between 1 and 16MB")
	}
	return func(r *Route) { r.BodyBytesLimit = bytes }
}
func Budget(n int) RouteOption { return func(r *Route) { r.Budget = n } }
func Limit(d ...ratelimit.Decl) RouteOption {
	return func(r *Route) { r.Limits = append(r.Limits, d...) }
}
func NoLimit(reason string) RouteOption                  { return func(r *Route) { r.NoLimitStr = reason } }
func Nav(section, tab string) RouteOption                { return func(r *Route) { r.Nav = section + "/" + tab } }
func WithLimiter(l ratelimit.Limiter) HandlerOption      { return func(c *handlerCfg) { c.limiter = l } }
func WithIdempotency(s *idempotency.Store) HandlerOption { return func(c *handlerCfg) { c.idem = s } }
func WithTrustedProxies(n []*net.IPNet) HandlerOption    { return func(c *handlerCfg) { c.trusted = n } }
func WithLetters(d *db.DB, siteURL string) HandlerOption {
	return func(c *handlerCfg) { c.db = d; c.siteURL = siteURL }
}
func WithSecureCookies(on bool) HandlerOption { return func(c *handlerCfg) { c.secureCookies = on } }

func (g *Registry) Routes() []*Route { return g.routes }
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
			ctx := &app.Ctx{
				Context: req.Context(), Viewer: viewer, Clock: clock.System{}, RequestID: hex.EncodeToString(rid[:]),
				SessionToken: auth.TokenFromRequest(req), ResetToken: auth.ResetTokenFromRequest(req),
				CodeFlowTokens: auth.CodeFlowTokensFromRequest(req),
			}
			if err := gate.check(viewer); err != nil {
				writeError(w, err)
				return
			}
			if method != http.MethodGet && viewer != nil && viewer.ID > 0 && !viewer.Disabled {
				ctx.Letters = outbox.Open(viewer.ID)
			}
			if cfg.limiter != nil {
				var uid int64
				if viewer != nil {
					uid = viewer.ID
				}
				for _, d := range rt.Limits {
					retry, ok, err := cfg.limiter.Allow(ctx.Context, ratelimit.ClientKey(req, cfg.trusted, uid, d.Kind), d)
					if err != nil {
						writeError(w, asAPIError(err))
						return
					}
					if !ok {
						writeError(w, TooManyRequests(retry))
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
					case idempotency.Replay:
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(receipt.Status)
						_, _ = w.Write(receipt.Body)
						return
					case idempotency.Busy:
						writeError(w, NewErr(http.StatusConflict, "duplicate", "同样的请求还在处理，等它一下"))
						return
					case idempotency.Mismatch:
						writeError(w, Invalid("这个幂等键用过别的地址"))
						return
					}
					claimed = true
				}
			}
			release := func() {
				if claimed {
					if err := cfg.idem.Release(ctx.Context, viewer.ID, idemKey); err != nil {
						slog.Error("幂等认领没释放掉", "err", err.Error())
					}
				}
			}
			var in In
			if err := bindRequest(w, req, rt, &in); err != nil {
				release()
				writeError(w, asAPIError(err))
				return
			}
			out, err := h(ctx, in)
			if err != nil {
				release()
				writeError(w, asAPIError(err))
				return
			}
			body, err := json.Marshal(nonNil(out))
			if err != nil {
				release()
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
					retry, ok, err := cfg.limiter.Allow(req.Context(), ratelimit.ClientKey(req, cfg.trusted, 0, d.Kind), d)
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
		if i < 0 {
			return names
		}
		j := strings.IndexByte(rest[i:], '}')
		if j < 0 {
			return names
		}
		names = append(names, rest[i+1:i+j])
		rest = rest[i+j+1:]
	}
}

func validateIn[In any](rt *Route) {
	t := reflect.TypeOf(*new(In))
	if t.Kind() != reflect.Struct {
		panic("In 必须是结构体：" + rt.Method + " " + rt.Pattern)
	}
	for i := range t.NumField() {
		f := t.Field(i)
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
	}
}

func bindRequest(w http.ResponseWriter, req *http.Request, rt *Route, in any) error {
	v := reflect.ValueOf(in)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return Invalid("请求解析失败")
	}
	v = v.Elem()
	t := v.Type()
	hasBody := false
	for i := range t.NumField() {
		f := t.Field(i)
		if _, p := f.Tag.Lookup("path"); !p {
			if _, q := f.Tag.Lookup("query"); !q {
				if _, j := f.Tag.Lookup("json"); j {
					hasBody = true
				}
			}
		}
	}
	if hasBody {
		limit := rt.BodyBytesLimit
		if limit <= 0 {
			limit = maxBody
		}
		if !strings.HasPrefix(req.Header.Get("Content-Type"), "application/json") {
			return Invalid("请求体得是 JSON（Content-Type: application/json）")
		}
		if req.Body == nil || req.ContentLength == 0 {
			return Invalid("请求体是空的")
		}
		req.Body = http.MaxBytesReader(w, req.Body, limit)
		dec := json.NewDecoder(req.Body)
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
	for i := range t.NumField() {
		if key, ok := t.Field(i).Tag.Lookup("query"); ok {
			if val := q.Get(key); val != "" {
				fv := v.Field(i)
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
	}
	for i := range t.NumField() {
		f := t.Field(i)
		if p, ok := f.Tag.Lookup("path"); ok {
			rawVal := req.PathValue(p)
			if f.Type == reflect.TypeOf(ID(0)) {
				id, ok := ParseID(rawVal)
				if !ok {
					return NotFound("地址不对")
				}
				v.Field(i).SetInt(int64(id))
			} else if f.Type.Kind() == reflect.String {
				if rawVal == "" {
					return NotFound("地址不对")
				}
				v.Field(i).SetString(rawVal)
			}
		}
	}
	return nil
}

func settleLetters(cfg handlerCfg, ctx *app.Ctx, body []byte) []byte {
	batch := ctx.Letters
	if ctx.ShouldClearSessionCookie() {
		if cfg.db != nil {
			if err := cfg.db.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
				_, _, err := outbox.SendAll(txCtx, tx, batch.Key, cfg.siteURL, ctx.Now())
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
		if v.IsNil() {
			if v.CanSet() {
				v.Set(reflect.MakeSlice(v.Type(), 0, 0))
			}
			return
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
