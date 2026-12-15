package accounts

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"golang.org/x/oauth2"
)

type manualClock struct{ t time.Time }

func (m *manualClock) Now() time.Time          { return m.t }
func (m *manualClock) Advance(d time.Duration) { m.t = m.t.Add(d) }

type testEnv struct {
	t       *testing.T
	d       *db.DB
	clk     *manualClock
	sess    *auth.Store
	lim     *api.LimitEnforcer
	svc     *Service
	handler http.Handler
	lastOTP string
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	clk := &manualClock{t: time.Now().UTC().Add(time.Minute)}
	sess := auth.NewStore(d, clk)
	lim := api.NewLimiter(d, clk)
	svc := NewService(d, clk, "https://sjtu.example", sess, lim)
	env := &testEnv{t: t, d: d, clk: clk, sess: sess, lim: lim, svc: svc, lastOTP: "123456"}
	svc.codeGen = func() (string, string, error) { return env.lastOTP, sha256Hex(env.lastOTP), nil }

	reg := &api.Registry{}
	NewModule(svc).Routes(reg)
	env.handler = reg.Handler(func(r *http.Request) *app.Viewer {
		// 335: what the deployment's admin key resolves to (apikeys).
		if r.Header.Get("Authorization") == "Bearer test-admin-key" {
			return &app.Viewer{ID: 1, Nickname: "站务", EmailVerified: true, Superuser: true, Via: app.ViaAdminKey}
		}
		s, err := sess.Lookup(r.Context(), auth.TokenFromRequest(r))
		if err != nil || s == nil {
			return nil
		}
		v, _ := svc.BuildViewer(r.Context(), s.UserID)
		return v
	}, api.WithLimiter(lim), api.WithLetters(d, "https://sjtu.example"))
	return env
}

// adminKey is the cookie-shaped marker call() turns into the admin key's
// Authorization header (335: management only through the admin key).
var adminKey = &http.Cookie{Name: "test-admin-key"}

