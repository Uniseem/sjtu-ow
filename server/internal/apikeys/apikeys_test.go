package apikeys_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/apikeys"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type env struct {
	t         *testing.T
	d         *db.DB
	h         http.Handler
	adminFile string
	keys      *apikeys.Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "k.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	store := auth.NewStore(d, nil)
	acct := accounts.NewService(d, nil, "https://sjtu.example", store, api.NewLimiter(d, nil))
	e := &env{t: t, d: d, adminFile: filepath.Join(dir, "admin-api-key")}
	e.keys = apikeys.NewService(d, nil, e.adminFile, acct.BuildViewer)
	reg := &api.Registry{}
	accounts.NewModule(acct).Routes(reg)
	apikeys.NewModule(e.keys).Routes(reg)
	e.h = reg.Handler(func(r *http.Request) *app.Viewer {
		if v, ok := e.keys.Resolve(r); ok {
			return v
		}
		if s, err := store.Lookup(r.Context(), auth.TokenFromRequest(r)); err == nil && s != nil {
			v, _ := acct.BuildViewer(r.Context(), s.UserID)
			return v
		}
		return nil
	})
	return e
}

// user makes a verified member and a browser session for them.
func (e *env) user(email, nick string) (int64, *http.Cookie) {
	e.t.Helper()
	ts := "2026-06-01T00:00:00Z"
	var id int64
	err := e.d.WriteTx(context.Background(), func(c context.Context, tx *db.Tx) (err error) {
		id, err = db.InsertID(c, tx, `INSERT INTO users (email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_superuser,created_at,updated_at) VALUES (?,?,'!',?,1,?,?,?,1,?,?)`, email, email, nick, ts, ts, ts, ts, ts)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	tok, err := auth.NewStore(e.d, nil).Create(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id, &http.Cookie{Name: auth.CookieName, Value: tok}
}

func (e *env) call(method, path string, body any, cookie *http.Cookie, bearer string) *httptest.ResponseRecorder {
	e.t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// 335: a personal key acts as its owner, cannot manage the site, cannot
// make or end keys, and stops working once revoked or the account stops.
func TestPersonalKeysActAsTheirOwnerOnly(t *testing.T) {
	e := newEnv(t)
	uid, session := e.user("me@sjtu.edu.cn", "成员甲")
	made := e.call("POST", "/api/admin/api-keys", apikeys.CreateIn{Name: "我的 MCP"}, session, "")
	var out apikeys.CreateOut
	if made.Code != http.StatusOK || json.Unmarshal(made.Body.Bytes(), &out) != nil || !strings.HasPrefix(out.Plaintext, apikeys.KeyPrefix) || !strings.HasPrefix(out.Plaintext, out.Key.Prefix) {
		t.Fatalf("make a key from a session: %d %s", made.Code, made.Body.String())
	}
	var stored string
	_ = e.d.ReadPool().QueryRow(`SELECT key_hash FROM api_keys WHERE id=?`, out.Key.ID).Scan(&stored)
	if stored == "" || strings.Contains(stored, out.Plaintext) || len(stored) != 64 {
		t.Fatalf("only the SHA-256 is kept, got %q", stored)
	}
	if r := e.call("GET", "/api/me/profile", nil, nil, out.Plaintext); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"nickname":"成员甲"`) {
		t.Fatalf("the key acts as its owner: %d %s", r.Code, r.Body.String())
	}
	if r := e.call("GET", "/api/admin/users/1", nil, nil, out.Plaintext); r.Code != http.StatusForbidden {
		t.Fatalf("a personal key (even of an old superuser) cannot manage: %d", r.Code)
	}
	if r := e.call("POST", "/api/admin/api-keys", apikeys.CreateIn{Name: "繁殖"}, nil, out.Plaintext); r.Code != http.StatusForbidden {
		t.Fatalf("a key cannot make keys: %d %s", r.Code, r.Body.String())
	}
	if r := e.call("DELETE", "/api/admin/api-keys/1", nil, nil, out.Plaintext); r.Code != http.StatusForbidden {
		t.Fatalf("a key cannot end keys: %d", r.Code)
	}
	if r := e.call("GET", "/api/me/profile", nil, session, "owk_not-a-real-key"); r.Code != http.StatusUnauthorized {
		t.Fatalf("a bad key is no one, even with a session cookie: %d", r.Code)
	}
	list := e.call("GET", "/api/admin/api-keys", nil, session, "")
	if !strings.Contains(list.Body.String(), `"name":"我的 MCP"`) || strings.Contains(list.Body.String(), out.Plaintext) || !strings.Contains(list.Body.String(), `"last_used_at":"`) {
		t.Fatalf("the list shows name and prefix, never the key, and when it was used: %s", list.Body.String())
	}
	other, otherSession := e.user("other@sjtu.edu.cn", "成员乙")
	if r := e.call("DELETE", "/api/admin/api-keys/1", nil, otherSession, ""); r.Code != http.StatusNotFound {
		t.Fatalf("someone else's key is not found: %d", r.Code)
	}
	_ = other
	if r := e.call("DELETE", "/api/admin/api-keys/1", nil, session, ""); r.Code != http.StatusOK {
		t.Fatalf("revoke: %d %s", r.Code, r.Body.String())
	}
	if r := e.call("GET", "/api/me/profile", nil, nil, out.Plaintext); r.Code != http.StatusUnauthorized {
		t.Fatalf("a revoked key is no one: %d", r.Code)
	}
	for i := range apikeys.MaxActive {
		if r := e.call("POST", "/api/admin/api-keys", apikeys.CreateIn{Name: "k" + string(rune('a'+i))}, session, ""); r.Code != http.StatusOK {
			t.Fatalf("key %d: %d", i, r.Code)
		}
	}
	if r := e.call("POST", "/api/admin/api-keys", apikeys.CreateIn{Name: "太多"}, session, ""); r.Code != http.StatusBadRequest {
		t.Fatalf("at most %d live keys: %d", apikeys.MaxActive, r.Code)
	}
	var live int
	_ = e.d.ReadPool().QueryRow(`SELECT COUNT(*) FROM api_keys WHERE user_id=? AND revoked_at IS NULL`, uid).Scan(&live)
	if live != apikeys.MaxActive {
		t.Fatalf("live keys %d", live)
	}
}

// 335: only the admin key file can manage; a missing or short file means
// no one can; rotating it ends the old key; deactivating a person ends
// their keys.
func TestAdminKeyFileIsTheOnlyWayToManage(t *testing.T) {
	e := newEnv(t)
	uid, session := e.user("root@sjtu.edu.cn", "前超管")
	if r := e.call("GET", "/api/admin/users/1", nil, session, ""); r.Code != http.StatusForbidden {
		t.Fatalf("a former superuser's session cannot manage: %d", r.Code)
	}
	if r := e.call("GET", "/api/admin/users/1", nil, nil, "owadmin_whatever-is-long-enough-to-pass-0123456789"); r.Code != http.StatusUnauthorized {
		t.Fatalf("no admin key file, no management: %d", r.Code)
	}
	if err := os.WriteFile(e.adminFile, []byte("too-short\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := e.call("GET", "/api/admin/users/1", nil, nil, "too-short"); r.Code != http.StatusUnauthorized {
		t.Fatalf("a short admin key is not used: %d", r.Code)
	}
	if _, err := apikeys.WriteAdminKey(e.adminFile, false); err == nil {
		t.Fatal("an existing file is not replaced without -rotate")
	}
	key, err := apikeys.WriteAdminKey(e.adminFile, true)
	if err != nil || len(key) < apikeys.AdminKeyMin {
		t.Fatalf("rotate: %q %v", key, err)
	}
	if info, _ := os.Stat(e.adminFile); info.Mode().Perm() != 0o600 {
		t.Fatalf("admin key file mode %v", info.Mode().Perm())
	}
	got := e.call("GET", "/api/admin/users/1", nil, nil, key)
	if got.Code != http.StatusOK {
		t.Fatalf("the admin key manages: %d %s", got.Code, got.Body.String())
	}
	var actor, actors int64
	_ = e.d.ReadPool().QueryRow(`SELECT id FROM users WHERE email_norm=?`, apikeys.SystemEmail).Scan(&actor)
	_ = e.call("GET", "/api/admin/users/1", nil, nil, key)
	_ = e.d.ReadPool().QueryRow(`SELECT COUNT(*) FROM users WHERE email_norm=?`, apikeys.SystemEmail).Scan(&actors)
	if actor == 0 || actors != 1 {
		t.Fatalf("one 「站务」 account, made on first use: id=%d count=%d", actor, actors)
	}
	// The person's own key, then deactivated through the admin key.
	made := e.call("POST", "/api/admin/api-keys", apikeys.CreateIn{Name: "x"}, session, "")
	var out apikeys.CreateOut
	_ = json.Unmarshal(made.Body.Bytes(), &out)
	if r := e.call("POST", "/api/admin/users/"+itoa(uid)+"/deactivate", accounts.DeactivateUserInput{Reason: "测试停用"}, nil, key); r.Code != http.StatusOK {
		t.Fatalf("deactivate through the admin key: %d %s", r.Code, r.Body.String())
	}
	if r := e.call("GET", "/api/me/profile", nil, nil, out.Plaintext); r.Code != http.StatusUnauthorized {
		t.Fatalf("a deactivated person's key is no one: %d", r.Code)
	}
	newKey, err := apikeys.WriteAdminKey(e.adminFile, true)
	if err != nil {
		t.Fatal(err)
	}
	// The file is read again when it changes (size or time).
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(e.adminFile, future, future)
	if r := e.call("GET", "/api/admin/users/1", nil, nil, key); r.Code != http.StatusUnauthorized {
		t.Fatalf("the old admin key ends when rotated: %d", r.Code)
	}
	if r := e.call("GET", "/api/admin/users/1", nil, nil, newKey); r.Code != http.StatusOK {
		t.Fatalf("the new admin key works: %d", r.Code)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
