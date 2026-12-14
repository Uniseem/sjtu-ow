// Package apikeys is how a request proves who it is without a browser
// session (design-next 335): personal API keys that act as their owner, and
// the deployment's admin key — a file on the server, the only way to manage
// the site, since no account is an administrator.
package apikeys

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
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

const (
	KeyPrefix     = "owk_"
	MaxActive     = 10
	AdminKeyMin   = 32
	SystemEmail   = "system@sjtu-ow.invalid"
	AdminFileName = "admin-api-key"
	// MCPPath is where assistants connect with a key (package mcp).
	MCPPath    = "/api/mcp"
	touchEvery = time.Minute
)

type (
	// BuildViewer is accounts.Service.BuildViewer: who a user is right now.
	BuildViewer func(ctx context.Context, userID int64) (*app.Viewer, error)
	Service     struct {
		d         *db.DB
		clock     clock.Clock
		adminFile string
		build     BuildViewer
		mu        sync.Mutex
		admin     adminState
		systemID  int64
		touched   map[int64]time.Time
	}
	adminState struct {
		mod    time.Time
		size   int64
		hash   [32]byte
		usable bool
		warned bool
	}
	Key struct {
		ID         int64      `json:"id"`
		Name       string     `json:"name"`
		Prefix     string     `json:"prefix"`
		CreatedAt  time.Time  `json:"created_at"`
		LastUsedAt *time.Time `json:"last_used_at"`
	}
	ListOut struct {
		Keys      []Key  `json:"keys"`
		MaxActive int    `json:"max_active"`
		MCPPath   string `json:"mcp_path"`
	}
	CreateIn struct {
		Name string `json:"name"`
	}
	CreateOut struct {
		Key       Key    `json:"key"`
		Plaintext string `json:"plaintext"`
	}
	Module struct{ svc *Service }
)

// AdminFile is where the admin key lives: ADMIN_API_KEY_FILE, or the data
// directory's admin-api-key.
func AdminFile(getenv func(string) string, dataDir string) string {
	if p := strings.TrimSpace(getenv("ADMIN_API_KEY_FILE")); p != "" {
		return p
	}
	return strings.TrimRight(dataDir, "/") + "/" + AdminFileName
}

func NewService(d *db.DB, c clock.Clock, adminFile string, build BuildViewer) *Service {
	if c == nil {
		c = clock.System{}
	}
	return &Service{d: d, clock: c, adminFile: adminFile, build: build, touched: map[int64]time.Time{}}
}
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

func hashOf(token string) [32]byte { return sha256.Sum256([]byte(token)) }

// Bearer is the token of an "Authorization: Bearer …" header, or "".
func Bearer(r *http.Request) string {
	scheme, token, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// adminHash reads the admin key file again when it changed; usable only if
// it holds at least AdminKeyMin characters.
func (s *Service) adminHash() ([32]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, err := os.Stat(s.adminFile)
	if err != nil || !info.Mode().IsRegular() {
		s.admin = adminState{}
		return [32]byte{}, false
	}
	if info.ModTime().Equal(s.admin.mod) && info.Size() == s.admin.size {
		return s.admin.hash, s.admin.usable
	}
	raw, err := os.ReadFile(s.adminFile)
	key := strings.TrimSpace(string(raw))
	s.admin = adminState{mod: info.ModTime(), size: info.Size(), usable: err == nil && len(key) >= AdminKeyMin, warned: s.admin.warned}
	if s.admin.usable {
		s.admin.hash = hashOf(key)
	} else if !s.admin.warned {
		s.admin.warned = true
		slog.Warn("管理密钥文件不可用（读不出或短于 32 字符），管理权限关闭", "file", s.adminFile)
	}
	return s.admin.hash, s.admin.usable
}

func (s *Service) systemActor(ctx context.Context) (int64, error) {
	s.mu.Lock()
	id := s.systemID
	s.mu.Unlock()
	if id > 0 {
		return id, nil
	}
	// The account the admin key acts as, made on first use: no usable
	// password and no verified email, so it cannot sign in and is not on
	// the member wall.
	err := s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		if err := tx.QueryRowContext(c, `SELECT id FROM users WHERE email_norm=?`, SystemEmail).Scan(&id); !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		now := db.FormatUTC(s.clock.Now().UTC())
		res, err := tx.ExecContext(c, `INSERT INTO users (email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,deactivation_note,created_at,updated_at) VALUES (?,?,'!','站务',0,?,?,NULL,1,'system: admin key actor',?,?)`, SystemEmail, SystemEmail, now, now, now, now)
		if err == nil {
			id, err = res.LastInsertId()
		}
		return err
	})
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	s.systemID = id
	s.mu.Unlock()
	return id, nil
}