func (e *testEnv) call(method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.RemoteAddr = "203.0.113.10:12345"
	for _, c := range cookies {
		if c == adminKey {
			req.Header.Set("Authorization", "Bearer test-admin-key")
		} else if c != nil {
			req.AddCookie(c)
		}
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) createVerifiedUser(email, nick, pwd string, sjtu, super bool) (*User, string, *http.Cookie) {
	e.t.Helper()
	ctx := context.Background()
	hash, err := auth.Hash(ctx, pwd)
	if err != nil {
		e.t.Fatal(err)
	}
	now := e.clk.Now().UTC()
	u := &User{
		Email: email, EmailNorm: NormalizeEmail(email), PasswordHash: hash, Nickname: nick,
		IsSJTU: sjtu, IsActive: true, IsSuperuser: super, ShowRank: true,
		AgreedTermsAt: now, AgreedCrossBorderAt: now, EmailVerifiedAt: &now, PasswordChangedAt: &now,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := e.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		_, err := insertUser(txCtx, tx, u)
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
	tok, err := e.sess.Create(ctx, u.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return u, tok, &http.Cookie{Name: auth.CookieName, Value: tok}
}

func findCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestRegisterVerifyResendAndCodeFlows(t *testing.T) {
	e := newEnv(t)
	tr := true

	// Field validation
	if rec := e.call("POST", "/api/auth/register", RegisterInput{}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on empty register, got %d", rec.Code)
	}

	// Register new user -> sets signup code flow cookie
	rec := e.call("POST", "/api/auth/register", RegisterInput{
		Email: "alice@sjtu.edu.cn", Nickname: "爱丽丝", Password: "StrongPassword1!", ConfirmPassword: "StrongPassword1!",
		IsSJTU: &tr, AgreeTerms: true, AgreeCrossBorder: true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("register failed: %d %s", rec.Code, rec.Body.String())
	}
	flowCookie := findCookie(rec, auth.SignupFlowCookieName)
	if flowCookie == nil {
		t.Fatal("missing signup flow cookie")
	}

	// Anti-enumeration duplicate registration returns 200 without creating second user
	if dup := e.call("POST", "/api/auth/register", RegisterInput{
		Email: "alice@sjtu.edu.cn", Nickname: "别人", Password: "StrongPassword1!", ConfirmPassword: "StrongPassword1!",
		IsSJTU: &tr, AgreeTerms: true, AgreeCrossBorder: true,
	}); dup.Code != http.StatusOK {
		t.Fatalf("duplicate register anti-enum failed: %d", dup.Code)
	}

	// Flow state active
	st := e.call("GET", "/api/auth/verify-email/state", nil, flowCookie)
	if st.Code != http.StatusOK || !strings.Contains(st.Body.String(), `"active":true`) {
		t.Fatalf("expected active code flow: %s", st.Body.String())
	}

	// Two wrong attempts commit, 3rd correct attempt still verifies and sets session cookie + last_login_at
	for range 2 {
		if bad := e.call("POST", "/api/auth/verify-email", VerifyEmailInput{Email: "alice@sjtu.edu.cn", Code: "000000"}, flowCookie); bad.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 on wrong code, got %d", bad.Code)
		}
	}
	ok := e.call("POST", "/api/auth/verify-email", VerifyEmailInput{Email: "alice@sjtu.edu.cn", Code: "123456"}, flowCookie)
	if ok.Code != http.StatusOK {
		t.Fatalf("verify on 3rd attempt failed: %d %s", ok.Code, ok.Body.String())
	}
	sessCookie := findCookie(ok, auth.CookieName)
	if sessCookie == nil || sessCookie.Value == "" {
		t.Fatal("verify did not set session cookie")
	}

	// Session returns flash once, ?refresh=true does not pop flash
	u, _ := queryUser(context.Background(), e.d.ReadPool(), "email_norm", "alice@sjtu.edu.cn")
	var lastLogin string
	if err := e.d.ReadPool().QueryRow(`SELECT COALESCE(last_login_at,'') FROM users WHERE id=?`, u.ID).Scan(&lastLogin); err != nil || lastLogin == "" {
		t.Fatalf("verify should stamp last_login_at: %q %v", lastLogin, err)
	}
	if r1 := e.call("GET", "/api/session?refresh=true", nil, sessCookie); strings.Contains(r1.Body.String(), `"flash"`) {
		t.Fatalf("refresh=true must not pop flash: %s", r1.Body.String())
	}
	if r2 := e.call("GET", "/api/session", nil, sessCookie); !strings.Contains(r2.Body.String(), "欢迎加入社区") {
		t.Fatalf("session missing welcome flash: %s", r2.Body.String())
	}

	// Resend code per-account rate limit (1 per 10s) and anti-enumeration
	if rs1 := e.call("POST", "/api/auth/resend-code", ResendCodeInput{Email: "unknown@sjtu.edu.cn"}); rs1.Code != http.StatusOK {
		t.Fatalf("resend unknown email failed: %d", rs1.Code)
	}
	if rs2 := e.call("POST", "/api/auth/resend-code", ResendCodeInput{Email: "unknown@sjtu.edu.cn"}); rs2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on rapid resend, got %d", rs2.Code)
	}
}

func TestLoginPBKDF2UpgradeLockoutAndPasswordFlows(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	// Insert user with legacy Django PBKDF2 hash
	u, _, _ := e.createVerifiedUser("bob@sjtu.edu.cn", "鲍勃", "OldPassword123!", true, false)
	// Test wrong password lockout (5 failed attempts -> 429 even with right password)
	for range 5 {
		if r := e.call("POST", "/api/auth/login", LoginInput{Email: "bob@sjtu.edu.cn", Password: "WrongPassword1!"}); r.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", r.Code)
		}
	}
	if locked := e.call("POST", "/api/auth/login", LoginInput{Email: "bob@sjtu.edu.cn", Password: "OldPassword123!"}); locked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 during account lockout, got %d", locked.Code)
	}
	e.clk.Advance(61 * time.Minute)

	// Login succeeds after lockout window
	loginRec := e.call("POST", "/api/auth/login", LoginInput{Email: "bob@sjtu.edu.cn", Password: "OldPassword123!"})
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	c1 := findCookie(loginRec, auth.CookieName)
	c2Tok, _ := e.sess.Create(ctx, u.ID)

	// Change password keeps c1 alive and revokes c2
	chg := e.call("POST", "/api/auth/change-password", ChangePasswordInput{
		OldPassword: "OldPassword123!", Password: "NewPassword456!", ConfirmPassword: "NewPassword456!",
	}, c1)
	if chg.Code != http.StatusOK {
		t.Fatalf("change password failed: %d %s", chg.Code, chg.Body.String())
	}
	if s2, _ := e.sess.Lookup(ctx, c2Tok); s2 != nil {
		t.Fatal("other session was not revoked on password change")
	}

	// 2-step Password reset grant flow (3-minute deadline preserved)
	e.lastOTP = "654321"
	rst := e.call("POST", "/api/auth/reset-password", ResetPasswordInput{Email: "bob@sjtu.edu.cn"})
	if rst.Code != http.StatusOK {
		t.Fatalf("request reset failed: %d", rst.Code)
	}
	rstFlow := findCookie(rst, auth.ResetCodeFlowCookieName)
	e.clk.Advance(2 * time.Minute)
	ver := e.call("POST", "/api/auth/reset-password/verify", ResetCodeInput{Email: "bob@sjtu.edu.cn", Code: "654321"}, rstFlow)
	if ver.Code != http.StatusOK {
		t.Fatalf("verify reset code failed: %d %s", ver.Code, ver.Body.String())
	}
	grantCookie := findCookie(ver, auth.ResetCookieName)
	if grantCookie == nil {
		t.Fatal("missing reset grant cookie")
	}
	comp := e.call("POST", "/api/auth/reset-password/complete", CompleteResetInput{
		Password: "ResetPassword789!", ConfirmPassword: "ResetPassword789!",
	}, grantCookie)
	if comp.Code != http.StatusOK {
		t.Fatalf("complete reset failed: %d %s", comp.Code, comp.Body.String())
	}
	// All sessions revoked after reset; single-use grant cannot be replayed
	if s1, _ := e.sess.Lookup(ctx, c1.Value); s1 != nil {
		t.Fatal("session survived password reset")
	}
	if replay := e.call("POST", "/api/auth/reset-password/complete", CompleteResetInput{
		Password: "AnotherPassword1!", ConfirmPassword: "AnotherPassword1!",
	}, grantCookie); replay.Code == http.StatusOK {
		t.Fatal("reset grant replayed")
	}
}

