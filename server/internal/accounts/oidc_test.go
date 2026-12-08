package accounts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"golang.org/x/oauth2"
)

func TestOIDCAccountsUseStableSubject(t *testing.T) {
	ctx := context.Background()
	svc := NewService(newTestDB(t), nil, "https://site.example", nil, nil)
	claims := oidcClaims{Name: "测试选手", Email: "player@example.org", EmailVerified: true}
	first, err := svc.oidcAccount(ctx, "https://issuer.example", "first", claims)
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.oidcAccount(ctx, "https://issuer.example", "first", oidcClaims{})
	if err != nil || again != first {
		t.Fatalf("repeat login did not preserve identity: %d %v", again, err)
	}
	second, err := svc.oidcAccount(ctx, "https://issuer.example", "second", claims)
	if err != nil || second == first {
		t.Fatalf("two different subjects shared an account: %d %v", second, err)
	}
	viewer, err := svc.BuildViewer(ctx, second)
	if err != nil || viewer == nil || viewer.Superuser || viewer.Email != "" {
		t.Fatalf("incorrect new account permissions or contact email: %+v %v", viewer, err)
	}
}

func TestOIDCOnlyAllowsThreeProvidersAndClosesPasswordRoutes(t *testing.T) {
	svc := NewService(newTestDB(t), nil, "https://site.example", nil, nil)
	svc.oidcLogin = &oidcLogin{config: oauth2.Config{ClientID: "test", Endpoint: oauth2.Endpoint{AuthURL: "https://issuer.example/authorize"}}}
	reg := &api.Registry{}
	NewModule(svc).Routes(reg)
	svc.OIDCRoutes(reg)
	h := reg.Handler(nil)
	post := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, req)
		return recorder
	}
	for _, path := range []string{"/api/auth/login", "/api/auth/register", "/api/auth/reset-password/complete"} {
		if response := post(path, ""); response.Code != http.StatusNotFound {
			t.Errorf("%s status = %d", path, response.Code)
		}
	}
	for _, provider := range []string{"wechat", "google", "github"} {
		response := post(oidcStart, "provider="+provider+"&agree=yes&next=%2F%2Fevil.example")
		var body struct{ URL string }
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid %s authorization response: %v", provider, err)
		}
		target, err := url.Parse(body.URL)
		if err != nil || target.Host != "issuer.example" || target.Query().Get("provider_hint") != provider ||
			target.Query().Get("state") == "" || target.Query().Get("nonce") == "" ||
			target.Query().Get("code_challenge_method") != "S256" ||
			len(response.Result().Cookies()) != 1 {
			t.Errorf("invalid %s authorization request", provider)
		}
	}
	for _, body := range []string{"provider=password&agree=yes", "provider=github"} {
		if response := post(oidcStart, body); response.Header().Get("Location") != oidcError {
			t.Errorf("accepted invalid authorization form %q", body)
		}
	}
	if oidcNext("//evil.example") != "/" || oidcNext("/%2fexample.org") != "/" || oidcNext("/news/") != "/news/" {
		t.Fatal("invalid return URL handling")
	}
}