// Resolve answers for a request that carries a bearer token: ok is true when
// it does (the session cookie is then not looked at), and the viewer is nil
// when the token is not a live key.
func (s *Service) Resolve(r *http.Request) (viewer *app.Viewer, ok bool) {
	token := Bearer(r)
	if token == "" {
		return nil, false
	}
	sum := hashOf(token)
	if admin, usable := s.adminHash(); usable && subtle.ConstantTimeCompare(sum[:], admin[:]) == 1 {
		id, err := s.systemActor(r.Context())
		if err != nil {
			slog.Error("站务系统账号不存在，管理密钥无法使用", "err", err.Error())
			return nil, true
		}
		return &app.Viewer{ID: id, Nickname: "站务", EmailVerified: true, Superuser: true, Via: app.ViaAdminKey, Caps: map[app.Cap]struct{}{}, Roles: map[string]struct{}{}, FeatureDenied: map[app.Feature]struct{}{}}, true
	}
	if !strings.HasPrefix(token, KeyPrefix) {
		return nil, true
	}
	var keyID, userID int64
	err := s.d.ReadPool().QueryRowContext(r.Context(), `SELECT id, user_id FROM api_keys WHERE key_hash=? AND revoked_at IS NULL`, hex.EncodeToString(sum[:])).Scan(&keyID, &userID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Error("查 API 密钥失败", "err", err.Error())
		}
		return nil, true
	}
	v, err := s.build(r.Context(), userID)
	if err != nil || v == nil || v.Disabled {
		return nil, true
	}
	v.Via = app.ViaKey
	s.touch(r.Context(), keyID)
	return v, true
}

func (s *Service) touch(ctx context.Context, keyID int64) {
	now := s.clock.Now().UTC()
	s.mu.Lock()
	if last, ok := s.touched[keyID]; ok && now.Sub(last) < touchEvery {
		s.mu.Unlock()
		return
	}
	s.touched[keyID] = now
	s.mu.Unlock()
	if err := s.d.ExecTx(ctx, `UPDATE api_keys SET last_used_at=? WHERE id=?`, db.FormatUTC(now), keyID); err != nil {
		slog.Warn("记录 API 密钥使用时间失败", "err", err.Error())
	}
}

// RevokeAll ends every key of a user (account deactivated or deleted).
func RevokeAll(ctx context.Context, tx db.DBTX, userID int64, now time.Time) error {
	_, err := tx.ExecContext(ctx, `UPDATE api_keys SET revoked_at=? WHERE user_id=? AND revoked_at IS NULL`, db.FormatUTC(now), userID)
	return err
}

func sessionOnly(ctx *app.Ctx) error {
	if ctx.Viewer.ByKey() {
		return api.NewErr(http.StatusForbidden, "forbidden", "API 密钥只能在网站登录后，在后台「API 密钥」页生成和撤销。")
	}
	return nil
}

