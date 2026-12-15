// Package mcp serves the site to AI assistants over the Model Context
// Protocol (design-next 336): Streamable HTTP at /api/mcp, stateless
// JSON-RPC, an API key in "Authorization: Bearer …". Every API route the key
// may call is one tool; a call goes through the very same handler, so the
// gate, the rate limits and the checks are those of the web pages.
package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/apikeys"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
)

const (
	Path         = apikeys.MCPPath
	maxRequest   = 2 << 20
	maxToolReply = 256 << 10
	serverName   = "sjtu-ow"
)

// Protocol versions spoken, newest first.
var versions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

const instructions = `SJTU-OW（上海交通大学守望先锋社区）网站接口。每个工具对应网站的一个接口，权限与这把密钥所属的身份完全一致：个人密钥能做本人登录后能做的事，管理密钥能做全部管理操作。
参数：路径参数（如 id）和查询参数直接传；请求体放在 body 里。保存类接口（PATCH）大多要 body.base_version——先读取拿到最新 version，保存后用返回的新 version。
写文章并发布：post_articles（body: title、category_id、summary、body_md，返回 id 和 version）→ post_articles_id_publish（id，body: {base_version}）。改已有文章：get_admin_articles_id 读取 → patch_articles_id（body: {base_version, changes:{…}}）→ 再发布。分类可从 get_admin_articles_new 或 get_page_news 看到。正文是 Markdown。
管理战队（仅管理密钥）：post_admin_teams 建队 → post_admin_teams_id_members 加队员（关联站内真实用户传 user_id；真实用户未加入时可不传 user_id，自定义 name、game_id、role、captain、heroes、avatar_image_id 等，头像可先用 post_admin_images_upload 上传到 team_logo 或 site 集合拿到 image.id）。`

type (
	Server struct {
		reg      *api.Registry
		resolve  api.ViewerResolver
		dispatch http.Handler
		version  string
		skip     func(*api.Route) bool
	}
	message struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id,omitempty"`
		Method  string          `json:"method,omitempty"`
		Params  json.RawMessage `json:"params,omitempty"`
	}
	reply struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Result  any             `json:"result,omitempty"`
		Error   *rpcError       `json:"error,omitempty"`
	}
	rpcError struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	Tool struct {
		Name        string         `json:"name"`
		Title       string         `json:"title"`
		Description string         `json:"description"`
		InputSchema map[string]any `json:"inputSchema"`
		Annotations map[string]any `json:"annotations"`
		route       *api.Route
		pathParams  []string
		query       []string
		hasBody     bool
	}
	content struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	callResult struct {
		Content []content `json:"content"`
		IsError bool      `json:"isError"`
	}
)

func New(resolve api.ViewerResolver, version string) *Server {
	return &Server{resolve: resolve, version: version, skip: defaultSkip}
}

// Bind gives the registry whose routes become tools (read at each listing,
// so routes added after Bind count too).
func (s *Server) Bind(reg *api.Registry) { s.reg = reg }

// SetDispatcher hands over the finished API handler (built after the routes
// are registered) that tool calls go through.
func (s *Server) SetDispatcher(h http.Handler) { s.dispatch = h }

func (s *Server) Routes(r *api.Registry) {
	api.Raw(r, http.MethodPost, Path, nil, s.serve)
	// No server-to-client stream and no sessions (stateless server).
	api.Raw(r, http.MethodGet, Path, nil, notAllowed)
	api.Raw(r, http.MethodDelete, Path, nil, notAllowed)
}

func notAllowed(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Allow", http.MethodPost)
	http.Error(w, "只支持 POST（无状态的 Streamable HTTP）", http.StatusMethodNotAllowed)
}

