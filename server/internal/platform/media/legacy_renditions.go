package media

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func LegacyRenditionPath(file string) bool {
	if strings.ContainsAny(file, "\\\x00") || path.Clean(file) != file || !strings.HasPrefix(file, "images/") {
		return false
	}
	switch strings.ToLower(path.Ext(file)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return true
	}
	return false
}

func within(root, rel string) (string, bool) {
	if root == "" || rel == "" || filepath.IsAbs(rel) {
		return "", false
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	full := filepath.Clean(filepath.Join(absRoot, filepath.FromSlash(rel)))
	if !strings.HasPrefix(full, absRoot+string(filepath.Separator)) {
		return "", false
	}
	return full, true
}

func (s *Service) deleteLegacyRenditionFiles(id int64) {
	manifest := s.MasterPath(id) + ".legacy.json"
	data, err := os.ReadFile(manifest)
	if err != nil || len(data) > 1<<20 {
		return
	}
	var files []string
	if json.Unmarshal(data, &files) != nil {
		return
	}
	for _, file := range files {
		if LegacyRenditionPath(file) {
			if target, ok := within(s.mediaDir, file); ok {
				_ = os.Remove(target)
			}
		}
	}
	_ = os.Remove(manifest)
}