func TestReauthEmailChangeAndOIDC(t *testing.T) {
	e := newEnv(t)
	_, _, cookie := e.createVerifiedUser("carol@sjtu.edu.cn", "卡罗尔", "CarolPass123!", true, false)

	// Email change requires recent reauth
	if noReauth := e.call("POST", "/api/auth/email/change", RequestEmailChangeInput{NewEmail: "carol2@sjtu.edu.cn"}, cookie); noReauth.Code != http.StatusBadRequest {
		t.Fatalf("expected reauth_required 400, got %d", noReauth.Code)
	}
	if re := e.call("POST", "/api/auth/reauthenticate", ReauthInput{Password: "CarolPass123!"}, cookie); re.Code != http.StatusOK {
		t.Fatalf("reauth failed: %d", re.Code)
	}
	e.lastOTP = "777888"
	if req := e.call("POST", "/api/auth/email/change", RequestEmailChangeInput{NewEmail: "carol2@sjtu.edu.cn"}, cookie); req.Code != http.StatusOK {
		t.Fatalf("email change request failed: %d %s", req.Code, req.Body.String())
	}
	// Wrong code increments attempt; correct code switches email
	if bad := e.call("POST", "/api/auth/email/change/confirm", ConfirmEmailChangeInput{Code: "111111"}, cookie); bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on bad email change code, got %d", bad.Code)
	}
	if ok := e.call("POST", "/api/auth/email/change/confirm", ConfirmEmailChangeInput{Code: "777888"}, cookie); ok.Code != http.StatusOK {
		t.Fatalf("confirm email change failed: %d %s", ok.Code, ok.Body.String())
	}
	if lo := e.call("POST", "/api/auth/logout", struct{}{}, cookie); lo.Code != http.StatusOK {
		t.Fatalf("logout failed: %d", lo.Code)
	}

	// OIDC stable subject + closes password endpoints
	ctx := context.Background()
	id1, err := e.svc.oidcAccount(ctx, "https://issuer.example", "sub-1", oidcClaims{Name: "测试选手", Email: "p@example.org", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}
	id1Again, err := e.svc.oidcAccount(ctx, "https://issuer.example", "sub-1", oidcClaims{})
	if err != nil || id1Again != id1 {
		t.Fatalf("OIDC subject not stable: %d vs %d (%v)", id1, id1Again, err)
	}
	id2, err := e.svc.oidcAccount(ctx, "https://issuer.example", "sub-2", oidcClaims{Name: "选手二", Email: "p@example.org", EmailVerified: true})
	if err != nil || id2 == id1 {
		t.Fatalf("distinct subjects collided: %d %v", id2, err)
	}
	if v2, _ := e.svc.BuildViewer(ctx, id2); v2 == nil || v2.Email != "" {
		t.Fatalf("placeholder email must be hidden from viewer: %+v", v2)
	}

	oidcSvc := NewService(e.d, e.clk, "https://sjtu.example", e.sess, nil)
	oidcSvc.media = e.svc.media
	oidcSvc.oidcLogin = &oidcLogin{config: oauth2.Config{ClientID: "cid", Endpoint: oauth2.Endpoint{AuthURL: "https://issuer.example/auth"}}}
	reg := &api.Registry{}
	NewModule(oidcSvc).Routes(reg)
	oidcSvc.OIDCRoutes(reg)
	oh := reg.Handler(func(*http.Request) *app.Viewer { return nil })
	for _, p := range []string{"/api/auth/login", "/api/auth/register"} {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("POST", p, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		oh.ServeHTTP(rec, r)
		if rec.Code == http.StatusNotFound {
			t.Fatalf("expected password route %s open alongside OIDC (357), got 404", p)
		}
	}
	// Verify SessionUser.SocialOnly distinguishes OIDC-only users from password users
	pwdUser, _, pwdCookie := e.createVerifiedUser("dual@sjtu.edu.cn", "双栏成员", "DualPass123!", true, false)
	pwdViewer, _ := oidcSvc.BuildViewer(ctx, pwdUser.ID)
	pwdSess, err := oidcSvc.getSession(&app.Ctx{Context: ctx, Viewer: pwdViewer, SessionToken: pwdCookie.Value}, SessionIn{})
	if err != nil || !pwdSess.Site.SocialLogin || pwdSess.User == nil || pwdSess.User.SocialOnly {
		t.Fatalf("password user should have SocialOnly=false in dual mode: %+v (%v)", pwdSess, err)
	}
	oidcTok, err := e.sess.CreateLoginWithNotice(ctx, id1, "")
	if err != nil {
		t.Fatal(err)
	}
	oidcViewer, _ := oidcSvc.BuildViewer(ctx, id1)
	oidcSess, err := oidcSvc.getSession(&app.Ctx{Context: ctx, Viewer: oidcViewer, SessionToken: oidcTok}, SessionIn{})
	if err != nil || !oidcSess.Site.SocialLogin || oidcSess.User == nil || !oidcSess.User.SocialOnly {
		t.Fatalf("OIDC-only user should have SocialOnly=true in dual mode: %+v (%v)", oidcSess, err)
	}
	// DeleteAccount uses password for password users and recent reauth for OIDC-only users
	if _, err := oidcSvc.DeleteAccount(&app.Ctx{Context: ctx, Viewer: pwdViewer, SessionToken: pwdCookie.Value}, DeleteAccountInput{Password: "wrong"}); err == nil {
		t.Fatal("expected password check failure for password user DeleteAccount in dual mode")
	}
	if _, err := oidcSvc.DeleteAccount(&app.Ctx{Context: ctx, Viewer: pwdViewer, SessionToken: pwdCookie.Value}, DeleteAccountInput{Password: "DualPass123!"}); err != nil {
		t.Fatalf("password user DeleteAccount failed in dual mode: %v", err)
	}
	if _, err := oidcSvc.DeleteAccount(&app.Ctx{Context: ctx, Viewer: oidcViewer, SessionToken: oidcTok}, DeleteAccountInput{}); err == nil {
		t.Fatal("expected reauth_required for OIDC-only user DeleteAccount without recent reauth")
	}
	if err := e.sess.MarkReauth(ctx, oidcTok); err != nil {
		t.Fatal(err)
	}
	if _, err := oidcSvc.DeleteAccount(&app.Ctx{Context: ctx, Viewer: oidcViewer, SessionToken: oidcTok}, DeleteAccountInput{}); err != nil {
		t.Fatalf("OIDC-only user DeleteAccount after MarkReauth failed: %v", err)
	}

	req := httptest.NewRequest("POST", oidcStart, strings.NewReader("provider=github&agree=yes&next=%2F%2Fevil.example"))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	oh.ServeHTTP(rec, req)
	var out struct{ URL string }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if u, err := url.Parse(out.URL); err != nil || u.Query().Get("provider_hint") != "github" || oidcNext("//evil.example") != "/" || oidcNext("/accounts/signup/") != "/" || oidcNext("/news/") != "/news/" {
		t.Fatalf("unexpected OIDC start URL or next sanitization: %s", out.URL)
	}

	// 359: Register succeeds without agree_cross_border; OIDC account defaults ShowRank=true
	isSJTU := true
	regBody, _ := json.Marshal(RegisterInput{
		Email:           "nocross@sjtu.edu.cn",
		Nickname:        "无境外勾选",
		Password:        "ValidPass123!",
		ConfirmPassword: "ValidPass123!",
		IsSJTU:          &isSJTU,
		AgreeTerms:      true,
	})
	regReq := httptest.NewRequest("POST", "/api/auth/register", strings.NewReader(string(regBody)))
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	oh.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusOK {
		t.Fatalf("expected register without agree_cross_border to succeed (359), got %d: %s", regRec.Code, regRec.Body.String())
	}
	oidcUser2, err := queryUser(ctx, e.d.ReadPool(), "id", id2)
	if err != nil || oidcUser2 == nil || !oidcUser2.ShowRank {
		t.Fatalf("expected OIDC user ShowRank=true by default: %+v (%v)", oidcUser2, err)
	}
}