func (s *Service) List(ctx *app.Ctx) (ListOut, error) {
	out := ListOut{Keys: []Key{}, MaxActive: MaxActive, MCPPath: MCPPath}
	keys, err := db.QueryAll(ctx.Context, s.d.ReadPool(), func(r db.Scanner) (Key, error) {
		var k Key
		var created string
		var used sql.NullString
		err := r.Scan(&k.ID, &k.Name, &k.Prefix, &created, &used)
		k.CreatedAt, k.LastUsedAt = db.MustTime(created), db.NullTime(used)
		return k, err
	}, `SELECT id, name, prefix, created_at, last_used_at FROM api_keys WHERE user_id=? AND revoked_at IS NULL ORDER BY id DESC`, ctx.Viewer.ID)
	if keys != nil {
		out.Keys = keys
	}
	return out, err
}

func (s *Service) Create(ctx *app.Ctx, in CreateIn) (*CreateOut, error) {
	if err := sessionOnly(ctx); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return nil, api.FieldErr("name", "给密钥起个 1–40 字的名字，方便以后认出它。")
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	plain := KeyPrefix + base64.RawURLEncoding.EncodeToString(raw[:])
	sum, now := hashOf(plain), s.clock.Now().UTC()
	out := &CreateOut{Plaintext: plain, Key: Key{Name: name, Prefix: plain[:len(KeyPrefix)+6], CreatedAt: now}}
	err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		n, err := db.Count(c, tx, `SELECT COUNT(*) FROM api_keys WHERE user_id=? AND revoked_at IS NULL`, ctx.Viewer.ID)
		if err != nil {
			return err
		}
		if n >= MaxActive {
			return api.Invalid(fmt.Sprintf("每人最多 %d 把有效密钥，先撤销不用的再生成。", MaxActive))
		}
		res, err := tx.ExecContext(c, `INSERT INTO api_keys (user_id, name, prefix, key_hash, created_at) VALUES (?,?,?,?,?)`, ctx.Viewer.ID, name, out.Key.Prefix, hex.EncodeToString(sum[:]), db.FormatUTC(now))
		if err == nil {
			out.Key.ID, err = res.LastInsertId()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) Revoke(ctx *app.Ctx, id int64) (*api.ResultOut, error) {
	if err := sessionOnly(ctx); err != nil {
		return nil, err
	}
	var n int64
	err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(c, `UPDATE api_keys SET revoked_at=? WHERE id=? AND user_id=? AND revoked_at IS NULL`, db.FormatUTC(s.clock.Now().UTC()), id, ctx.Viewer.ID)
		if err == nil {
			n, err = res.RowsAffected()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, api.NotFound("没有这把密钥。")
	}
	return &api.ResultOut{Result: "ok"}, nil
}

func (m *Module) Routes(r *api.Registry) {
	nav := api.Nav("account", "api-keys")
	api.Get(r, "/api/admin/api-keys", api.Member, func(ctx *app.Ctx, _ struct{}) (ListOut, error) { return m.svc.List(ctx) }, nav)
	api.Post(r, "/api/admin/api-keys", api.Member, m.svc.Create, nav, api.NoLimit(fmt.Sprintf("每人最多 %d 把有效密钥，只能在登录后生成", MaxActive)))
	api.Delete(r, "/api/admin/api-keys/{id}", api.Member, func(ctx *app.Ctx, in api.IDIn) (*api.ResultOut, error) { return m.svc.Revoke(ctx, int64(in.ID)) }, nav, api.NoLimit("只能撤销自己的密钥"))
}

// WriteAdminKey makes the admin key file (0600). It does not replace an
// existing one unless rotate is set. The key is returned once.
func WriteAdminKey(path string, rotate bool) (string, error) {
	if _, err := os.Stat(path); err == nil && !rotate {
		return "", fmt.Errorf("管理密钥文件已存在：%s（换新加 -rotate）", path)
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	key := "owadmin_" + base64.RawURLEncoding.EncodeToString(raw[:])
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(key+"\n"), 0o600); err != nil {
		return "", err
	}
	return key, os.Rename(tmp, path)
}
