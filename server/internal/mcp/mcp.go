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
	maxRequest   = 24 << 20
	maxToolReply = 256 << 10
	serverName   = "sjtu-ow"
)

// Protocol versions spoken, newest first.
var versions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

const baseInstructions = `SJTU-OW（上海交通大学守望先锋社区）网站接口。每个工具对应网站的一个接口，权限与这把密钥所属的身份完全一致。
参数约定：路径参数（如 id、slug）和查询参数放顶层；JSON 请求体放 body 里。保存类接口（PATCH）大多需要 body.base_version——先调用对应 GET 读取最新 version，保存后再用返回的新 version。
写文章并发布：post_articles（body: {title, category_id, summary, body_md}，返回 id 和 version）→ post_articles_id_publish（id，body: {base_version}）。改已有文章：get_admin_articles_id → patch_articles_id（body: {base_version, changes:{…}}）→ 再发布。分类可从 get_admin_articles_new 或 get_page_news 查看，正文为 Markdown。
上传图片：先调 get_admin_image_collections 看可选集合 key，再调 post_admin_images_upload（body: {title, file_name, collection_key, data_url:"data:image/...;base64,..."}）拿 image.id。`

const adminInstructions = `
管理操作指引（管理密钥专属）：
- 网站页面（关于/协议/隐私）：get_admin_pages → get_admin_pages_id → patch_admin_pages_id → post_admin_pages_id_publish。首页置顶与新闻栏目介绍同样先 PATCH 草稿再 POST publish。
- 战队、教练组与队员：post_admin_teams 建队或教练组（kind 可选 "team" 代表战队或 "coach" 独立教练组） → post_admin_teams_id_members 加成员（关联站内真实用户传 user_id，自动继承昵称/头像/游戏 ID/主位置；真实用户未加入时可不传 user_id，自定义 name、game_id、role、captain、heroes、avatar_image_id 等，头像可先用 post_admin_images_upload 上传到 team_logo 或 site 集合）。
- 活动生命周期：post_admin_tournaments 建草稿 → patch_admin_tournaments_id 填内容 → post_admin_tournaments_id_publish 发布 → finish/cancel 结束或取消。`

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

// skippedRoutes lists routes that should never become MCP tools (339):
// frontend UI helpers, retired role management (335), ops backup/test hooks,
// and bulk account export.
var skippedRoutes = map[string]bool{
	"GET /api/admin/navigation":                        true,
	"GET /api/admin/home":                              true,
	"GET /api/admin/articles/{id}/preview-page":        true,
	"POST /api/admin/markdown/preview":                 true,
	"GET /api/admin/tournaments/editor-defaults":       true,
	"GET /api/admin/tournaments/{id}/copy-preview":     true,
	"GET /api/me/agenda":                               true,
	"GET /api/me/export":                               true,
	"GET /api/admin/roles":                             true,
	"POST /api/admin/roles/{id}/restrictions":          true,
	"DELETE /api/admin/roles/{id}/restrictions/{rule}": true,
	"PATCH /api/admin/users/{id}/roles":                true,
	"GET /api/admin/settings/backup":                   true,
	"PATCH /api/admin/settings/backup":                 true,
	"POST /api/admin/settings/backup/secret":           true,
	"POST /api/admin/settings/test-storage":            true,
	"POST /api/admin/settings/test-email":              true,
}

