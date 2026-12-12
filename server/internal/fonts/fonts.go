package fonts

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

const MaxPackageBytes, MaxSliceBytes, MaxSlices, ChunkBytes = 64 << 20, 8 << 20, 1024, 128 << 10

type (
	Service struct {
		d                   *db.DB
		mediaDir, uploadDir string
		googleClient        *http.Client
	}
	Module struct {
		svc      *Service
		resolver api.ViewerResolver
	}
	Slice struct {
		Path         string `json:"path"`
		UnicodeRange string `json:"unicode_range"`
		SHA256       string `json:"sha256"`
		Bytes        int64  `json:"bytes"`
	}
	Face struct {
		GlyphCount int64   `json:"glyph_count,omitempty"`
		ID         int64   `json:"-"`
		Status     string  `json:"status,omitempty"`
		Error      string  `json:"error,omitempty"`
		Weight     int     `json:"weight"`
		Style      string  `json:"style"`
		Slices     []Slice `json:"slices"`
		Bytes      int64   `json:"bytes"`
	}
	Font struct {
		SourceRef     string   `json:"source_ref"`
		LicenseType   string   `json:"license_type"`
		LicenseNote   string   `json:"license_note"`
		CreatedByName string   `json:"created_by_name"`
		ID            int64    `json:"id"`
		Family        string   `json:"family"`
		DisplayName   string   `json:"display_name"`
		Source        string   `json:"source"`
		License       string   `json:"license"`
		Weights       []int    `json:"weights"`
		Status        string   `json:"status"`
		Bytes         int64    `json:"bytes"`
		Slices        int      `json:"slices"`
		Error         string   `json:"error"`
		UsedBy        []string `json:"used_by"`
		CreatedAt     string   `json:"created_at"`
		CanDelete     bool     `json:"can_delete"`
		CSSName       string   `json:"css_name"`
	}
	FontList struct {
		FacesCSSURL string `json:"faces_css_url"`
		Fonts       []Font `json:"fonts"`
	}
	FaceStats struct {
		GlyphCount int64  `json:"glyph_count"`
		ID         int64  `json:"id"`
		CanDelete  bool   `json:"can_delete"`
		Style      string `json:"style"`
		Status     string `json:"status"`
		Error      string `json:"error"`
		Weight     int    `json:"weight"`
		Files      int    `json:"files"`
		Bytes      int64  `json:"bytes"`
	}
	FontDetail struct {
		FacesCSSURL string      `json:"faces_css_url"`
		Font        Font        `json:"font"`
		Slices      []FaceStats `json:"slices"`
	}
	ImportIn struct {
		FamilyID         int64  `json:"family_id,omitempty"`
		Source           string `json:"source"`
		Family           string `json:"family,omitempty"`
		DisplayName      string `json:"display_name,omitempty"`
		Weights          []int  `json:"weights,omitempty"`
		PackageName      string `json:"package_name,omitempty"`
		PackageBase64    string `json:"package_base64,omitempty"`
		UploadID         int64  `json:"upload_id,omitempty"`
		LicenseConfirmed bool   `json:"license_confirmed"`
	}
	Result = api.ResultOut
	Region struct {
		Region           string   `json:"region"`
		Label            string   `json:"label"`
		Mode             string   `json:"mode"`
		FamilyID         *int64   `json:"family_id"`
		Weight           int      `json:"weight"`
		SizeRem          *float64 `json:"size_rem"`
		LineHeight       *float64 `json:"line_height"`
		LetterSpacingEM  *float64 `json:"letter_spacing_em"`
		AvailableWeights []int    `json:"available_weights"`
		Slices           int      `json:"slices"`
		Bytes            int64    `json:"bytes"`
	}
	TypographyValues struct {
		Regions []Region `json:"regions"`
	}
	TypographyPage struct {
		Version     int64    `json:"version"`
		Regions     []Region `json:"regions"`
		Fonts       []Font   `json:"fonts"`
		Warnings    []string `json:"warnings"`
		CSSPath     string   `json:"css_path"`
		GeneratedAt *string  `json:"generated_at"`
	}
	TypographyChanges struct {
		Regions *[]Region `json:"regions,omitempty"`
	}
	PatchTypographyIn = api.BodyPatchFor[TypographyChanges]
	SaveOut           struct {
		Values  *TypographyValues   `json:"values,omitempty"`
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		SavedAt string              `json:"saved_at"`
	}
	PreviewIn struct {
		Regions []Region `json:"regions"`
	}
	PreviewOut struct {
		CSSPath string `json:"css_path"`
	}
	DownloadOut struct {
		Filename   string `json:"filename"`
		DataBase64 string `json:"data_base64"`
	}
	Manifest struct {
		Version          int    `json:"version"`
		Family           string `json:"family"`
		DisplayName      string `json:"display_name"`
		License          string `json:"license"`
		LicenseConfirmed bool   `json:"license_confirmed"`
		Faces            []Face `json:"faces"`
	}
	BeginUploadIn struct {
		Name             string `json:"name"`
		TotalBytes       int64  `json:"total_bytes"`
		LicenseConfirmed bool   `json:"license_confirmed"`
	}
	UploadOut struct {
		ID         int64  `json:"id"`
		TotalBytes int64  `json:"total_bytes"`
		ChunkSize  int    `json:"chunk_size"`
		ExpiresAt  string `json:"expires_at"`
	}
	UploadChunkIn struct {
		ID         api.ID `path:"id"`
		Offset     int64  `json:"offset"`
		DataBase64 string `json:"data_base64"`
	}
	preparedFont struct {
		manifest          Manifest
		data              map[string][]byte
		source, sourceRef string
	}
	upload struct {
		id, owner, total    int64
		token, name, expire string
	}
)

var (
	regionOrder     = []string{"body", "h1", "h2", "h3", "h4", "nav", "button", "numeric", "mono"}
	regionLabels    = map[string]string{"body": "正文", "h1": "一级标题", "h2": "二级标题", "h3": "三级标题", "h4": "四级标题", "nav": "导航栏", "button": "按钮", "numeric": "数字与数据", "mono": "游戏 ID 与代码"}
	regionVars      = map[string]string{"body": "body", "h1": "h1", "h2": "h2", "h3": "h3", "h4": "h4", "nav": "nav", "button": "button", "numeric": "numeric", "mono": "code"}
	regionSelectors = map[string]string{"body": "body", "h1": "h1", "h2": "h2", "h3": "h3", "h4": "h4, h5, h6", "nav": ".font-nav", "button": ".font-button, .c-btn", "numeric": ".font-numeric", "mono": ".font-code"}
	fontObjectPath  = regexp.MustCompile(`^fonts/objects/([0-9a-f]{64})\.woff2$`)
	unicodeRanges   = regexp.MustCompile(`(?i)^U\+[0-9A-F?]{1,6}(?:-[0-9A-F]{1,6})?(?:\s*,\s*U\+[0-9A-F?]{1,6}(?:-[0-9A-F?]{1,6})?)*$`)
	familyPattern   = regexp.MustCompile(`^[\pL\pN _-]{1,120}$`)
	facePattern     = regexp.MustCompile(`(?s)@font-face\s*\{([^}]+)\}`)
	srcPattern      = regexp.MustCompile(`url\(\s*['"]?([^'"\s)]+)['"]?\s*\)`)
	blockedNetworks = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("224.0.0.0/4"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("::/128"), netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("fe80::/10"), netip.MustParsePrefix("ff00::/8"), netip.MustParsePrefix("2001:db8::/32"),
	}
)

