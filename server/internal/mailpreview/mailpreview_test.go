package mailpreview

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
)

func TestMailPreviewCatalogueAndRoutes(t *testing.T) {
	if _, ok := Find("verify"); !ok || len(Catalogue()) < 15 {
		t.Fatal("catalogue incomplete")
	}
	reg := &api.Registry{}
	v := &app.Viewer{ID: 1, EmailVerified: true, Superuser: true, Caps: map[app.Cap]struct{}{"admin.enter": {}}}
	NewModule(func(*http.Request) *app.Viewer { return v }).Routes(reg)
	h := reg.Handler(func(*http.Request) *app.Viewer { return v })
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/admin/mail-samples/verify/preview", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "482915") {
		t.Fatalf("preview=%d %s", rec.Code, rec.Body.String())
	}
}
