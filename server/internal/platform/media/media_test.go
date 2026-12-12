package media

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func makePNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestMediaUploadThumbnailsCollectionsAndPermissions(t *testing.T) {
	tmp := t.TempDir()
	d, err := db.Open(filepath.Join(tmp, "media.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,is_superuser,created_at,updated_at)
			VALUES (1,'c1@sjtu.edu.cn','c1@sjtu.edu.cn','h','投稿1',1,'2026-01-01','2026-01-01','2026-01-01',1,0,'2026-01-01','2026-01-01'),
			       (2,'c2@sjtu.edu.cn','c2@sjtu.edu.cn','h','投稿2',1,'2026-01-01','2026-01-01','2026-01-01',1,0,'2026-01-01','2026-01-01'),
			       (3,'su@sjtu.edu.cn','su@sjtu.edu.cn','h','超管',1,'2026-01-01','2026-01-01','2026-01-01',1,1,'2026-01-01','2026-01-01')`)
		return err
	})

	svc := NewService(d, filepath.Join(tmp, "data"), filepath.Join(tmp, "media"))
	mod := NewModule(svc)
	c1 := &app.Ctx{Context: context.Background(), Viewer: &app.Viewer{ID: 1, Caps: map[app.Cap]struct{}{"admin.enter": {}, "images.contribute": {}}}}
	c2 := &app.Ctx{Context: context.Background(), Viewer: &app.Viewer{ID: 2, Caps: map[app.Cap]struct{}{"admin.enter": {}, "images.contribute": {}}}}
	su := &app.Ctx{Context: context.Background(), Viewer: &app.Viewer{ID: 3, Superuser: true, Caps: map[app.Cap]struct{}{"admin.enter": {}, "images.contribute": {}, "images.manage": {}}}}

	raw := makePNG(120, 80)
	if _, err := svc.Upload(c1, UploadInput{Title: "非法集合", FileName: "a.png", CollectionKey: "default_cover", CheckCollectionAccess: true, Reader: bytes.NewReader(raw), FileSize: int64(len(raw))}); err == nil {
		t.Fatal("contributor uploaded to restricted collection")
	}
	img, err := svc.Upload(c1, UploadInput{Title: "投稿图", FileName: "ok.png", CollectionKey: "contributed", CheckCollectionAccess: true, Reader: bytes.NewReader(raw), FileSize: int64(len(raw))})
	if err != nil || img.Width != 120 {
		t.Fatalf("upload=%+v err=%v", img, err)
	}
	if err := svc.DeleteImage(c2, img.ID); err == nil {
		t.Fatal("other contributor deleted image")
	}

	reg := &api.Registry{}
	mod.Routes(reg)
	rec := httptest.NewRecorder()
	reg.Handler(func(*http.Request) *app.Viewer { return nil }).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/media/r/1/fill-96x96.webp", nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("thumb=%d ct=%s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !LegacyRenditionPath("images/foo.webp") || LegacyRenditionPath("../secret.webp") {
		t.Fatal("legacy path validation broken")
	}
	if err := svc.DeleteImage(c1, img.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(svc.MasterPath(img.ID)); !os.IsNotExist(err) {
		t.Fatal("master file not removed")
	}

	// Collection create/rename/delete by superuser
	colRes, err := mod.createCollection(su, struct {
		Name     string `json:"name"`
		ParentID api.ID `json:"parent_id"`
	}{Name: "子图库", ParentID: 1})
	if err != nil || !strings.HasPrefix(colRes.Collection.Key, "collection_") {
		t.Fatalf("create col=%+v err=%v", colRes, err)
	}
	if _, err := mod.deleteCollection(su, api.IDIn{ID: api.ID(colRes.Collection.ID)}); err != nil {
		t.Fatal(err)
	}
}
