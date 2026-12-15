package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/apikeys"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/backoffice"
	"github.com/Uniseem/sjtu-ow/server/internal/content"
	"github.com/Uniseem/sjtu-ow/server/internal/mcp"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/Uniseem/sjtu-ow/server/internal/tournaments"
)

type env struct {
	t        *testing.T
	d        *db.DB
	h        http.Handler
	adminKey string
	session  *http.Cookie
	userKey  string
}

// newEnv: a member with a personal key, the admin key file, and the site's
// accounts, content, key and MCP routes behind one handler.
func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "m.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	store := auth.NewStore(d, nil)
	acct := accounts.NewService(d, nil, "https://sjtu.example", store, api.NewLimiter(d, nil))
	keys := apikeys.NewService(d, nil, filepath.Join(dir, "admin-api-key"), acct.BuildViewer)
	resolve := func(r *http.Request) *app.Viewer {
		if v, ok := keys.Resolve(r); ok {
			return v
		}
		if s, err := store.Lookup(r.Context(), auth.TokenFromRequest(r)); err == nil && s != nil {
			v, _ := acct.BuildViewer(r.Context(), s.UserID)
			return v
		}
		return nil
	}
	srv := mcp.New(resolve, "test")
	reg := &api.Registry{}
	accounts.NewModule(acct).Routes(reg)
	apikeys.NewModule(keys).Routes(reg)
	srv.Routes(reg)
	content.NewModule(content.NewService(content.NewStore(d), "https://sjtu.example")).Routes(reg)
	media.NewModule(media.NewService(d, dir, dir)).Routes(reg)
	tournaments.NewModule(tournaments.NewService(d, "https://sjtu.example")).Routes(reg)
	backoffice.NewModule(backoffice.NewService(d, reg)).Routes(reg)
	srv.Bind(reg)
	h := reg.Handler(resolve)
	srv.SetDispatcher(h)
	e := &env{t: t, d: d, h: h}
	ts := "2026-06-01T00:00:00Z"
	if err := d.WriteTx(context.Background(), func(c context.Context, tx *db.Tx) error {
		st := tx.Step(c)
		st.Exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,created_at,updated_at) VALUES (7,'w@sjtu.edu.cn','w@sjtu.edu.cn','!','写手',1,?,?,?,?,?)`, ts, ts, ts, ts, ts)
		st.Exec(`INSERT INTO article_categories (id,name,slug,sort_order,created_at,updated_at) VALUES (4,'暴雪官方','blizzard',4,?,?)`, ts, ts)
		return st.Err
	}); err != nil {
		t.Fatal(err)
	}
	tok, _ := store.Create(context.Background(), 7)
	e.session = &http.Cookie{Name: auth.CookieName, Value: tok}
	rec := e.raw("POST", "/api/admin/api-keys", `{"name":"MCP"}`, "", e.session)
	var made apikeys.CreateOut
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Plaintext == "" {
		t.Fatalf("make a key: %d %s", rec.Code, rec.Body.String())
	}
	e.userKey = made.Plaintext
	if e.adminKey, err = apikeys.WriteAdminKey(filepath.Join(dir, "admin-api-key"), false); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) raw(method, path, body, bearer string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// rpc sends one JSON-RPC request to /api/mcp and decodes the result.
func (e *env) rpc(key, method string, params any) (map[string]any, *httptest.ResponseRecorder) {
	e.t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	rec := e.raw("POST", mcp.Path, string(body), key, nil)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out, rec
}

func toolNames(res map[string]any) []string {
	var names []string
	tools, _ := res["result"].(map[string]any)["tools"].([]any)
	for _, t := range tools {
		names = append(names, t.(map[string]any)["name"].(string))
	}
	return names
}

func callText(e *env, res map[string]any) (string, bool) {
	e.t.Helper()
	r, ok := res["result"].(map[string]any)
	if !ok {
		e.t.Fatalf("no result: %v", res)
	}
	return r["content"].([]any)[0].(map[string]any)["text"].(string), r["isError"].(bool)
}

// 336: the handshake, and no key no service (a browser session is not
// enough: the endpoint is for keys).
func TestInitializeNeedsAKey(t *testing.T) {
	e := newEnv(t)
	if _, rec := e.rpc("", "initialize", map[string]any{"protocolVersion": "2025-06-18"}); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Fatalf("no key: %d %v", rec.Code, rec.Header())
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	if rec := e.raw("POST", mcp.Path, body, "", e.session); rec.Code != http.StatusUnauthorized {
		t.Fatalf("a session cookie alone is not a key: %d", rec.Code)
	}
	res, rec := e.rpc(e.userKey, "initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "t", "version": "1"}})
	result, _ := res["result"].(map[string]any)
	if rec.Code != http.StatusOK || result["protocolVersion"] != "2025-03-26" || result["capabilities"].(map[string]any)["tools"] == nil || !strings.Contains(result["instructions"].(string), "写手") {
		t.Fatalf("initialize: %d %s", rec.Code, rec.Body.String())
	}
	if res, _ := e.rpc(e.userKey, "initialize", map[string]any{"protocolVersion": "1999-01-01"}); res["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Fatalf("unknown version gets the newest: %v", res)
	}
	note := e.raw("POST", mcp.Path, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, e.userKey, nil)
	if note.Code != http.StatusAccepted || note.Body.Len() != 0 {
		t.Fatalf("a notification is accepted with no body: %d %q", note.Code, note.Body.String())
	}
	if res, _ := e.rpc(e.userKey, "nope/nope", nil); res["error"].(map[string]any)["code"].(float64) != -32601 {
		t.Fatalf("unknown method: %v", res)
	}
	if rec := e.raw("GET", mcp.Path, "", e.userKey, nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET has no stream: %d", rec.Code)
	}
}

// 336: a personal key sees only what its owner may do; the admin key sees
// the management routes too; sign-in and key routes are never tools.
func TestToolsFollowTheKeysRights(t *testing.T) {
	e := newEnv(t)
	user, _ := e.rpc(e.userKey, "tools/list", map[string]any{})
	admin, _ := e.rpc(e.adminKey, "tools/list", map[string]any{})
	un, an := toolNames(user), toolNames(admin)
	for _, want := range []string{"post_articles", "post_articles_id_publish", "get_me_profile", "get_members", "get_session"} {
		if !slices.Contains(un, want) {
			t.Fatalf("a personal key has %s: %v", want, un)
		}
	}
	for _, not := range []string{"get_admin_users_id", "post_admin_categories", "post_admin_teams"} {
		if slices.Contains(un, not) {
			t.Fatalf("a personal key must not see %s", not)
		}
		if !slices.Contains(an, not) {
			t.Fatalf("the admin key sees %s: %v", not, an)
		}
	}
	// 339: UI helpers, retired role endpoints, ops backup/test endpoints, and
	// bulk export are filtered out for both personal and admin keys.
	for _, hidden := range []string{
		"get_admin_navigation", "get_admin_home", "post_admin_markdown_preview",
		"get_admin_articles_id_preview_page", "get_admin_tournaments_editor_defaults",
		"get_admin_tournaments_id_copy_preview", "get_me_agenda", "get_me_export",
		"get_admin_roles", "patch_admin_users_id_roles",
		"get_admin_settings_backup", "post_admin_settings_test_email", "post_admin_settings_test_storage",
	} {
		if slices.Contains(un, hidden) || slices.Contains(an, hidden) {
			t.Fatalf("noise/retired route %s must not be exposed as an MCP tool", hidden)
		}
	}
	// 339: every exposed tool carries a plain-Chinese description (never bare
	// path or internal rate-limit notes).
	for _, tl := range admin["result"].(map[string]any)["tools"].([]any) {
		m := tl.(map[string]any)
		name, desc := m["name"].(string), m["description"].(string)
		head, _, ok := strings.Cut(desc, "\n接口：")
		if !ok || strings.TrimSpace(head) == "" {
			t.Fatalf("tool %s is missing a Chinese summary in describe: %q", name, desc)
		}
		if strings.Contains(desc, "有能力的门") || strings.Contains(desc, "客户端防抖") {
			t.Fatalf("tool %s leaks internal rate-limit note: %q", name, desc)
		}
	}
	// 339: initialize instructions split between personal and admin keys.
	uInit, _ := e.rpc(e.userKey, "initialize", map[string]any{})
	aInit, _ := e.rpc(e.adminKey, "initialize", map[string]any{})
	uInst := uInit["result"].(map[string]any)["instructions"].(string)
	aInst := aInit["result"].(map[string]any)["instructions"].(string)
	if strings.Contains(uInst, "管理操作指引") || !strings.Contains(aInst, "管理操作指引") {
		t.Fatalf("instructions should split by key role: user=%q admin=%q", uInst, aInst)
	}
	for _, names := range [][]string{un, an} {
		for _, n := range names {
			if strings.HasPrefix(n, "post_auth") || strings.Contains(n, "api_keys") || len(n) > 64 {
				t.Fatalf("not a tool: %s", n)
			}
		}
	}
	tools := user["result"].(map[string]any)["tools"].([]any)
	var create map[string]any
	for _, tl := range tools {
		if tl.(map[string]any)["name"] == "post_articles" {
			create = tl.(map[string]any)
		}
	}
	props := create["inputSchema"].(map[string]any)["properties"].(map[string]any)["body"].(map[string]any)["properties"].(map[string]any)
	if props["title"].(map[string]any)["type"] != "string" || props["category_id"].(map[string]any)["type"] != "integer" || !strings.Contains(create["description"].(string), "body_md") {
		t.Fatalf("post_articles schema: %v", create)
	}
}

// 336: with a personal key, an assistant writes and publishes an article
// as its owner; a management call is refused; the admin key may manage.
func TestAPersonalKeyWritesAndPublishes(t *testing.T) {
	e := newEnv(t)
	res, _ := e.rpc(e.userKey, "tools/call", map[string]any{"name": "post_articles", "arguments": map[string]any{"body": map[string]any{"title": "暴雪公布新英雄", "category_id": 4, "summary": "官方消息", "body_md": "# 新英雄\n\n今天公布。"}}})
	text, isErr := callText(e, res)
	if isErr || !strings.HasPrefix(text, "HTTP 200") {
		t.Fatalf("create: %s", text)
	}
	var draft struct {
		ID      int64 `json:"id"`
		Version int64 `json:"version"`
	}
	_ = json.Unmarshal([]byte(strings.SplitN(text, "\n", 2)[1]), &draft)
	res, _ = e.rpc(e.userKey, "tools/call", map[string]any{"name": "post_articles_id_publish", "arguments": map[string]any{"id": draft.ID, "body": map[string]any{"base_version": draft.Version}}})
	if text, isErr = callText(e, res); isErr || !strings.HasPrefix(text, "HTTP 200") {
		t.Fatalf("publish: %s", text)
	}
	var live, author, cat int64
	_ = e.d.ReadPool().QueryRow(`SELECT p.live, a.author_id, a.category_id FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.id=?`, draft.ID).Scan(&live, &author, &cat)
	if live != 1 || author != 7 || cat != 4 {
		t.Fatalf("published as its owner in 暴雪官方, no review: live=%d author=%d cat=%d", live, author, cat)
	}
	res, _ = e.rpc(e.userKey, "tools/call", map[string]any{"name": "get_admin_users_id", "arguments": map[string]any{"id": 7}})
	if res["error"] == nil {
		t.Fatalf("a management tool is not offered to a personal key: %v", res)
	}
	res, _ = e.rpc(e.adminKey, "tools/call", map[string]any{"name": "get_admin_users_id", "arguments": map[string]any{"id": 7}})
	if text, isErr = callText(e, res); isErr || !strings.Contains(text, "写手") {
		t.Fatalf("the admin key manages: %s", text)
	}
	res, _ = e.rpc(e.userKey, "tools/call", map[string]any{"name": "post_articles_id_publish", "arguments": map[string]any{"body": map[string]any{}}})
	if text, isErr = callText(e, res); !isErr || !strings.Contains(text, "路径参数 id") {
		t.Fatalf("a missing path parameter is an error result: %s", text)
	}
	res, _ = e.rpc(e.userKey, "tools/call", map[string]any{"name": "post_articles", "arguments": map[string]any{"body": map[string]any{"title": "x", "nonsense": 1}}})
	if text, isErr = callText(e, res); !isErr || !strings.HasPrefix(text, "HTTP 400") {
		t.Fatalf("the route's own checks answer: %s", text)
	}
	batch := `[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/initialized"},{"jsonrpc":"2.0","id":2,"method":"ping"}]`
	rec := e.raw("POST", mcp.Path, batch, e.userKey, nil)
	var replies []map[string]any
	if json.Unmarshal(rec.Body.Bytes(), &replies) != nil || len(replies) != 2 {
		t.Fatalf("a batch gets one reply per request: %s", rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"id":2`)) {
		t.Fatalf("batch ids: %s", rec.Body.String())
	}
}