// defaultSkip leaves out what is not for a key: signing in and out, the
// key pages themselves (made and ended only in a signed-in browser).
func defaultSkip(rt *api.Route) bool {
	return strings.HasPrefix(rt.Pattern, "/api/auth/") || strings.HasPrefix(rt.Pattern, "/api/admin/api-keys")
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	viewer := s.resolve(r)
	if viewer == nil || !viewer.ByKey() || viewer.Disabled {
		w.Header().Set("WWW-Authenticate", `Bearer realm="sjtu-ow", error="invalid_token"`)
		writeJSON(w, http.StatusUnauthorized, reply{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32001, Message: "需要 API 密钥：Authorization: Bearer <密钥>（在网站后台「API 密钥」页生成）"}})
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, reply{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32600, Message: "请求太大"}})
		return
	}
	trimmed := bytes.TrimSpace(raw)
	var batch []message
	isBatch := len(trimmed) > 0 && trimmed[0] == '['
	if isBatch {
		err = json.Unmarshal(trimmed, &batch)
	} else {
		var one message
		err = json.Unmarshal(trimmed, &one)
		batch = []message{one}
	}
	if err != nil || len(batch) == 0 {
		writeJSON(w, http.StatusBadRequest, reply{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "JSON 解析失败"}})
		return
	}
	var out []reply
	for _, m := range batch {
		if m.Method == "" || len(m.ID) == 0 || string(m.ID) == "null" {
			continue // a notification or a response: nothing to answer
		}
		out = append(out, s.handle(r, viewer, m))
	}
	switch {
	case len(out) == 0:
		w.WriteHeader(http.StatusAccepted)
	case isBatch:
		writeJSON(w, http.StatusOK, out)
	default:
		writeJSON(w, http.StatusOK, out[0])
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handle(r *http.Request, v *app.Viewer, m message) reply {
	rep := reply{JSONRPC: "2.0", ID: m.ID}
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(m.Params, &p)
		version := versions[0]
		if slices.Contains(versions, p.ProtocolVersion) {
			version = p.ProtocolVersion
		}
		who := v.Nickname
		if v.Via == app.ViaAdminKey {
			who = "站务（管理密钥）"
		}
		rep.Result = map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": serverName, "title": "SJTU-OW 守望先锋社区", "version": s.version},
			"instructions":    instructions + "\n当前身份：" + who + "。",
		}
	case "ping":
		rep.Result = map[string]any{}
	case "tools/list":
		rep.Result = map[string]any{"tools": s.Tools(v)}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.Name == "" {
			rep.Error = &rpcError{Code: -32602, Message: "tools/call 要有 name"}
			break
		}
		i := slices.IndexFunc(s.Tools(v), func(t Tool) bool { return t.Name == p.Name })
		if i < 0 {
			rep.Error = &rpcError{Code: -32602, Message: "没有这个工具，或这把密钥无权使用：" + p.Name}
			break
		}
		rep.Result = s.call(r, s.Tools(v)[i], p.Arguments)
	default:
		rep.Error = &rpcError{Code: -32601, Message: "不支持的方法：" + m.Method}
	}
	return rep
}

var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

// ToolName is the route as a tool name: get_admin_articles_id.
func ToolName(method, pattern string) string {
	p := strings.TrimPrefix(pattern, "/api/")
	p = strings.NewReplacer("{", "", "}", "").Replace(p)
	name := strings.Trim(nonWord.ReplaceAllString(strings.ToLower(method)+"_"+strings.ToLower(p), "_"), "_")
	if len(name) > 64 {
		name = name[:64]
	}
	return name
}

// Tools lists the routes this viewer may call, as tools.
func (s *Server) Tools(v *app.Viewer) []Tool {
	tools := []Tool{}
	if s.reg == nil {
		return tools
	}
	for _, rt := range s.reg.Routes() {
		if s.skip(rt) || !rt.Allowed(v) {
			continue
		}
		tools = append(tools, toolOf(rt))
	}
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools
}