func NewService(d *db.DB, mediaDir, uploadDir string) *Service {
	return &Service{d: d, mediaDir: mediaDir, uploadDir: uploadDir}
}
func NewModule(svc *Service) *Module                           { return &Module{svc: svc} }
func (m *Module) SetViewerResolver(resolve api.ViewerResolver) { m.resolver = resolve }
func validWeight(w int) bool                                   { return w >= 100 && w <= 900 && w%100 == 0 }
func stamp(at time.Time) string                                { return db.FormatUTC(at.UTC()) }
func decimal(v float64) string                                 { return strconv.FormatFloat(v, 'f', -1, 64) }
func digest(b []byte) string                                   { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
func requireSuperuser(ctx *app.Ctx) error                      { _, err := api.RequireSuper(ctx); return err }
func validUnicodeRange(v string) bool {
	return v == "" || (len(v) <= 65536 && unicodeRanges.MatchString(v))
}
func validSavedSlice(sl Slice) bool {
	return cleanEntry(sl.Path) && strings.HasPrefix(sl.Path, "fonts/") && strings.HasSuffix(sl.Path, ".woff2") && validUnicodeRange(sl.UnicodeRange)
}
func cleanEntry(name string) bool {
	return name != "" && !strings.HasPrefix(name, "/") && !strings.Contains(name, `\`) && path.Clean(name) == name && !strings.Contains(name, ":") && name != ".." && !strings.HasPrefix(name, "../")
}
func randomToken() (string, error) {
	var b [24]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}
func (s *Service) CSSPointer(ctx context.Context) (string, error) {
	return db.Cached(s.d, "fonts:css", func() (p string, err error) {
		return p, s.d.ReadPool().QueryRowContext(ctx, "SELECT css_path FROM typography_state WHERE id=1").Scan(&p)
	})
}
func openDirRoot(dir string, perm os.FileMode) (*os.Root, error) {
	if err := os.MkdirAll(dir, perm); err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}
func (s *Service) openRoot() (*os.Root, error) { return openDirRoot(s.mediaDir, 0755) }
func (s *Service) uploadRoot() (*os.Root, error) {
	return openDirRoot(api.If(s.uploadDir != "", s.uploadDir, filepath.Join(filepath.Dir(s.mediaDir), "fontuploads")), 0700)
}
func writeAtomicTemp(root *os.Root, temp string, perm os.FileMode, data []byte) error {
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	return errors.Join(werr, f.Sync(), f.Close())
}
func (s *Service) writeBlob(relative string, data []byte) error {
	root, err := s.openRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	err = root.MkdirAll(path.Dir(relative), 0755)
	var tok string
	db.Assign(&err, &tok, randomToken)
	temp := relative + ".tmp-" + tok
	defer root.Remove(temp)
	db.Run(&err, func() error { return writeAtomicTemp(root, temp, 0644, data) })
	db.Run(&err, func() error { return root.Rename(temp, relative) })
	return err
}
func effectiveID(r Region, bodyID *int64) *int64 {
	return api.If(r.Mode == "custom", r.FamilyID, api.If(r.Mode == "inherit", bodyID, nil))
}
func bodyCustomID(regions []Region) *int64 {
	for _, r := range regions {
		if r.Region == "body" && r.Mode == "custom" {
			return r.FamilyID
		}
	}
	return nil
}
func usedFacePairs(regions []Region) map[[2]int64]bool {
	bodyID, used := bodyCustomID(regions), map[[2]int64]bool{}
	for _, r := range regions {
		if fam := effectiveID(r, bodyID); fam != nil {
			used[[2]int64{*fam, int64(r.Weight)}] = true
		}
	}
	return used
}
func readRegions(ctx context.Context, q db.DBTX) ([]Region, error) {
	byName := map[string]Region{}
	_, err := db.QueryAll(ctx, q, func(sc db.Scanner) (Region, error) {
		r := Region{AvailableWeights: []int{}}
		err := sc.Scan(&r.Region, &r.Mode, &r.FamilyID, &r.Weight, &r.SizeRem, &r.LineHeight, &r.LetterSpacingEM)
		r.Label, byName[r.Region] = regionLabels[r.Region], r
		return r, err
	}, "SELECT region,mode,family_id,weight,size_rem,line_height,letter_spacing_em FROM typography_rules")
	out := make([]Region, 0, len(regionOrder))
	for _, name := range regionOrder {
		if r, ok := byName[name]; ok {
			out = append(out, r)
		}
	}
	return out, err
}
func readFonts(ctx context.Context, q db.DBTX) (FontList, error) {
	fonts, err := db.QueryAll(ctx, q, func(sc db.Scanner) (Font, error) {
		f := Font{Weights: []int{}, UsedBy: []string{}}
		return f, sc.Scan(&f.ID, &f.Family, &f.DisplayName, &f.CSSName, &f.Source, &f.License, &f.Status, &f.Error, &f.CreatedAt, &f.SourceRef, &f.LicenseType, &f.LicenseNote, &f.CreatedByName)
	}, "SELECT f.id,f.family,f.display_name,f.css_name,f.source,f.license,f.status,f.error,f.created_at,f.source_ref,f.license_type,f.license_note,COALESCE(u.nickname,'—') FROM font_families f LEFT JOIN users u ON u.id=f.created_by ORDER BY f.display_name,f.id")
	out, idx := FontList{Fonts: fonts, FacesCSSURL: "/api/admin/fonts/faces.css"}, map[int64]int{}
	for i, f := range out.Fonts {
		idx[f.ID] = i
	}
	db.Run(&err, func() error {
		_, e := db.QueryAll(ctx, q, func(sc db.Scanner) (id int64, e error) {
			size, weight, style, raw, sl := int64(0), 0, "", "", []Slice(nil)
			if e = sc.Scan(&id, &weight, &style, &raw, &size); e == nil {
				e = json.Unmarshal([]byte(raw), &sl)
			}
			if pos, ok := idx[id]; e == nil && ok {
				if style == "normal" {
					out.Fonts[pos].Weights = append(out.Fonts[pos].Weights, weight)
				}
				out.Fonts[pos].Bytes, out.Fonts[pos].Slices = out.Fonts[pos].Bytes+size, out.Fonts[pos].Slices+len(sl)
			}
			return id, e
		}, "SELECT family_id,weight,style,slices,bytes FROM font_faces WHERE status='ready' ORDER BY family_id,weight,style")
		return e
	})
	var regions []Region
	db.Assign(&err, &regions, func() ([]Region, error) { return readRegions(ctx, q) })
	bodyID := bodyCustomID(regions)
	for _, r := range regions {
		if fam := effectiveID(r, bodyID); fam != nil {
			if pos, ok := idx[*fam]; ok {
				out.Fonts[pos].UsedBy = append(out.Fonts[pos].UsedBy, regionLabels[r.Region])
			}
		}
	}
	for i := range out.Fonts {
		out.Fonts[i].Status = api.If(len(out.Fonts[i].Weights) == 0, "unavailable", out.Fonts[i].Status)
		out.Fonts[i].CanDelete = len(out.Fonts[i].UsedBy) == 0
		sort.Ints(out.Fonts[i].Weights)
	}
	return out, err
}
func readFaces(ctx context.Context, q db.DBTX, id int64) ([]Face, error) {
	return db.QueryAll(ctx, q, func(sc db.Scanner) (f Face, err error) {
		var raw string
		if err = sc.Scan(&f.ID, &f.Weight, &f.Style, &raw, &f.Bytes, &f.Status, &f.Error, &f.GlyphCount); err == nil {
			err = json.Unmarshal([]byte(raw), &f.Slices)
		}
		return f, err
	}, "SELECT id,weight,style,slices,bytes,status,error,glyph_count FROM font_faces WHERE family_id=? ORDER BY weight,style", id)
}
func readFaceByID(ctx context.Context, q db.DBTX, id int64) (family int64, f Face, err error) {
	var raw string
	if err = api.Found(q.QueryRowContext(ctx, "SELECT family_id,id,weight,style,slices,bytes,status,error,glyph_count FROM font_faces WHERE id=?", id).Scan(&family, &f.ID, &f.Weight, &f.Style, &raw, &f.Bytes, &f.Status, &f.Error, &f.GlyphCount), "字体字重不存在"); err == nil {
		err = json.Unmarshal([]byte(raw), &f.Slices)
	}
	return family, f, err
}
func readFont(ctx context.Context, q db.DBTX, id int64) (FontDetail, error) {
	out := FontDetail{Slices: []FaceStats{}, FacesCSSURL: "/api/admin/fonts/faces.css"}
	all, err := readFonts(ctx, q)
	i := slices.IndexFunc(all.Fonts, func(f Font) bool { return f.ID == id })
	if err != nil || i < 0 {
		return out, api.ErrOr(err, api.NotFound("字体不存在"))
	}
	out.Font = all.Fonts[i]
	faces, regions := []Face(nil), []Region(nil)
	db.Assign(&err, &faces, func() ([]Face, error) { return readFaces(ctx, q, id) })
	db.Assign(&err, &regions, func() ([]Region, error) { return readRegions(ctx, q) })
	used := usedFacePairs(regions)
	for _, f := range faces {
		out.Slices = append(out.Slices, FaceStats{GlyphCount: f.GlyphCount, ID: f.ID, CanDelete: !used[[2]int64{id, int64(f.Weight)}], Style: f.Style, Status: f.Status, Error: f.Error, Weight: f.Weight, Files: len(f.Slices), Bytes: f.Bytes})
	}
	return out, err
}
func readTypography(ctx context.Context, q db.DBTX) (TypographyPage, error) {
	out := TypographyPage{Regions: []Region{}, Fonts: []Font{}, Warnings: []string{}}
	err := api.Found(q.QueryRowContext(ctx, "SELECT version,css_path,generated_at FROM typography_state WHERE id=1").Scan(&out.Version, &out.CSSPath, &out.GeneratedAt), "排版设置不存在")
	var list FontList
	db.Assign(&err, &out.Regions, func() ([]Region, error) { return readRegions(ctx, q) })
	db.Assign(&err, &list, func() (FontList, error) { return readFonts(ctx, q) })
	out.Fonts = list.Fonts
	byID := map[int64]Font{}
	for _, f := range list.Fonts {
		byID[f.ID] = f
	}
	bodyID := bodyCustomID(out.Regions)
	for i := range out.Regions {
		r := &out.Regions[i]
		if fam := effectiveID(*r, bodyID); fam == nil {
			r.AvailableWeights = []int{100, 200, 300, 400, 500, 600, 700, 800, 900}
		} else if f, ok := byID[*fam]; !ok {
			out.Warnings = append(out.Warnings, r.Label+"选择的字体不存在。")
		} else {
			r.AvailableWeights, r.Bytes, r.Slices = append([]int{}, f.Weights...), f.Bytes, f.Slices
		}
	}
	return out, err
}
func validateRegions(regions []Region, fonts []Font) map[string][]string {
	if len(regions) != len(regionOrder) {
		return map[string][]string{"regions": {"请提交完整的九个排版区域。"}}
	}
	fields, byID, seen := map[string][]string{}, map[int64]Font{}, map[string]bool{}
	prob := func(cond bool, reg, field, msg string) {
		if cond {
			k := "regions." + reg + "." + field
			fields[k], fields["regions"] = append(fields[k], msg), append(fields["regions"], regionLabels[reg]+"："+msg)
		}
	}
	for _, f := range fonts {
		byID[f.ID] = f
	}
	for _, r := range regions {
		if regionLabels[r.Region] == "" || seen[r.Region] {
			fields["regions"] = append(fields["regions"], "排版区域不正确或重复。")
			continue
		}
		seen[r.Region] = true
		prob(r.Mode != "system" && r.Mode != "inherit" && r.Mode != "custom", r.Region, "mode", "请选择有效字体来源。")
		prob(r.Region == "body" && r.Mode == "inherit", r.Region, "mode", "正文区域不能选「跟随正文」。")
		prob(!validWeight(r.Weight), r.Region, "weight", "字重必须为100至900的整百数。")
		if r.Mode == "custom" {
			if r.FamilyID == nil {
				prob(true, r.Region, "family_id", "选择「字体库中的字体」时必须指定字体。")
			} else if f, ok := byID[*r.FamilyID]; !ok || f.Status != "ready" {
				prob(true, r.Region, "family_id", "字体不存在或未准备好。")
			} else {
				prob(!slices.Contains(f.Weights, r.Weight), r.Region, "weight", "这个字体没有处理完成的该字重，请先处理或换一个字重。")
			}
		}
		for _, c := range []struct {
			f        string
			v        *float64
			min, max float64
		}{{"size_rem", r.SizeRem, -99.999, 99.999}, {"line_height", r.LineHeight, -99.99, 99.99}, {"letter_spacing_em", r.LetterSpacingEM, -99.999, 99.999}} {
			prob(c.v != nil && (math.IsNaN(*c.v) || math.IsInf(*c.v, 0) || *c.v < c.min || *c.v > c.max), r.Region, c.f, "数值超出允许范围。")
		}
	}
	return fields
}
func normalizeRegions(in []Region) []Region {
	byName := map[string]Region{}
	for _, r := range in {
		r.Label, r.AvailableWeights, r.Slices, r.Bytes = regionLabels[r.Region], []int{}, 0, 0
		if r.Mode != "custom" {
			r.FamilyID = nil
		}
		byName[r.Region] = r
	}
	out := make([]Region, 0, len(regionOrder))
	for _, name := range regionOrder {
		out = append(out, byName[name])
	}
	return out
}
func writeFontFace(b *strings.Builder, cssName string, weight int, style string, sl Slice) error {
	if !validSavedSlice(sl) {
		return api.Invalid("已保存的字体分片元数据不正确。")
	}
	fmt.Fprintf(b, "@font-face{font-family:%q;font-weight:%d;font-style:%s;font-display:swap;src:url(%q) format(\"woff2\");", cssName, weight, style, "/media/"+sl.Path)
	if sl.UnicodeRange != "" {
		b.WriteString("unicode-range:" + sl.UnicodeRange + ";")
	}
	b.WriteString("}\n")
	return nil
}
func appendMetricDecls(decls []string, prefix string, r Region, withSize bool) []string {
	if withSize && r.SizeRem != nil {
		decls = append(decls, prefix+"font-size: "+decimal(*r.SizeRem)+"rem;")
	}
	if r.LineHeight != nil {
		decls = append(decls, prefix+"line-height: "+decimal(*r.LineHeight)+";")
	}
	if r.LetterSpacingEM != nil {
		decls = append(decls, prefix+"letter-spacing: "+decimal(*r.LetterSpacingEM)+"em;")
	}
	return decls
}
func buildCSS(ctx context.Context, q db.DBTX, regions []Region, fonts []Font) (string, error) {
	byID := map[int64]Font{}
	for _, f := range fonts {
		byID[f.ID] = f
	}
	bodyID, emitted, facesByID := bodyCustomID(regions), map[[2]int64]bool{}, map[int64][]Face{}
	var b strings.Builder
	b.WriteString("/* 由「设置 → 排版设置」生成，请勿手工编辑。 */\n")
	for _, r := range regions {
		fam := effectiveID(r, bodyID)
		if fam == nil || emitted[[2]int64{*fam, int64(r.Weight)}] {
			continue
		}
		emitted[[2]int64{*fam, int64(r.Weight)}] = true
		faces, ok := facesByID[*fam]
		if !ok {
			var err error
			if faces, err = readFaces(ctx, q, *fam); err != nil {
				return "", err
			}
			facesByID[*fam] = faces
		}
		font, ok := byID[*fam]
		if !ok {
			return "", api.Invalid("排版引用了不存在的字体。")
		}
		for _, face := range faces {
			if face.Weight == r.Weight && face.Style == "normal" && face.Status == "ready" {
				for _, sl := range face.Slices {
					if err := writeFontFace(&b, font.CSSName, face.Weight, "normal", sl); err != nil {
						return "", err
					}
				}
			}
		}
	}
	var vars, rules []string
	for _, r := range regions {
		suf, fb := regionVars[r.Region], api.If(r.Region == "mono", "var(--font-mono-fallback)", "var(--font-fallback)")
		fam := api.If(r.Mode == "inherit", "var(--font-body)", fb)
		if r.Mode == "custom" && r.FamilyID != nil {
			fam = fmt.Sprintf("%q, %s", byID[*r.FamilyID].CSSName, fb)
		}
		vars = append(vars, "  --font-"+suf+": "+fam+";")
		if r.Region == "numeric" && r.Mode == "custom" {
			vars = append(vars, "  --font-figure: "+fam+";")
		}
		var decls []string
		isHeadingOrBody := slices.Contains([]string{"body", "h1", "h2", "h3", "h4"}, r.Region)
		if isHeadingOrBody {
			vars = append(vars, fmt.Sprintf("  --font-%s-weight: %d;", suf, r.Weight))
			if r.SizeRem != nil {
				vars = append(vars, "  --font-"+suf+"-size: "+decimal(*r.SizeRem)+"rem;")
			}
		} else if r.Mode == "custom" {
			decls = append(decls, fmt.Sprintf("  font-weight: %d;", r.Weight))
		}
		if decls = appendMetricDecls(decls, "  ", r, !isHeadingOrBody); len(decls) > 0 {
			rules = append(rules, regionSelectors[r.Region]+" {\n"+strings.Join(decls, "\n")+"\n}")
		}
	}
	b.WriteString(":root {\n" + strings.Join(vars, "\n") + "\n}\n")
	for _, rule := range rules {
		b.WriteString(rule + "\n")
	}
	return b.String(), nil
}
func staleTypo(p TypographyPage) error {
	return api.Stale(map[string]any{"version": p.Version, "values": TypographyValues{Regions: p.Regions}})
}
func (s *Service) patchTypography(ctx *app.Ctx, in PatchTypographyIn) (SaveOut, error) {
	out := SaveOut{Saved: []string{}, Fields: map[string][]string{}, SavedAt: stamp(ctx.Now())}
	err := requireSuperuser(ctx)
	var cur TypographyPage
	db.Assign(&err, &cur, func() (TypographyPage, error) { return readTypography(ctx.Context, s.d.ReadPool()) })
	if err != nil || in.BaseVersion != cur.Version {
		out.Version = cur.Version
		return out, api.ErrOr(err, staleTypo(cur))
	}
	out.Version = cur.Version
	if in.Changes.Regions == nil {
		return out, nil
	}
	if fields := validateRegions(*in.Changes.Regions, cur.Fonts); len(fields) > 0 {
		return out, api.InvalidFields(fields)
	}
	regions := normalizeRegions(*in.Changes.Regions)
	css, err := buildCSS(ctx.Context, s.d.ReadPool(), regions, cur.Fonts)
	rel := "fonts/css/fonts." + digest([]byte(css))[:20] + ".css"
	db.Run(&err, func() error { return s.writeBlob(rel, []byte(css)) })
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
			latest, err := readTypography(c, tx)
			if err != nil || latest.Version != in.BaseVersion {
				return api.ErrOr(err, staleTypo(latest))
			}
			if problems := validateRegions(regions, latest.Fonts); len(problems) > 0 {
				return api.InvalidFields(problems)
			}
			st := tx.Step(c)
			for _, r := range regions {
				st.Exec("UPDATE typography_rules SET mode=?,family_id=?,weight=?,size_rem=?,line_height=?,letter_spacing_em=? WHERE region=?", r.Mode, r.FamilyID, r.Weight, r.SizeRem, r.LineHeight, r.LetterSpacingEM, r.Region)
			}
			st.Exec("UPDATE typography_state SET version=version+1,css_path=?,generated_at=? WHERE id=1", "/media/"+rel, stamp(ctx.Now()))
			out.Version, out.Saved, out.Values = latest.Version+1, []string{"regions"}, &TypographyValues{Regions: regions}
			if st.Err != nil {
				return st.Err
			}
			return api.Audit(c, tx, ctx.Viewer.ID, "typography.update", "typography", 1, map[string]any{"version": out.Version, "css_path": "/media/" + rel}, ctx.Now())
		})
	})
	return out, err
}
func (s *Service) preview(ctx *app.Ctx, in PreviewIn) (PreviewOut, error) {
	err := requireSuperuser(ctx)
	var fonts FontList
	db.Assign(&err, &fonts, func() (FontList, error) { return readFonts(ctx.Context, s.d.ReadPool()) })
	if err == nil {
		if fields := validateRegions(in.Regions, fonts.Fonts); len(fields) > 0 {
			err = api.InvalidFields(fields)
		}
	}
	var css string
	db.Assign(&err, &css, func() (string, error) {
		return buildCSS(ctx.Context, s.d.ReadPool(), normalizeRegions(in.Regions), fonts.Fonts)
	})
	if err != nil {
		return PreviewOut{}, err
	}
	css = strings.ReplaceAll(css, ":root {", "#typography-preview {")
	for _, reg := range regionOrder {
		sel := regionSelectors[reg]
		css = strings.ReplaceAll(css, sel+" {", "#typography-preview "+strings.ReplaceAll(sel, ", ", ", #typography-preview ")+" {")
		decls := []string{"font-family: var(--font-" + regionVars[reg] + ");"}
		for _, st := range in.Regions {
			if st.Region == reg {
				decls = appendMetricDecls(append(decls, fmt.Sprintf("font-weight: %d;", st.Weight)), "", st, true)
			}
		}
		css += "#typography-preview .p-" + regionVars[reg] + " { " + strings.Join(decls, " ") + " }\n"
	}
	rel := "fonts/css/preview." + digest([]byte(css))[:20] + ".css"
	return PreviewOut{CSSPath: "/media/" + rel}, s.writeBlob(rel, []byte(css))
}
func (s *Service) deleteFace(ctx *app.Ctx, id int64) (FontDetail, error) {
	err, family, paths := requireSuperuser(ctx), int64(0), []string(nil)
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
			var face Face
			var err error
			family, face, err = readFaceByID(c, tx, id)
			var regions []Region
			db.Assign(&err, &regions, func() ([]Region, error) { return readRegions(c, tx) })
			if err != nil || usedFacePairs(regions)[[2]int64{family, int64(face.Weight)}] {
				return api.ErrOr(err, api.Invalid("这个字重正在被排版设置使用，请先在排版设置里换成其他字重。"))
			}
			paths = objectPaths([]Face{face})
			if err := db.Exec(c, tx, "DELETE FROM font_faces WHERE id=?", id); err != nil {
				return err
			}
			return api.Audit(c, tx, ctx.Viewer.ID, "font.face_delete", "font", family, map[string]any{"face_id": id}, ctx.Now())
		})
	})
	db.Run(&err, func() error { return s.cleanupBlobPaths(ctx.Context, paths, ctx.Now()) })
	if err != nil {
		return FontDetail{}, err
	}
	return readFont(ctx.Context, s.d.ReadPool(), family)
}
func (s *Service) downloadFace(ctx *app.Ctx, id int64) (DownloadOut, error) {
	err, family, face, detail := requireSuperuser(ctx), int64(0), Face{}, FontDetail{}
	if err == nil {
		family, face, err = readFaceByID(ctx.Context, s.d.ReadPool(), id)
	}
	db.Assign(&err, &detail, func() (FontDetail, error) { return readFont(ctx.Context, s.d.ReadPool(), family) })
	if err != nil || face.Status != "ready" {
		return DownloadOut{}, api.ErrOr(err, api.Invalid("这个字重尚未处理完成。"))
	}
	root, err := s.openRoot()
	if err != nil {
		return DownloadOut{}, err
	}
	defer root.Close()
	var buf bytes.Buffer
	arch, total, seen := zip.NewWriter(&buf), int64(0), map[string]bool{}
	defer arch.Close()
	for idx, sl := range face.Slices {
		if !cleanEntry(sl.Path) || !strings.HasPrefix(sl.Path, "fonts/") || !strings.HasSuffix(sl.Path, ".woff2") {
			return DownloadOut{}, api.Invalid("字体分片路径不正确。")
		}
		f, err := root.Open(sl.Path)
		if err != nil {
			return DownloadOut{}, api.Invalid("字体分片无法读取。")
		}
		data, err := io.ReadAll(io.LimitReader(f, MaxSliceBytes+1))
		_ = f.Close()
		hash := digest(data)
		if err != nil || len(data) > MaxSliceBytes || hash != sl.SHA256 {
			return DownloadOut{}, api.Invalid(api.If(err != nil || len(data) > MaxSliceBytes, "字体分片无法读取。", "字体分片校验失败。"))
		}
		name := "slices/" + hash + ".woff2"
		face.Slices[idx].Path = name
		if seen[name] {
			continue
		}
		if seen[name], total = true, total+int64(len(data)); total > MaxPackageBytes {
			return DownloadOut{}, api.Invalid("字重成品包超过64MB。")
		}
		w, err := arch.Create(name)
		if err == nil {
			_, err = w.Write(data)
		}
		if err != nil {
			return DownloadOut{}, err
		}
	}
	w, err := arch.Create("manifest.json")
	db.Run(&err, func() error {
		return json.NewEncoder(w).Encode(Manifest{Version: 1, Family: detail.Font.Family, DisplayName: detail.Font.DisplayName, License: detail.Font.License, LicenseConfirmed: true, Faces: []Face{face}})
	})
	db.Run(&err, arch.Close)
	return DownloadOut{Filename: fmt.Sprintf("font-%d-%d-%s.zip", family, face.Weight, face.Style), DataBase64: base64.StdEncoding.EncodeToString(buf.Bytes())}, err
}
func (s *Service) libraryCSS(ctx context.Context) (string, error) {
	fonts, err := readFonts(ctx, s.d.ReadPool())
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, font := range fonts.Fonts {
		faces, err := readFaces(ctx, s.d.ReadPool(), font.ID)
		if err != nil {
			return "", err
		}
		for _, face := range faces {
			if face.Status == "ready" {
				for _, sl := range face.Slices {
					if err := writeFontFace(&b, font.CSSName, face.Weight, face.Style, sl); err != nil {
						return "", err
					}
				}
				fmt.Fprintf(&b, ".font-preview-%d-%d-%s{font-family:%q;font-weight:%d;font-style:%s}\n", font.ID, face.Weight, face.Style, font.CSSName, face.Weight, face.Style)
			}
		}
		fmt.Fprintf(&b, ".font-preview-%d{font-family:%q}\n", font.ID, font.CSSName)
	}
	return b.String(), nil
}
func (m *Module) facesCSS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var v *app.Viewer
	if m.resolver != nil {
		v = m.resolver(r)
	}
	if v == nil || v.Disabled || v.ID <= 0 || !v.Superuser {
		http.Error(w, api.If(v == nil || v.Disabled || v.ID <= 0, "要先登录", "没有权限"), api.If(v == nil || v.Disabled || v.ID <= 0, http.StatusUnauthorized, http.StatusForbidden))
		return
	}
	if css, err := m.svc.libraryCSS(r.Context()); err != nil {
		http.Error(w, "暂时无法加载字体预览。", http.StatusInternalServerError)
	} else {
		api.SetHeaders(w, "Content-Type", "text/css; charset=utf-8", "X-Content-Type-Options", "nosniff")
		_, _ = w.Write([]byte(css))
	}
}
func (m *Module) Routes(r *api.Registry) {
	s, library, typography := m.svc, api.Nav("settings", "fonts"), api.Nav("settings", "typography")
	api.Raw(r, http.MethodGet, "/api/admin/fonts/faces.css", nil, m.facesCSS)
	api.Get(r, "/api/admin/fonts", api.Superuser, func(ctx *app.Ctx, _ struct{}) (FontList, error) { return readFonts(ctx.Context, s.d.ReadPool()) }, library)
	api.Get(r, "/api/admin/fonts/{id}", api.Superuser, func(ctx *app.Ctx, in api.IDIn) (FontDetail, error) {
		return readFont(ctx.Context, s.d.ReadPool(), int64(in.ID))
	}, library)
	api.Post(r, "/api/admin/fonts", api.Superuser, s.importFont, library, api.NoLimit("超级管理员显式导入已授权字体，总大小有上限"))
	api.Delete(r, "/api/admin/fonts/{id}", api.Superuser, func(ctx *app.Ctx, in api.IDIn) (Result, error) { return s.delete(ctx, int64(in.ID)) }, library, api.NoLimit("超管删除未被引用的字体，事务内再次查引用"))
	api.Post(r, "/api/admin/fonts/uploads", api.Superuser, s.beginUpload, library, api.NoLimit("超管成品包上传会话，总64MB、最多3个未完成"))
	api.Post(r, "/api/admin/fonts/uploads/{id}/chunks", api.Superuser, s.uploadChunk, library, api.NoLimit("超管上传128KB定长分块，所有者绑定"))
	api.Get(r, "/api/admin/fonts/weights/{id}/download", api.Superuser, func(ctx *app.Ctx, in api.IDIn) (DownloadOut, error) { return s.downloadFace(ctx, int64(in.ID)) }, library)
	api.Delete(r, "/api/admin/fonts/weights/{id}", api.Superuser, func(ctx *app.Ctx, in api.IDIn) (FontDetail, error) { return s.deleteFace(ctx, int64(in.ID)) }, library, api.NoLimit("超管删除未引用字重，事务内复查"))
	api.Get(r, "/api/admin/typography", api.Superuser, func(ctx *app.Ctx, _ struct{}) (TypographyPage, error) {
		return readTypography(ctx.Context, s.d.ReadPool())
	}, typography)
	api.Post(r, "/api/admin/typography/preview", api.Superuser, s.preview, typography, api.NoLimit("超管排版草稿只生成作用域CSS预览，不写设置"))
	api.Patch(r, "/api/admin/typography", api.Superuser, s.patchTypography, typography, api.NoLimit("超管排版自动保存，乐观版本且写前校验九区域"))
}
func validateWOFF2(data []byte) error {
	var c api.Check
	if !c.Bad(len(data) < 48 || string(data[:4]) != "wOF2", "成品包只接受 WOFF2 字体分片。") {
		c.Bad(uint64(binary.BigEndian.Uint32(data[8:12])) != uint64(len(data)), "WOFF2 文件长度不正确。")
		c.Bad(binary.BigEndian.Uint16(data[12:14]) == 0 || binary.BigEndian.Uint16(data[14:16]) != 0, "WOFF2 文件头不正确。")
		c.Bad(binary.BigEndian.Uint32(data[16:20]) > 128<<20, "字体解压后超过大小上限。")
	}
	return c.Err
}
func sortedKeys[V any](m map[string]V, mapFn func(string) string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, mapFn(k))
	}
	sort.Strings(out)
	return out
}
func objectPaths(faces []Face) []string {
	set := map[string]struct{}{}
	for _, f := range faces {
		for _, sl := range f.Slices {
			set[sl.Path] = struct{}{}
		}
	}
	return sortedKeys(set, func(p string) string { return p })
}
func preparedPaths(data map[string][]byte) []string {
	return sortedKeys(data, func(h string) string { return "fonts/objects/" + strings.ToLower(h) + ".woff2" })
}
func (s *Service) claimBlobPaths(ctx context.Context, token string, leasePaths map[string]struct{}, paths []string, now time.Time) error {
	hashes := map[string]string{}
	for _, p := range paths {
		m := fontObjectPath.FindStringSubmatch(p)
		if len(m) != 2 {
			return errors.New("字体对象路径不正确")
		}
		hashes[p] = m[1]
	}
	err := s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		exp, st := stamp(now.Add(24*time.Hour)), tx.Step(c)
		for p, h := range hashes {
			st.Exec("INSERT INTO font_blob_claims(path,hash,lease_token,expires_at) VALUES(?,?,?,?) ON CONFLICT(path,lease_token) DO UPDATE SET expires_at=excluded.expires_at", p, h, token, exp)
		}
		return st.Err
	})
	if err == nil {
		for p := range hashes {
			leasePaths[p] = struct{}{}
		}
	}
	return err
}
func (s *Service) removeUnreferencedBlobsTx(ctx context.Context, tx *db.Tx, paths []string, now time.Time) error {
	if len(paths) == 0 {
		return nil
	}
	var err error
	readSet := func(query string, args ...any) map[string]bool {
		set := map[string]bool{}
		if err == nil {
			var list []string
			list, err = db.QueryCol[string](ctx, tx, query, args...)
			for _, v := range list {
				set[v] = true
			}
		}
		return set
	}
	refs, claims := readSet("SELECT DISTINCT json_extract(j.value,'$.path') FROM font_faces f,json_each(f.slices) j WHERE json_extract(j.value,'$.path') IS NOT NULL"), readSet("SELECT DISTINCT path FROM font_blob_claims WHERE expires_at>?", stamp(now))
	if err != nil {
		return err
	}
	var root *os.Root
	defer func() {
		if root != nil {
			_ = root.Close()
		}
	}()
	for _, p := range paths {
		if !fontObjectPath.MatchString(p) || refs[p] || claims[p] {
			continue
		}
		if root == nil {
			if root, err = os.OpenRoot(s.mediaDir); err != nil {
				return api.If(os.IsNotExist(err), nil, err)
			}
			for _, dir := range []string{"fonts", "fonts/objects"} {
				if info, err := root.Lstat(dir); os.IsNotExist(err) || (err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0)) {
					return nil
				} else if err != nil {
					return err
				}
			}
		}
		if info, err := root.Lstat(p); os.IsNotExist(err) || (err == nil && (!info.Mode().IsRegular() || info.Size() > MaxSliceBytes)) {
			continue
		} else if err != nil {
			return err
		}
		if err = root.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
func (s *Service) cleanupBlobPaths(ctx context.Context, paths []string, now time.Time) error {
	return s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error { return s.removeUnreferencedBlobsTx(c, tx, paths, now) })
}
func (s *Service) finishBlobLease(ctx context.Context, token string, leasePaths map[string]struct{}, now time.Time) error {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	paths := sortedKeys(leasePaths, func(p string) string { return p })
	return s.d.WriteTx(cctx, func(c context.Context, tx *db.Tx) error {
		if err := db.Exec(c, tx, "DELETE FROM font_blob_claims WHERE lease_token=?", token); err != nil {
			return err
		}
		return s.removeUnreferencedBlobsTx(c, tx, paths, now)
	})
}
func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !slices.ContainsFunc(blockedNetworks, func(p netip.Prefix) bool { return p.Contains(ip) })
}
func allowedGoogleURL(raw, host string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() != host || u.User != nil || (u.Port() != "" && u.Port() != "443") || u.Fragment != "" {
		return nil, api.Invalid("字体下载地址不可用。")
	}
	return u, api.If[error](host != "fonts.googleapis.com" && host != "fonts.gstatic.com", api.Invalid("字体下载来源不允许。"), nil)
}
func fontHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil || (host != "fonts.googleapis.com" && host != "fonts.gstatic.com") || port != "443" {
				return nil, api.ErrOr(err, fmt.Errorf("字体下载来源不允许"))
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				return nil, api.ErrOr(err, fmt.Errorf("字体下载地址没有解析结果"))
			}
			if slices.ContainsFunc(ips, func(ip netip.Addr) bool { return !publicAddress(ip) }) {
				return nil, fmt.Errorf("字体下载地址解析到非公网地址")
			}
			var last error
			for _, ip := range ips {
				if conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port)); err == nil {
					return conn, nil
				} else {
					last = err
				}
			}
			return nil, last
		},
	}
	return &http.Client{Timeout: 30 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return fmt.Errorf("字体下载不接受重定向") }}
}
func fetchGoogle(ctx context.Context, client *http.Client, raw, host string, max int64) ([]byte, error) {
	u, err := allowedGoogleURL(raw, host)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 AppleWebKit/537.36 Chrome/124.0.0.0 Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return nil, api.Invalid("字体下载失败，请检查服务器网络后重试。")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.ContentLength > max {
		return nil, api.Invalid(api.If(resp.StatusCode != 200, fmt.Sprintf("字体下载失败：HTTP %d。", resp.StatusCode), "字体下载文件超过大小上限。"))
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil || len(b) == 0 || int64(len(b)) > max {
		return nil, api.Invalid(api.If(err != nil, "读取字体下载内容失败。", "字体下载文件大小不正确。"))
	}
	return b, nil
}
func declaration(body, name string) string {
	if m := regexp.MustCompile(`(?i)(?:^|;)\s*` + regexp.QuoteMeta(name) + `\s*:\s*([^;]+)`).FindStringSubmatch(body); len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}
func prepareGoogle(ctx context.Context, family string, weights []int, client *http.Client) (preparedFont, error) {
	family = strings.TrimSpace(family)
	out := preparedFont{source: "google", sourceRef: family, data: map[string][]byte{}}
	if !familyPattern.MatchString(family) {
		return out, api.FieldErr("family", "请输入有效的 Google Fonts 家族名称。")
	}
	if len(weights) == 0 {
		weights = []int{400, 700}
	}
	uniq := map[int]bool{}
	for _, w := range weights {
		if !validWeight(w) {
			return out, api.FieldErr("weights", "字重必须为100至900的整百数。")
		}
		uniq[w] = true
	}
	weights = make([]int, 0, len(uniq))
	for w := range uniq {
		weights = append(weights, w)
	}
	sort.Ints(weights)
	axis := make([]string, len(weights))
	for i, w := range weights {
		axis[i] = strconv.Itoa(w)
	}
	if client == nil {
		client = fontHTTPClient()
		defer client.CloseIdleConnections()
	}
	css, err := fetchGoogle(ctx, client, "https://fonts.googleapis.com/css2?"+url.Values{"family": {family + ":wght@" + strings.Join(axis, ";")}, "display": {"swap"}}.Encode(), "fonts.googleapis.com", 2<<20)
	if err != nil {
		return out, err
	}
	out.manifest = Manifest{Version: 1, Family: family, DisplayName: family, License: "Google Fonts 开源字体；添加人已确认允许本站网页嵌入。", LicenseConfirmed: true, Faces: []Face{}}
	faces, total, count := map[string]int{}, 0, 0
	for _, m := range facePattern.FindAllStringSubmatch(string(css), -1) {
		body, src := m[1], declaration(m[1], "src")
		parsed := srcPattern.FindStringSubmatch(src)
		if len(parsed) < 2 || !strings.Contains(src, "woff2") {
			return out, api.Invalid("Google Fonts 返回了不支持的字体格式。")
		}
		style := api.If(declaration(body, "font-style") != "", declaration(body, "font-style"), "normal")
		if w, err := strconv.Atoi(declaration(body, "font-weight")); err == nil && uniq[w] && style == "normal" {
			ur, c := declaration(body, "unicode-range"), api.Check{}
			count++
			if !c.Bad(!validUnicodeRange(ur), "Google Fonts 返回了不正确的 unicode-range。") && !c.Bad(count > MaxSlices, "Google Fonts 分片数量超过上限。") {
				b, err := fetchGoogle(ctx, client, parsed[1], "fonts.gstatic.com", MaxSliceBytes)
				c.Set(err)
				c.Set(validateWOFF2(b))
				total += len(b)
				if !c.Bad(total > MaxPackageBytes, "Google Fonts 字体总大小超过64MB。") && c.Err == nil {
					hash, key := digest(b), fmt.Sprintf("%d/%s", w, style)
					idx, ok := faces[key]
					if !ok {
						idx, faces[key] = len(out.manifest.Faces), len(out.manifest.Faces)
						out.manifest.Faces = append(out.manifest.Faces, Face{Weight: w, Style: style, Slices: []Slice{}})
					}
					f := &out.manifest.Faces[idx]
					f.Slices, f.Bytes, out.data[hash] = append(f.Slices, Slice{Path: "fonts/objects/" + hash + ".woff2", UnicodeRange: ur, SHA256: hash, Bytes: int64(len(b))}), f.Bytes+int64(len(b)), b
				}
			}
			if c.Err != nil {
				return out, c.Err
			}
		}
	}
	return out, api.If[error](len(out.manifest.Faces) != len(weights), api.Invalid("Google Fonts 没有这个字体，或者它没有所选字重。"), nil)
}
func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) || f.Mode()&os.ModeSymlink != 0 {
		return nil, api.Invalid(api.If(f.Mode()&os.ModeSymlink != 0, "成品包不能包含符号链接。", "成品包文件超过大小上限。"))
	}
	r, err := f.Open()
	if err != nil {
		return nil, api.Invalid("成品包文件无法打开。")
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, api.Invalid(api.If(err != nil, "成品包文件校验失败。", "成品包文件超过大小上限。"))
	}
	return data, nil
}
func preparePackage(data []byte) (preparedFont, error) {
	out := preparedFont{data: map[string][]byte{}, source: "package"}
	if len(data) == 0 || len(data) > MaxPackageBytes {
		return out, api.Invalid("成品包大小不正确，最大64MB。")
	}
	arch, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(arch.File) > MaxSlices+2 {
		return out, api.Invalid(api.If(err != nil, "无法打开字体成品包，请上传 ZIP 文件。", "成品包文件数量超过上限。"))
	}
	entries := map[string]*zip.File{}
	var total uint64
	var c api.Check
	for _, f := range arch.File {
		if f.FileInfo().IsDir() {
			continue
		}
		_, dup := entries[f.Name]
		if c.Bad(!cleanEntry(f.Name), "成品包包含不安全的文件路径。") || c.Bad(dup, "成品包包含重复文件名。") || c.Bad(f.Mode()&os.ModeSymlink != 0, "成品包不能包含符号链接。") || c.Bad(f.UncompressedSize64 > uint64(MaxPackageBytes)-total, "成品包解压后超过64MB。") {
			return out, c.Err
		}
		total, entries[f.Name] = total+f.UncompressedSize64, f
	}
	mf, ok := entries["manifest.json"]
	if !ok {
		return out, api.Invalid("成品包缺少 manifest.json。")
	}
	raw, err := readZipFile(mf, 1<<20)
	if err != nil {
		return out, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	c.Bad(dec.Decode(&out.manifest) != nil, "成品包清单格式不正确。")
	c.Bad(dec.Decode(&struct{}{}) != io.EOF, "成品包清单包含额外内容。")
	m := &out.manifest
	m.Family, m.DisplayName = strings.TrimSpace(m.Family), strings.TrimSpace(m.DisplayName)
	if m.DisplayName == "" {
		m.DisplayName = m.Family
	}
	c.Bad(m.Version != 1, "不支持此成品包版本。")
	c.Bad(m.Family == "" || utf8.RuneCountInString(m.Family) > 120, "字体家族名称不正确。")
	c.Bad(utf8.RuneCountInString(m.DisplayName) > 64, "字体显示名称不能超过64字。")
	c.Bad(!m.LicenseConfirmed || strings.TrimSpace(m.License) == "", "成品包必须注明授权并确认允许网页嵌入。")
	c.Bad(len(m.License) > 10000, "授权说明超过大小上限。")
	c.Bad(len(m.Faces) == 0 || len(m.Faces) > 18, "成品包字重数量不正确。")
	if c.Err != nil {
		return out, c.Err
	}
	faces, used, count := map[string]bool{}, map[string]bool{"manifest.json": true}, 0
	for fi := range m.Faces {
		face := &m.Faces[fi]
		key := fmt.Sprintf("%d/%s", face.Weight, face.Style)
		if c.Bad(face.GlyphCount < 0 || face.GlyphCount > 2147483647, "字符数量不正确。") || c.Bad(!validWeight(face.Weight) || (face.Style != "normal" && face.Style != "italic"), "字重或字体样式不正确。") || c.Bad(faces[key], "成品包包含重复字重和样式。") || c.Bad(len(face.Slices) == 0, "字体字重没有分片。") {
			return out, c.Err
		}
		faces[key], face.Bytes = true, 0
		for si := range face.Slices {
			sl := &face.Slices[si]
			count++
			zf, ok := entries[sl.Path]
			if c.Bad(count > MaxSlices, "字体分片数量超过上限。") || c.Bad(!cleanEntry(sl.Path) || !strings.HasSuffix(strings.ToLower(sl.Path), ".woff2"), "字体分片路径不正确。") || c.Bad(used[sl.Path], "同一个分片不能重复引用。") || c.Bad(!validUnicodeRange(sl.UnicodeRange), "分片 unicode-range 不正确。") || c.Bad(!ok, "成品包缺少清单中列出的分片。") {
				return out, c.Err
			}
			used[sl.Path] = true
			b, err := readZipFile(zf, MaxSliceBytes)
			c.Set(err)
			c.Set(validateWOFF2(b))
			hash := digest(b)
			if c.Bad(!strings.EqualFold(sl.SHA256, hash) || sl.Bytes != int64(len(b)), "字体分片的 SHA256 或长度校验失败。") || c.Err != nil {
				return out, c.Err
			}
			face.Bytes, out.data[hash], sl.Path, sl.SHA256 = face.Bytes+int64(len(b)), b, "fonts/objects/"+hash+".woff2", hash
		}
	}
	for name := range entries {
		if !used[name] && name != "LICENSE.txt" {
			return out, api.Invalid("成品包包含清单以外的文件。")
		}
	}
	return out, nil
}
func (s *Service) importFont(ctx *app.Ctx, in ImportIn) (result FontDetail, retErr error) {
	var c api.Check
	c.Set(requireSuperuser(ctx))
	c.Bad(in.FamilyID < 0, "字体编号不正确。")
	c.If(!in.LicenseConfirmed, api.FieldErr("license_confirmed", "请确认字体允许在本站使用。"))
	if in.Source == "google" {
		in.DisplayName = strings.TrimSpace(in.DisplayName)
		c.If(utf8.RuneCountInString(in.DisplayName) > 64, api.FieldErr("display_name", "字体显示名称不能超过64字。"))
	}
	if c.Err != nil {
		return FontDetail{}, c.Err
	}
	var prep preparedFont
	var err error
	switch in.Source {
	case "package":
		var b []byte
		if in.UploadID > 0 {
			b, err = s.assembledUpload(ctx, in.UploadID)
		} else if len(in.PackageBase64) < 900000 {
			b, err = base64.StdEncoding.Strict().DecodeString(in.PackageBase64)
		} else {
			err = api.Invalid("较大的成品包请使用分块上传。")
		}
		if err == nil {
			prep, err = preparePackage(b)
			prep.sourceRef = in.PackageName
		}
	case "google":
		if prep, err = prepareGoogle(ctx.Context, in.Family, in.Weights, s.googleClient); err == nil && in.DisplayName != "" {
			prep.manifest.DisplayName = in.DisplayName
		}
	default:
		err = api.FieldErr("source", "请选择成品包或 Google Fonts。")
	}
	var tok string
	db.Assign(&err, &tok, randomToken)
	if err != nil {
		return FontDetail{}, err
	}
	leasePaths := map[string]struct{}{}
	if err := s.claimBlobPaths(ctx.Context, tok, leasePaths, preparedPaths(prep.data), ctx.Now()); err != nil {
		return FontDetail{}, err
	}
	defer func() { retErr = errors.Join(retErr, s.finishBlobLease(ctx.Context, tok, leasePaths, ctx.Now())) }()
	for hash, data := range prep.data {
		if err := s.writeBlob("fonts/objects/"+hash+".woff2", data); err != nil {
			return FontDetail{}, err
		}
	}
	content, err := json.Marshal(prep.manifest)
	if err != nil {
		return FontDetail{}, err
	}
	cssName := "owfont-" + digest(content)[:24]
	var id int64
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		checkAndConsume := func(fn func() error) error {
			var err error
			if in.UploadID > 0 {
				_, err = readUpload(txCtx, tx, in.UploadID, ctx.Viewer.ID, ctx.Now())
			}
			db.Run(&err, fn)
			if err == nil && in.UploadID > 0 {
				err = db.Exec(txCtx, tx, "UPDATE font_uploads SET state='consumed' WHERE id=? AND owner_id=?", in.UploadID, ctx.Viewer.ID)
			}
			return err
		}
		insertFaces := func(famID int64, checkDup bool) error {
			for _, face := range prep.manifest.Faces {
				if checkDup {
					if n, err := db.Count(txCtx, tx, "SELECT COUNT(*) FROM font_faces WHERE family_id=? AND weight=? AND style=?", famID, face.Weight, face.Style); err != nil || n > 0 {
						return api.ErrOr(err, api.FieldErr("weights", "这个字重已经存在，请先删除原字重。"))
					}
				}
				raw, _ := json.Marshal(face.Slices)
				if err := db.Exec(txCtx, tx, "INSERT INTO font_faces(family_id,weight,style,slices,bytes,glyph_count) VALUES(?,?,?,?,?,?)", famID, face.Weight, face.Style, string(raw), face.Bytes, face.GlyphCount); err != nil {
					return err
				}
			}
			return nil
		}
		if in.FamilyID > 0 {
			var existing string
			if err := api.Found(tx.QueryRowContext(txCtx, "SELECT family FROM font_families WHERE id=?", in.FamilyID).Scan(&existing), "字体不存在"); err != nil || existing != prep.manifest.Family {
				return api.ErrOr(err, api.FieldErr("family_id", "成品包字体家族与当前字体不一致。"))
			}
			id = in.FamilyID
			if err := checkAndConsume(func() error { return insertFaces(id, true) }); err != nil {
				return err
			}
			return api.Audit(txCtx, tx, ctx.Viewer.ID, "font.face_add", "font", id, map[string]any{"faces": len(prep.manifest.Faces)}, ctx.Now())
		}
		if err := tx.QueryRowContext(txCtx, "SELECT id FROM font_families WHERE css_name=?", cssName).Scan(&id); err == nil {
			return checkAndConsume(func() error { return nil })
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		lType, lNote := api.If(in.Source == "google", "open_source", "other"), api.If(in.Source == "google", "Google Fonts 开源字体", prep.manifest.License)
		if err := checkAndConsume(func() (err error) {
			if id, err = db.InsertID(txCtx, tx, "INSERT INTO font_families(family,display_name,css_name,source,source_ref,license,license_type,license_note,license_confirmed,created_by,created_at) VALUES(?,?,?,?,?,?,?,?,1,?,?)", prep.manifest.Family, prep.manifest.DisplayName, cssName, prep.source, prep.sourceRef, prep.manifest.License, lType, lNote, ctx.Viewer.ID, stamp(ctx.Now())); err != nil {
				return err
			}
			return insertFaces(id, false)
		}); err != nil {
			return err
		}
		return api.Audit(txCtx, tx, ctx.Viewer.ID, "font.import", "font", id, map[string]any{"source": prep.source, "family": prep.manifest.Family}, ctx.Now())
	})
	if err != nil {
		return FontDetail{}, err
	}
	return readFont(ctx.Context, s.d.ReadPool(), id)
}
func (s *Service) delete(ctx *app.Ctx, id int64) (Result, error) {
	err := requireSuperuser(ctx)
	var paths []string
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
			detail, err := readFont(c, tx, id)
			if err != nil || !detail.Font.CanDelete {
				return api.ErrOr(err, api.FieldErr("__all__", "字体正在被排版设置使用，不能删除。"))
			}
			faces, err := readFaces(c, tx, id)
			if err == nil {
				paths = objectPaths(faces)
				err = db.Exec(c, tx, "DELETE FROM font_families WHERE id=?", id)
			}
			if err != nil {
				return err
			}
			return api.Audit(c, tx, ctx.Viewer.ID, "font.delete", "font", id, map[string]any{"family": detail.Font.Family}, ctx.Now())
		})
	})
	db.Run(&err, func() error { return s.cleanupBlobPaths(ctx.Context, paths, ctx.Now()) })
	return Result{Result: "deleted"}, err
}
func uploadOut(u upload) UploadOut {
	return UploadOut{ID: u.id, TotalBytes: u.total, ChunkSize: ChunkBytes, ExpiresAt: u.expire}
}
func readUpload(ctx context.Context, q db.DBTX, id, owner int64, now time.Time) (upload, error) {
	var u upload
	var state string
	err := api.Found(q.QueryRowContext(ctx, "SELECT id,token,owner_id,name,total_bytes,expires_at,state FROM font_uploads WHERE id=? AND owner_id=?", id, owner).Scan(&u.id, &u.token, &u.owner, &u.name, &u.total, &u.expire, &state), "上传记录不存在")
	var exp time.Time
	db.Assign(&err, &exp, func() (time.Time, error) { return db.ParseUTC(u.expire) })
	if err == nil && (!now.Before(exp) || state != "open") {
		err = api.Invalid("字体上传已过期或已完成，请重新上传。")
	}
	return u, err
}
func (s *Service) beginUpload(ctx *app.Ctx, in BeginUploadIn) (UploadOut, error) {
	var c api.Check
	c.Set(requireSuperuser(ctx))
	c.If(!in.LicenseConfirmed, api.FieldErr("license_confirmed", "请确认允许本站网页嵌入。"))
	c.Bad(in.TotalBytes < 1 || in.TotalBytes > MaxPackageBytes, "成品包大小不正确，最大64MB。")
	c.Bad(len(in.Name) > 200 || path.Base(in.Name) != in.Name, "成品包文件名不正确。")
	err := c.Err
	var tok string
	db.Assign(&err, &tok, randomToken)
	if err != nil {
		return UploadOut{}, err
	}
	u := upload{token: tok, owner: ctx.Viewer.ID, name: in.Name, total: in.TotalBytes, expire: stamp(ctx.Now().Add(time.Hour))}
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		n, err := db.Count(txCtx, tx, "SELECT COUNT(*) FROM font_uploads WHERE owner_id=? AND state='open' AND expires_at>?", u.owner, stamp(ctx.Now()))
		if err != nil || n >= 3 {
			return api.ErrOr(err, api.Invalid("同时最多上传3份成品包，请等待已打开的上传记录过期。"))
		}
		u.id, err = db.InsertID(txCtx, tx, "INSERT INTO font_uploads(owner_id,token,name,total_bytes,created_at,expires_at) VALUES(?,?,?,?,?,?)", u.owner, u.token, u.name, u.total, stamp(ctx.Now()), u.expire)
		return err
	})
	return uploadOut(u), err
}
func (s *Service) uploadChunk(ctx *app.Ctx, in UploadChunkIn) (UploadOut, error) {
	err := requireSuperuser(ctx)
	var u upload
	db.Assign(&err, &u, func() (upload, error) {
		return readUpload(ctx.Context, s.d.ReadPool(), int64(in.ID), ctx.Viewer.ID, ctx.Now())
	})
	if err != nil {
		return UploadOut{}, err
	}
	var c api.Check
	c.Bad(in.Offset < 0 || in.Offset >= u.total || in.Offset%ChunkBytes != 0, "分块位置不正确。")
	c.Bad(len(in.DataBase64) > base64.StdEncoding.EncodedLen(ChunkBytes), "字体分块超过128KB。")
	data, derr := base64.StdEncoding.Strict().DecodeString(in.DataBase64)
	c.Bad(derr != nil, "字体分块编码不正确。")
	c.Bad(int64(len(data)) != min(int64(ChunkBytes), u.total-in.Offset), "字体分块长度不正确。")
	if c.Err != nil {
		return UploadOut{}, c.Err
	}
	root, err := s.uploadRoot()
	if err != nil {
		return UploadOut{}, err
	}
	defer root.Close()
	err = root.MkdirAll(u.token, 0700)
	rel := fmt.Sprintf("%s/%d.chunk", u.token, in.Offset)
	var tok string
	db.Assign(&err, &tok, randomToken)
	tmp := rel + ".tmp-" + tok
	defer root.Remove(tmp)
	db.Run(&err, func() error { return writeAtomicTemp(root, tmp, 0600, data) })
	if err != nil {
		return UploadOut{}, err
	}
	if err := root.Link(tmp, rel); os.IsExist(err) {
		f, err := root.Open(rel)
		if err != nil {
			return UploadOut{}, err
		}
		defer f.Close()
		prev, err := io.ReadAll(io.LimitReader(f, ChunkBytes+1))
		if err == nil && !bytes.Equal(prev, data) {
			err = api.Invalid("这个位置已有不同的分块，请重新开始上传。")
		}
		return uploadOut(u), err
	} else if err != nil {
		return UploadOut{}, err
	}
	return uploadOut(u), nil
}
func (s *Service) assembledUpload(ctx *app.Ctx, id int64) ([]byte, error) {
	u, err := readUpload(ctx.Context, s.d.ReadPool(), id, ctx.Viewer.ID, ctx.Now())
	if err != nil {
		return nil, err
	}
	root, err := s.uploadRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	buf := bytes.NewBuffer(make([]byte, 0, int(u.total)))
	for off := int64(0); off < u.total; off += ChunkBytes {
		f, err := root.Open(fmt.Sprintf("%s/%d.chunk", u.token, off))
		if err != nil {
			return nil, api.If[error](os.IsNotExist(err), api.Invalid("字体成品包尚未上传完整，请继续上传。"), err)
		}
		data, err := io.ReadAll(io.LimitReader(f, ChunkBytes+1))
		_ = f.Close()
		if err != nil || int64(len(data)) != min(int64(ChunkBytes), u.total-off) {
			return nil, api.ErrOr(err, api.Invalid("字体成品包分块长度不正确，请重新上传。"))
		}
		buf.Write(data)
	}
	return buf.Bytes(), nil
}
func (s *Service) CleanupExpired(ctx context.Context, now time.Time) (int, error) {
	ts := stamp(now)
	err := s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		paths, err := db.QueryCol[string](c, tx, "SELECT DISTINCT path FROM font_blob_claims WHERE expires_at<=?", ts)
		db.Run(&err, func() error { return db.Exec(c, tx, "DELETE FROM font_blob_claims WHERE expires_at<=?", ts) })
		db.Run(&err, func() error { return s.removeUnreferencedBlobsTx(c, tx, paths, now) })
		return err
	})
	var list []upload
	db.Assign(&err, &list, func() ([]upload, error) {
		return db.QueryAll(ctx, s.d.ReadPool(), func(sc db.Scanner) (u upload, err error) { return u, sc.Scan(&u.id, &u.token) }, "SELECT id,token FROM font_uploads WHERE expires_at<=? OR state='consumed'", ts)
	})
	if err != nil {
		return 0, err
	}
	root, err := s.uploadRoot()
	if err != nil {
		return 0, err
	}
	defer root.Close()
	count := 0
	for _, u := range list {
		if len(u.token) == 48 {
			if err := root.RemoveAll(u.token); err != nil {
				return count, err
			}
			if err := s.d.ExecTx(ctx, "DELETE FROM font_uploads WHERE id=? AND (expires_at<=? OR state='consumed')", u.id, ts); err != nil {
				return count, err
			}
			count++
		}
	}
	return count, nil
}
