package fonts

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func fakeWOFF2() []byte {
	b := make([]byte, 64)
	copy(b[:4], "wOF2")
	binary.BigEndian.PutUint32(b[8:12], 64)
	binary.BigEndian.PutUint16(b[12:14], 1)
	binary.BigEndian.PutUint32(b[16:20], 128)
	return b
}

func makeZipPkg(t *testing.T, family string, weight int) []byte {
	t.Helper()
	sliceBytes := fakeWOFF2()
	hash := digest(sliceBytes)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	sw, _ := zw.Create("slices/" + hash + ".woff2")
	_, _ = sw.Write(sliceBytes)
	mw, _ := zw.Create("manifest.json")
	_ = json.NewEncoder(mw).Encode(Manifest{
		Version: 1, Family: family, DisplayName: family, License: "MIT", LicenseConfirmed: true,
		Faces: []Face{{Weight: weight, Style: "normal", GlyphCount: 100, Slices: []Slice{{Path: "slices/" + hash + ".woff2", UnicodeRange: "U+0020-007F", SHA256: hash, Bytes: int64(len(sliceBytes))}}}},
	})
	_ = zw.Close()
	return buf.Bytes()
}

func TestFontImportUploadTypographyDownloadCleanupAndGuards(t *testing.T) {
	if publicAddress(netip.MustParseAddr("127.0.0.1")) || publicAddress(netip.MustParseAddr("10.0.0.1")) || !publicAddress(netip.MustParseAddr("8.8.8.8")) {
		t.Fatal("publicAddress guard broken")
	}
	if _, err := allowedGoogleURL("https://evil.example.com/font.woff2", "fonts.gstatic.com"); err == nil {
		t.Fatal("expected Google URL host rejection")
	}

	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "fonts.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	ts := db.FormatUTC(now)
	_ = d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,is_superuser,created_at,updated_at) VALUES (1,'a@sjtu.edu.cn','a@sjtu.edu.cn','h','站长',1,?,?,?,?,1,?,?)`, ts, ts, ts, 1, ts, ts)
		return err
	})
	mediaDir, uploadDir := filepath.Join(dir, "media"), filepath.Join(dir, "uploads")
	svc := NewService(d, mediaDir, uploadDir)
	ctx := &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now), Viewer: &app.Viewer{ID: 1, EmailVerified: true, Superuser: true}}

	// Chunked upload + package import
	pkg400 := makeZipPkg(t, "Inter", 400)
	up, err := svc.beginUpload(ctx, BeginUploadIn{Name: "inter.zip", TotalBytes: int64(len(pkg400)), LicenseConfirmed: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.uploadChunk(ctx, UploadChunkIn{ID: 1, Offset: 0, DataBase64: base64.StdEncoding.EncodeToString(pkg400)}); err != nil {
		t.Fatal(err)
	}
	det, err := svc.importFont(ctx, ImportIn{Source: "package", UploadID: up.ID, PackageName: "inter.zip", LicenseConfirmed: true})
	if err != nil || det.Font.Family != "Inter" || len(det.Slices) != 1 {
		t.Fatalf("import=%+v err=%v", det, err)
	}

	// Add weight 700 directly via base64
	pkg700 := makeZipPkg(t, "Inter", 700)
	det, err = svc.importFont(ctx, ImportIn{FamilyID: det.Font.ID, Source: "package", PackageBase64: base64.StdEncoding.EncodeToString(pkg700), LicenseConfirmed: true})
	if err != nil || len(det.Slices) != 2 {
		t.Fatalf("add face=%+v err=%v", det, err)
	}

	// Bind body region to Inter 400 and verify preview + patch + delete-in-use guard
	tp, err := readTypography(ctx.Context, d.ReadPool())
	if err != nil {
		t.Fatal(err)
	}
	for i := range tp.Regions {
		if tp.Regions[i].Region == "body" {
			tp.Regions[i].Mode, tp.Regions[i].FamilyID, tp.Regions[i].Weight = "custom", &det.Font.ID, 400
		}
	}
	if prev, err := svc.preview(ctx, PreviewIn{Regions: tp.Regions}); err != nil || !strings.HasPrefix(prev.CSSPath, "/media/fonts/css/preview.") {
		t.Fatalf("preview=%+v err=%v", prev, err)
	}
	saved, err := svc.patchTypography(ctx, PatchTypographyIn{BaseVersion: tp.Version, Changes: TypographyChanges{Regions: &tp.Regions}})
	if err != nil || saved.Version != tp.Version+1 {
		t.Fatalf("patch=%+v err=%v", saved, err)
	}
	if ptr, err := svc.CSSPointer(ctx.Context); err != nil || !strings.HasPrefix(ptr, "/media/fonts/css/fonts.") {
		t.Fatalf("pointer=%q err=%v", ptr, err)
	}
	if _, err := svc.delete(ctx, det.Font.ID); err == nil {
		t.Fatal("expected delete refusal while font is used by body")
	}

	//Unused weight 700 can still be downloaded & deleted
	var face700 int64
	for _, sl := range det.Slices {
		if sl.Weight == 700 {
			face700 = sl.ID
		}
	}
	if dl, err := svc.downloadFace(ctx, face700); err != nil || dl.DataBase64 == "" {
		t.Fatalf("download=%+v err=%v", dl, err)
	}
	if _, err := svc.deleteFace(ctx, face700); err != nil {
		t.Fatalf("delete unused weight 700: %v", err)
	}

	// faces.css requires superuser
	mod := NewModule(svc)
	mod.SetViewerResolver(func(*http.Request) *app.Viewer { return ctx.Viewer })
	rec := httptest.NewRecorder()
	mod.facesCSS(rec, httptest.NewRequest(http.MethodGet, "/api/admin/fonts/faces.css", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "@font-face") {
		t.Fatalf("facesCSS=%d %s", rec.Code, rec.Body.String())
	}

	// CleanupExpired cleans consumed uploads
	if n, err := svc.CleanupExpired(context.Background(), now.Add(2*time.Hour)); err != nil || n != 1 {
		t.Fatalf("cleanup=%d err=%v", n, err)
	}
	_ = os.RemoveAll(dir)
}
