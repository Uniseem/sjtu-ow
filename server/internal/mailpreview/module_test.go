package mailpreview

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
)

func previewHarness(viewer **app.Viewer) http.Handler {
	resolve := func(*http.Request) *app.Viewer { return *viewer }
	registry := &api.Registry{}
	NewModule(resolve).Routes(registry)
	return registry.Handler(resolve)
}

func TestMailSamplesAuthCSPAndRendering(t *testing.T) {
	admin := &app.Viewer{ID: 1, EmailVerified: true, Caps: map[app.Cap]struct{}{"admin.enter": {}}}
	viewer := admin
	handler := previewHarness(&viewer)
	request := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	if res := request("/api/admin/mail-samples"); res.Code != http.StatusOK {
		t.Fatalf("admin catalogue: %d %s", res.Code, res.Body.String())
	}
	var out SampleOut
	res := request("/api/admin/mail-samples/verify")
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &out) != nil || !strings.Contains(out.HTML, "data:image/png;base64,") {
		t.Fatalf("detail lacks production mail document: %d", res.Code)
	}

	for _, suffix := range []string{"preview", "text"} {
		r := request("/api/admin/mail-samples/verify/" + suffix)
		if r.Code != http.StatusOK || !strings.Contains(r.Header().Get("Cache-Control"), "no-store") || !strings.Contains(r.Header().Get("Content-Security-Policy"), "sandbox") {
			t.Fatalf("%s invalid headers: code=%d headers=%v", suffix, r.Code, r.Header())
		}
	}

	viewer = &app.Viewer{ID: 2, EmailVerified: true, Caps: map[app.Cap]struct{}{}}
	if r := request("/api/admin/mail-samples"); r.Code != http.StatusForbidden {
		t.Fatalf("member catalogue: %d", r.Code)
	}
	if r := request("/api/admin/mail-samples/verify/preview"); r.Code != http.StatusNotFound {
		t.Fatalf("member raw preview: %d", r.Code)
	}
	viewer = nil
	if r := request("/api/admin/mail-samples"); r.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous catalogue: %d", r.Code)
	}

	byKey := map[string]bool{}
	for _, sample := range Catalogue() {
		if byKey[sample.Key] {
			t.Fatalf("duplicate key: %s", sample.Key)
		}
		byKey[sample.Key] = true
		rendered, err := BrowserHTML(sample.Letter, sample.Name)
		if err != nil || strings.Contains(rendered, "cid:") {
			t.Fatalf("render %s: %v", sample.Key, err)
		}
		for _, cid := range []string{"ow-mark", "ow-horizon"} {
			if !strings.Contains(rendered, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(mail.Art()[cid])) {
				t.Fatalf("sample %s omitted art %s", sample.Key, cid)
			}
		}
	}

	escaped, err := BrowserHTML(mail.Letter{Subject: `<script>alert(1)</script>`, Lead: `<img src=x onerror=alert(2)>`, Action: []string{"Unsafe", "javascript:alert(3)"}}, `<svg onload=alert(4)>`)
	if err != nil || strings.Contains(escaped, "<script") || strings.Contains(escaped, "<svg") || strings.Contains(escaped, `href="javascript:`) {
		t.Fatalf("executable input not escaped: err=%v", err)
	}
}
