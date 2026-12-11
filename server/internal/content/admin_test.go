package content

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
)

func TestAdminArticlesRevisionsCategoriesSiteDraftsAndPreviews(t *testing.T) {
	d, svc, mod, clk := newEnv(t)
	u1 := viewerCtx(clk, 1, false, nil)
	u2 := viewerCtx(clk, 2, false, nil)
	ed := viewerCtx(clk, 3, true, nil, CapArticlesEditAny, CapArticlesEditAuthor, CapCategoriesManage, CapSitePagesManage)

	reg := &api.Registry{}
	var activeViewer *app.Viewer
	mod.SetPreviewResolver(func(*http.Request) *app.Viewer { return activeViewer })
	mod.SetPreviewStylesheet("/static/css/reader.css")
	mod.Routes(reg)
	call := func(v *app.Viewer, method, path, body string) *httptest.ResponseRecorder {
		activeViewer = v
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		reg.Handler(func(*http.Request) *app.Viewer { return v }).ServeHTTP(rec, req)
		return rec
	}

	openCat := int64(2)
	draft, err := svc.CreateDraft(u1, CreateDraftInput{Title: "初稿", CategoryID: &openCat, Summary: "S", BodyMD: "正文"})
	if err != nil {
		t.Fatal(err)
	}
	// Author isolation: u2 cannot read u1's draft detail or preview
	if rec := call(u2.Viewer, http.MethodGet, fmt.Sprintf("/api/admin/articles/%d", draft.ID), ""); rec.Code != 404 {
		t.Fatalf("other user detail=%d", rec.Code)
	}
	if rec := call(u2.Viewer, http.MethodGet, fmt.Sprintf("/api/admin/articles/%d/preview-page", draft.ID), ""); rec.Code != 404 {
		t.Fatalf("other user preview-page=%d", rec.Code)
	}

	// Editor sets protected slug; contributor restores older revision -> protected slug preserved!
	s1, err := svc.SaveDraft(ed, draft.ID, SaveDraftInput{BaseVersion: 1, Changes: map[string]any{"slug": "protected-slug", "title": "编辑改版"}})
	if err != nil {
		t.Fatal(err)
	}
	revs, err := mod.articleRevisions(u1, draft.ID)
	if err != nil || len(revs.Items) != 2 {
		t.Fatalf("revs=%+v err=%v", revs, err)
	}
	oldestRevID := revs.Items[len(revs.Items)-1].ID
	if _, err := mod.restoreRevision(u1, api.ID(draft.ID), api.ID(oldestRevID), s1.Version); err != nil {
		t.Fatal(err)
	}
	proj, err := mod.editorProjection(u1, &Article{Page: Page{ID: draft.ID}})
	_ = proj
	detailRec := call(u1.Viewer, http.MethodGet, fmt.Sprintf("/api/admin/articles/%d", draft.ID), "")
	if detailRec.Code != 200 || !strings.Contains(detailRec.Body.String(), `"slug":"protected-slug"`) || !strings.Contains(detailRec.Body.String(), `"guide":true`) {
		t.Fatalf("restored detail=%d %s", detailRec.Code, detailRec.Body.String())
	}

	// Category usage protects categories referenced by latest draft
	if err := deleteCategory(context.Background(), d, openCat); err == nil {
		t.Fatal("used category should not delete")
	}
	newCat := &Category{Name: "新栏目", Slug: "fresh", AllowSubmission: true}
	if err := createCategory(context.Background(), d, newCat); err != nil {
		t.Fatal(err)
	}
	if err := deleteCategory(context.Background(), d, newCat.ID); err != nil {
		t.Fatal(err)
	}

	// Plain page draft does not mutate live site page until publish
	if rec := call(ed.Viewer, http.MethodPatch, "/api/admin/pages/2", `{"base_version":1,"changes":{"title":"新关于","body_md":"草稿关于"}}`); rec.Code != 200 {
		t.Fatalf("patch plain=%d %s", rec.Code, rec.Body.String())
	}
	if sp, _ := getSitePageBySlug(context.Background(), d.ReadPool(), "about"); sp.Title != "关于我们" {
		t.Fatalf("live changed prematurely: %+v", sp)
	}
	if rec := call(ed.Viewer, http.MethodPost, "/api/admin/pages/2/publish", `{"base_version":2}`); rec.Code != 200 {
		t.Fatalf("publish plain=%d %s", rec.Code, rec.Body.String())
	}
	if sp, _ := getSitePageBySlug(context.Background(), d.ReadPool(), "about"); sp.Title != "新关于" {
		t.Fatalf("live not updated: %+v", sp)
	}

	// News intro & Home pins scope drafts + Markdown preview ownership & XSS sanitization
	if rec := call(ed.Viewer, http.MethodPatch, "/api/admin/news-intro", `{"base_version":0,"changes":{"intro_md":"新导语"}}`); rec.Code != 200 {
		t.Fatalf("patch news=%d %s", rec.Code, rec.Body.String())
	}
	if rec := call(ed.Viewer, http.MethodPost, "/api/admin/news-intro/publish", `{"base_version":1}`); rec.Code != 200 {
		t.Fatalf("publish news=%d %s", rec.Code, rec.Body.String())
	}
	prevRec := call(u1.Viewer, http.MethodPost, "/api/admin/markdown/preview", `{"body_md":"安全 **粗体** <script>alert(1)</script>"}`)
	if prevRec.Code != 200 {
		t.Fatalf("md preview=%d %s", prevRec.Code, prevRec.Body.String())
	}
	var prevOut struct {
		PreviewURL string `json:"preview_url"`
	}
	_ = json.Unmarshal(prevRec.Body.Bytes(), &prevOut)
	if other := call(u2.Viewer, http.MethodGet, prevOut.PreviewURL, ""); other.Code != 404 {
		t.Fatalf("preview token leaked to other user: %d", other.Code)
	}
	own := call(u1.Viewer, http.MethodGet, prevOut.PreviewURL, "")
	if own.Code != 200 || strings.Contains(own.Body.String(), "<script>") || !strings.Contains(own.Body.String(), "<strong>粗体</strong>") {
		t.Fatalf("own preview=%d %s", own.Code, own.Body.String())
	}
}