// defaultSkip leaves out what is not for a key: signing in and out, the
// key pages themselves (made and ended only in a signed-in browser), plus
// UI-only helpers, retired role endpoints, and ops test/backup routes.
func defaultSkip(rt *api.Route) bool {
	if strings.HasPrefix(rt.Pattern, "/api/auth/") || strings.HasPrefix(rt.Pattern, "/api/admin/api-keys") {
		return true
	}
	return skippedRoutes[rt.Method+" "+rt.Pattern]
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
		inst := baseInstructions
		if v.Via == app.ViaAdminKey {
			who = "站务（管理密钥）"
			inst += adminInstructions
		}
		rep.Result = map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": serverName, "title": "SJTU-OW 守望先锋社区", "version": s.version},
			"instructions":    inst + "\n当前身份：" + who + "。",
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

// describe documents every MCP-exposed route in plain Chinese so models
// never have to guess from internal comments or bare paths (339).
var describe = map[string]string{
	// 公开页面与会话
	"GET /api/session":          "查看当前身份、权限与账号概况。",
	"GET /api/page/home":        "读取首页公开数据：社区统计、主打活动、最新新闻、公告、公开战队及当前登录者的近期日程。",
	"GET /api/page/news":        "读取新闻列表（支持 category、page 筛选与分页）。",
	"GET /api/page/news/{slug}": "按 slug 读取一篇已发布新闻的详情与正文。",
	"GET /api/page/{slug}":      "按 slug 读取公开站点页面（如 about、terms、privacy）。",
	"GET /api/members":          "读取公开成员墙（分组列表与随机顺序的全部成员）。",
	"GET /api/members/{id}":     "读取指定成员的公开主页资料、游戏 ID、联系方式与发表文章。",
	"GET /api/teams":            "读取所有公开展示的战队、教练组与成员名单。",
	"GET /api/tournaments":      "读取公开活动列表（按报名中/即将开放/已截止/已结束分组）。",
	"GET /api/tournaments/{id}": "读取单场活动的详情、赛规正文、报名池与当前用户报名状态。",
	"GET /api/images/{id}":      "读取单张公开图片的元信息（尺寸、标题、集合等）。",

	// 个人资料、游戏 ID、联系方式与活动报名
	"GET /api/me/profile":                 "读取我的个人资料、常用英雄、头像、已绑定游戏 ID 与联系方式（含 version）。",
	"PATCH /api/me/profile":               "修改我的个人资料。body: {base_version, changes:{nickname, motto, is_sjtu, main_role, flex_roles, show_rank, show_contacts, namecard, heroes}}（heroes 为可选 0–3 位守望先锋英雄中文名或英文代号）。",
	"POST /api/me/avatar":                 "上传或更换我的个人头像。body: {file_name, data_url}。",
	"DELETE /api/me/avatar":               "移除我的个人头像，恢复默认头像。",
	"POST /api/me/game-accounts":          "绑定一个游戏 ID（战网 ID 及可选坦克/输出/支援段位，最多 5 个）。",
	"PATCH /api/me/game-accounts/{id}":    "修改我绑定的游戏 ID 或各位置段位（需 base_version）。",
	"DELETE /api/me/game-accounts/{id}":   "删除我绑定的一个游戏 ID。",
	"POST /api/me/contacts":               "添加一条个人联系方式（qq/wechat/phone/other，每种类型唯一）。",
	"PATCH /api/me/contacts/{id}":         "修改我的一条联系方式（需 base_version）。",
	"DELETE /api/me/contacts/{id}":        "删除我的一条联系方式。",
	"GET /api/me/registrations":           "读取我参与过的全部活动报名记录。",
	"GET /api/tournaments/{id}/signup":    "读取某场活动的个人报名表单数据（可选游戏 ID、是否可报名及缺失资料提示）。",
	"POST /api/tournaments/{id}/signup":   "报名活动或修改本人报名。body: {game_account_id, roles:[tank|damage|support]}。",
	"DELETE /api/tournaments/{id}/signup": "取消我对指定活动的报名。",

	// 文章创作与管理
	"GET /api/admin/articles":           "列出我有权查看/编辑的文章（支持 status、category、q、page 筛选）。",
	"GET /api/admin/articles/new":       "获取新建文章所需选项（可选分类列表等）。",
	"GET /api/admin/articles/{id}":      "读取单篇文章的最新草稿、version 与编辑选项。",
	"POST /api/articles":                "新建一篇文章草稿。body: {title, category_id, summary, body_md(Markdown)}；返回 id 与 version。",
	"PATCH /api/articles/{id}":          "保存文章草稿。body: {base_version, changes:{title, slug, category_id, summary, body_md, cover_image_id, go_live_at, expire_at, comments_enabled, related_tournament_id}}。",
	"POST /api/articles/{id}/publish":   "发布文章（若 go_live_at 在将来则设为定时发布）。body: {base_version}。",
	"POST /api/articles/{id}/unpublish": "撤回已发布的文章，使其不再公开可见。",
	"DELETE /api/articles/{id}":         "永久删除指定文章。",

	// 图片库
	"GET /api/admin/image-collections": "列出当前身份可上传或管理的图片集合及其 collection_key。",
	"GET /api/admin/images":            "分页浏览图片库（支持 collection、q、page 筛选）。",
	"GET /api/admin/images/{id}":       "读取单张图片的详情与 version。",
	"POST /api/admin/images/upload":    "上传图片到指定集合，返回 image.id。body: {title, file_name, collection_key, data_url}。",
	"PATCH /api/admin/images/{id}":     "修改图片标题或所属集合（需 base_version）。",
	"DELETE /api/images/{id}":          "删除指定图片（仅删除自己上传的投稿图，或管理密钥删除任意图片）。",

	// 分类管理
	"GET /api/admin/categories":         "列出全部新闻分类（含 id、slug、排序与文章数）。",
	"POST /api/admin/categories":        "新建新闻分类。body: {name, slug, description, sort_order, allow_submission}。",
	"PATCH /api/admin/categories/{id}":  "修改新闻分类（需 version）。",
	"DELETE /api/admin/categories/{id}": "删除无文章引用的新闻分类。",

	// 网站页面、首页置顶与新闻简介
	"GET /api/admin/pages":               "列出可编辑的网站页面（关于我们、用户协议、隐私政策等）。",
	"GET /api/admin/pages/{id}":          "读取单个网站页面的最新草稿与 version。",
	"PATCH /api/admin/pages/{id}":        "保存网站页面草稿（Markdown 正文、标题、SEO 描述等，需 base_version）。",
	"POST /api/admin/pages/{id}/publish": "发布网站页面草稿使其上线。body: {base_version}。",
	"GET /api/admin/home-pins/draft":     "读取首页置顶文章草稿与 version。",
	"PATCH /api/admin/home-pins/draft":   "修改首页置顶文章列表草稿（需 base_version）。",
	"POST /api/admin/home-pins/publish":  "发布首页置顶草稿。body: {base_version}。",
	"GET /api/admin/news-intro":          "读取新闻栏目介绍草稿与 version。",
	"PATCH /api/admin/news-intro":        "保存新闻栏目介绍草稿（需 base_version）。",
	"POST /api/admin/news-intro/publish": "发布新闻栏目介绍草稿。body: {base_version}。",

	// 战队与队员名单管理
	"GET /api/admin/teams":                "列出全部战队与教练组（含隐藏项）及其完整成员名单。",
	"POST /api/admin/teams":               "创建一支代表战队或独立教练组。body: {name, slug?, kind? ('team'|'coach'), badge?, tagline?, honors?, is_visible?, sort_order?}。",
	"GET /api/admin/teams/{id}":           "读取单支战队或教练组详情、version 及成员名单。",
	"PATCH /api/admin/teams/{id}":         "修改战队或教练组信息（名称、slug、组别 kind、标签、简介、荣誉、可见性、排序，需 base_version）。",
	"DELETE /api/admin/teams/{id}":        "删除战队及其下全部队员条目。",
	"POST /api/admin/teams/{id}/members":  "向战队添加队员：传 user_id 关联真实用户（自动继承资料与公开段位）；不传 user_id 可创建虚构队员（必填 name，可选 avatar_image_id、game_id、role、captain、heroes、note、rank_tank/rank_damage/rank_support 段位分 0–45）。",
	"PATCH /api/admin/team-members/{id}":  "修改战队队员（可绑定/解绑 user_id、改名、换/清头像 avatar_image_id、改位置/队长/常用英雄/宣言备注/三位置段位 rank_tank|rank_damage|rank_support 及 clear_rank_* / 排序）。",
	"DELETE /api/admin/team-members/{id}": "从战队移除指定队员条目。",

	// 成员分组管理
	"GET /api/admin/member-groups":                   "列出成员墙的所有分组及人数。",
	"POST /api/admin/member-groups":                  "新建一个空成员分组，返回分组 id 与 version（随后用 PATCH 填名称）。",
	"GET /api/admin/member-groups/{id}":              "读取成员分组详情、version 及组内成员列表。",
	"PATCH /api/admin/member-groups/{id}":            "修改成员分组的名称、简介、可见性或排序（需 base_version）。",
	"DELETE /api/admin/member-groups/{id}":           "删除成员分组。",
	"GET /api/admin/member-groups/{id}/people":       "按关键词 q 搜索可加入该分组的已注册成员。",
	"POST /api/admin/member-groups/{id}/people":      "将指定 user_id 加入成员分组。",
	"DELETE /api/admin/member-group-people/{id}":     "将指定成员记录移出成员分组。",
	"POST /api/admin/member-group-people/{id}/move":  "调整成员在分组内的顺序。body: {step: -1 或 1}。",
	"POST /api/admin/member-group-people/{id}/title": "设置成员在分组内的头衔/职务（如「社长」「副社长」）。body: {title}。",

	// 活动管理
	"GET /api/admin/tournaments":               "列出全部活动（含草稿、已发布、已结束、已取消）。",
	"POST /api/admin/tournaments":              "新建一场活动草稿，返回活动 id 与 version。",
	"GET /api/admin/tournaments/{id}":          "读取活动草稿/详情、version 与报名统计。",
	"PATCH /api/admin/tournaments/{id}":        "保存活动编辑内容（标题、简介、赛规、时间、封面、仅限交大、选手群联系等，需 base_version）。",
	"DELETE /api/admin/tournaments/{id}":       "删除草稿或无报名的活动。",
	"POST /api/admin/tournaments/{id}/publish": "发布活动使其在前台可见并按时间开放报名。",
	"POST /api/admin/tournaments/{id}/finish":  "将活动标记为已结束。",
	"POST /api/admin/tournaments/{id}/cancel":  "取消活动。body: {reason?}。",
	"POST /api/admin/tournaments/{id}/copy":    "基于已有活动复制生成一份新活动草稿。",
	"GET /api/admin/tournaments/{id}/board":    "查看活动报名名单看板（含报名者游戏 ID、位置与联系方式）。",

	// 用户与功能限制管理
	"GET /api/admin/users/search":                       "搜索与筛选站内用户（支持 q、active、sjtu、sort、page）。",
	"GET /api/admin/users/{id}":                         "读取指定用户的详细资料、游戏 ID、联系方式与 version。",
	"PATCH /api/admin/users/{id}":                       "修改用户昵称或交大身份标记（需 base_version）。",
	"POST /api/admin/users/{id}/activate":               "重新启用已停用的用户账号。",
	"POST /api/admin/users/{id}/deactivate":             "停用指定用户账号并撤销其会话与 API 密钥。",
	"GET /api/admin/users/{id}/feature-rules":           "查看针对单个用户设置的功能允许/禁止规则。",
	"POST /api/admin/users/{id}/feature-rules":          "为单个用户新增功能限制或放行规则（如禁止投稿/报名/上传头像）。",
	"DELETE /api/admin/users/{id}/feature-rules/{rule}": "删除单个用户的指定功能规则。",

	// 全站设置
	"GET /api/admin/settings":   "读取全站设置（站点简介、建站日期、QQ 群链接、首页大图、栏目横幅、发信设置等）与 version。",
	"PATCH /api/admin/settings": "修改全站设置（需 base_version）。",
}