func toolOf(rt *api.Route) Tool {
	t := Tool{Name: ToolName(rt.Method, rt.Pattern), route: rt, pathParams: rt.PathParams}
	props, required := map[string]any{}, []string{}
	for _, p := range rt.PathParams {
		props[p] = map[string]any{"type": []string{"integer", "string"}, "description": "路径参数 " + p}
		required = append(required, p)
	}
	body := map[string]any{"type": "object", "properties": map[string]any{}}
	bodyProps := body["properties"].(map[string]any)
	walk(rt.InType, func(f reflect.StructField) {
		if q, ok := f.Tag.Lookup("query"); ok {
			t.query = append(t.query, q)
			s := schemaOf(f.Type, 0)
			s["description"] = "查询参数"
			props[q] = s
			return
		}
		if _, ok := f.Tag.Lookup("path"); ok {
			return
		}
		name, ok := jsonName(f)
		if !ok {
			return
		}
		t.hasBody = true
		bodyProps[name] = schemaOf(f.Type, 0)
	})
	if t.hasBody {
		body["description"] = "请求体（JSON）"
		props["body"] = body
		required = append(required, "body")
	}
	t.InputSchema = map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	gate := "公开"
	if rt.Gate != nil {
		gate = rt.Gate.Describe()
	}
	desc := describe[rt.Method+" "+rt.Pattern]
	if desc == "" {
		desc = rt.NoLimitStr
	}
	t.Title = rt.Method + " " + rt.Pattern
	t.Description = strings.TrimSpace(fmt.Sprintf("%s\n接口：%s %s；权限：%s。", desc, rt.Method, rt.Pattern, gate))
	read := rt.Method == http.MethodGet
	t.Annotations = map[string]any{"title": t.Title, "readOnlyHint": read, "destructiveHint": rt.Method == http.MethodDelete, "idempotentHint": read || rt.Method == http.MethodPut || rt.Method == http.MethodDelete, "openWorldHint": false}
	return t
}

// walk visits the input's fields, embedded structs flattened.
func walk(t reflect.Type, visit func(reflect.StructField)) {
	if t == nil {
		return
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous && f.Tag.Get("json") == "" && f.Type.Kind() == reflect.Struct {
			walk(f.Type, visit)
			continue
		}
		if f.IsExported() {
			visit(f)
		}
	}
}

func jsonName(f reflect.StructField) (string, bool) {
	tag, ok := f.Tag.Lookup("json")
	if !ok {
		return "", false
	}
	name, _, _ := strings.Cut(tag, ",")
	if name == "-" {
		return "", false
	}
	if name == "" {
		name = f.Name
	}
	return name, true
}

var (
	timeType      = reflect.TypeOf(time.Time{})
	rawType       = reflect.TypeOf(json.RawMessage(nil))
	unmarshalType = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
)

// schemaOf is a JSON Schema for a Go type, deep enough for a model to fill.
func schemaOf(t reflect.Type, depth int) map[string]any {
	if depth > 6 {
		return map[string]any{}
	}
	if t.Kind() == reflect.Pointer {
		return schemaOf(t.Elem(), depth)
	}
	switch {
	case t == timeType:
		return map[string]any{"type": "string", "format": "date-time"}
	case t == rawType || t.Kind() == reflect.Interface:
		return map[string]any{}
	case t.Kind() != reflect.Struct && reflect.PointerTo(t).Implements(unmarshalType):
		return map[string]any{}
	}
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return map[string]any{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return map[string]any{"type": "string"}
		}
		return map[string]any{"type": "array", "items": schemaOf(t.Elem(), depth+1)}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": schemaOf(t.Elem(), depth+1)}
	case reflect.Struct:
		if reflect.PointerTo(t).Implements(unmarshalType) {
			return map[string]any{}
		}
		props := map[string]any{}
		walk(t, func(f reflect.StructField) {
			if name, ok := jsonName(f); ok {
				props[name] = schemaOf(f.Type, depth+1)
			} else if _, tagged := f.Tag.Lookup("path"); !tagged {
				if _, q := f.Tag.Lookup("query"); !q {
					props[f.Name] = schemaOf(f.Type, depth+1)
				}
			}
		})
		return map[string]any{"type": "object", "properties": props}
	}
	return map[string]any{}
}

