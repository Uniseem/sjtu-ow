package media

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyRenditionCleanupAndPathSafety(t *testing.T) {
	for _, file := range []string{"../outside.png", "images/../a.png", "/images/a.png", "original_images/a.png", "images/a.svg", "images\\a.png"} {
		if LegacyRenditionPath(file) {
			t.Fatalf("unsafe public path accepted: %s", file)
		}
	}
	d, dir := setupTestDB(t)
	s := NewService(d, filepath.Join(dir, "new-data"), filepath.Join(dir, "new-media"))
	if err := os.MkdirAll(filepath.Join(s.mediaDir, "images"), 0755); err != nil {
		t.Fatal(err)
	}
	data := createTestImage(32, 20)
	for _, name := range []string{"first.png", "second.png"} {
		if err := os.WriteFile(filepath.Join(s.mediaDir, "images", name), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := s.MasterPath(701) + ".legacy.json"
	if err := os.MkdirAll(filepath.Dir(manifest), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte(`["images/first.png","../outside.png"]`), 0600); err != nil {
		t.Fatal(err)
	}
	s.DeleteImageFiles(701)
	if _, err := os.Stat(filepath.Join(s.mediaDir, "images", "first.png")); !os.IsNotExist(err) {
		t.Fatal("retired old avatar URL remained public")
	}
	if _, err := os.Stat(filepath.Join(s.mediaDir, "images", "second.png")); err != nil {
		t.Fatal("unrelated image removed")
	}
}