// call runs the tool through the API handler with the caller's own key.
func (s *Server) call(r *http.Request, t Tool, rawArgs json.RawMessage) callResult {
	fail := func(msg string) callResult {
		return callResult{Content: []content{{Type: "text", Text: msg}}, IsError: true}
	}
	if s.dispatch == nil {
		return fail("服务还没准备好")
	}
	args := map[string]any{}
	if len(bytes.TrimSpace(rawArgs)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(rawArgs))
		dec.UseNumber()
		if err := dec.Decode(&args); err != nil {
			return fail("arguments 要是 JSON 对象")
		}
	}
	path := t.route.Pattern
	for _, p := range t.pathParams {
		val, ok := args[p]
		if !ok || val == nil || fmt.Sprint(val) == "" {
			return fail("缺少路径参数 " + p)
		}
		path = strings.Replace(path, "{"+p+"}", url.PathEscape(fmt.Sprint(val)), 1)
	}
	q := url.Values{}
	for _, name := range t.query {
		if val, ok := args[name]; ok && val != nil {
			q.Set(name, fmt.Sprint(val))
		}
	}
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var body io.Reader
	if t.hasBody {
		payload := args["body"]
		if payload == nil {
			payload = map[string]any{}
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return fail("body 不是合法 JSON")
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(r.Context(), t.route.Method, path, body)
	if err != nil {
		return fail("请求构造失败：" + err.Error())
	}
	req.RemoteAddr = r.RemoteAddr
	for _, h := range []string{"Authorization", "X-Forwarded-For", "X-Real-Ip", "X-Forwarded-Proto"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	if t.hasBody {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.dispatch.ServeHTTP(rec, req)
	text := strings.TrimSpace(rec.Body.String())
	if len(text) > maxToolReply {
		text = text[:maxToolReply] + "\n…（结果太长，已截断；请用分页或筛选参数缩小范围）"
	}
	return callResult{Content: []content{{Type: "text", Text: fmt.Sprintf("HTTP %d\n%s", rec.Code, text)}}, IsError: rec.Code >= 400}
}

// describe says what the commonly used routes do; the rest carry their
// method, path and gate.
var describe = map[string]string{
	"GET /api/session":                    "当前身份与账号概况（我是谁、能做什么）。",
	"GET /api/me/profile":                 "我的个人资料、游戏 ID、联系方式。",
	"PATCH /api/me/profile":               "修改我的个人资料。body: {base_version, changes:{nickname, motto, is_sjtu, main_role, flex_roles, show_rank, show_contacts, namecard}}。",
	"POST /api/articles":                  "新建一篇文章草稿。body: {title, category_id, summary, body_md(Markdown)}；返回 id 与 version。",
	"PATCH /api/articles/{id}":            "保存文章草稿。body: {base_version, changes:{title, slug, category_id, summary, body_md, cover_image_id, go_live_at, expire_at, comments_enabled, related_tournament_id}}。",
	"POST /api/articles/{id}/publish":     "发布文章（go_live_at 在将来则定时发布）。body: {base_version}，用最近一次读取或保存得到的 version。",
	"POST /api/articles/{id}/unpublish":   "撤回已发布的文章。",
	"DELETE /api/articles/{id}":           "删除文章。",
	"GET /api/admin/articles":             "我能编辑的文章列表。",
	"GET /api/admin/articles/new":         "新文章编辑器的数据（可选分类等）。",
	"GET /api/admin/articles/{id}":        "读取一篇文章的编辑数据（最新草稿、version、可选分类）。",
	"GET /api/page/news":                  "新闻列表：分类与分页。",
	"GET /api/members":                    "成员列表（随机顺序）与分组。",
	"GET /api/members/{id}":               "一位成员的主页数据。",
	"GET /api/tournaments":                "活动列表。",
	"GET /api/tournaments/{id}":           "活动详情与报名名单。",
	"GET /api/tournaments/{id}/signup":    "活动报名表单数据（可选游戏 ID 等）。",
	"POST /api/tournaments/{id}/signup":   "报名活动或修改报名。body: {game_account_id, roles:[tank|damage|support]}。",
	"DELETE /api/tournaments/{id}/signup": "取消我的活动报名。",
	"GET /api/me/registrations":           "我的活动报名。",
	"POST /api/me/game-accounts":          "绑定游戏 ID（战网 ID 与各位置段位）。",
	"POST /api/me/contacts":               "添加联系方式。",
}
