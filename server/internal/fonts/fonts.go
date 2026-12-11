package fonts

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

const (
	MaxPackageBytes = 64 << 20
	MaxSliceBytes   = 8 << 20
	MaxSlices       = 1024
	ChunkBytes      = 128 << 10
)

type Service struct {
	d            *db.DB
	mediaDir     string
	uploadDir    string
	googleClient *http.Client
}

func NewService(d *db.DB, mediaDir, uploadDir string) *Service {
	return &Service{d: d, mediaDir: mediaDir, uploadDir: uploadDir}
}

type Module struct {
	svc      *Service
	resolver api.ViewerResolver
}

func NewModule(svc *Service) *Module                           { return &Module{svc: svc} }
func (m *Module) SetViewerResolver(resolve api.ViewerResolver) { m.resolver = resolve }

func requireSuperuser(ctx *app.Ctx) error {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return api.Unauthorized("要先登录")
	}
	if !ctx.Viewer.Superuser {
		return api.Forbidden()
	}
	return nil
}

type (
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
	IDIn struct {
		ID api.ID `path:"id"`
	}
	Result struct {
		Result string `json:"result"`
	}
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
	PatchTypographyIn struct {
		BaseVersion int64             `json:"base_version"`
		Changes     TypographyChanges `json:"changes"`
	}
	SaveOut struct {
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
	facePair struct {
		family int64
		weight int
	}
)

var (
	regionOrder     = []string{"body", "h1", "h2", "h3", "h4", "nav", "button", "numeric", "mono"}
	regionLabels    = map[string]string{"body": "正文", "h1": "一级标题", "h2": "二级标题", "h3": "三级标题", "h4": "四级标题", "nav": "导航栏", "button": "按钮", "numeric": "数字与数据", "mono": "游戏 ID 与代码"}
	regionVars      = map[string]string{"body": "body", "h1": "h1", "h2": "h2", "h3": "h3", "h4": "h4", "nav": "nav", "button": "button", "numeric": "numeric", "mono": "code"}
	regionSelectors = map[string]string{"body": "body", "h1": "h1", "h2": "h2", "h3": "h3", "h4": "h4, h5, h6", "nav": ".font-nav", "button": ".font-button, .c-btn", "numeric": ".font-numeric", "mono": ".font-code"}
)

func regionLabel(name string) string { return regionLabels[name] }
func validWeight(w int) bool         { return w >= 100 && w <= 900 && w%100 == 0 }
func stamp(at time.Time) string      { return db.FormatUTC(at.UTC()) }
func decimal(v float64) string       { return strconv.FormatFloat(v, 'f', -1, 64) }
func digest(b []byte) string         { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

func randomToken() (string, error) {
	var b [24]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

func (s *Service) openRoot() (*os.Root, error) {
	if err := os.MkdirAll(s.mediaDir, 0755); err != nil {
		return nil, err
	}
	return os.OpenRoot(s.mediaDir)
}

func writeAtomicTemp(root *os.Root, temp string, perm os.FileMode, data []byte) error {
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (s *Service) writeBlob(relative string, data []byte) error {
	root, err := s.openRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(path.Dir(relative), 0755); err != nil {
		return err
	}
	tok, err := randomToken()
	if err != nil {
		return err
	}
	temp := relative + ".tmp-" + tok
	defer root.Remove(temp)
	if err := writeAtomicTemp(root, temp, 0644, data); err != nil {
		return err
	}
	return root.Rename(temp, relative)
}

func (s *Service) CSSPointer(ctx context.Context) (string, error) {
	var p string
	return p, s.d.ReadPool().QueryRowContext(ctx, `SELECT css_path FROM typography_state WHERE id = 1`).Scan(&p)
}

func effectiveID(r Region, bodyID *int64) *int64 {
	if r.Mode == "custom" {
		return r.FamilyID
	}
	if r.Mode == "inherit" {
		return bodyID
	}
	return nil
}

func bodyCustomID(regions []Region) *int64 {
	for _, r := range regions {
		if r.Region == "body" && r.Mode == "custom" {
			return r.FamilyID
		}
	}
	return nil
}

func usedFacePairs(regions []Region) map[facePair]bool {
	bodyID, used := bodyCustomID(regions), map[facePair]bool{}
	for _, r := range regions {
		if fam := effectiveID(r, bodyID); fam != nil {
			used[facePair{family: *fam, weight: r.Weight}] = true
		}
	}
	return used
}

func readRegions(ctx context.Context, q db.DBTX) ([]Region, error) {
	list, err := db.QueryAll(ctx, q, func(sc db.Scanner) (Region, error) {
		r := Region{AvailableWeights: []int{}}
		err := sc.Scan(&r.Region, &r.Mode, &r.FamilyID, &r.Weight, &r.SizeRem, &r.LineHeight, &r.LetterSpacingEM)
		r.Label = regionLabel(r.Region)
		return r, err
	}, `SELECT region,mode,family_id,weight,size_rem,line_height,letter_spacing_em FROM typography_rules`)
	if err != nil {
		return nil, err
	}
	byName := map[string]Region{}
	for _, r := range list {
		byName[r.Region] = r
	}
	out := []Region{}
	for _, name := range regionOrder {
		if r, ok := byName[name]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func readFonts(ctx context.Context, q db.DBTX) (FontList, error) {
	fonts, err := db.QueryAll(ctx, q, func(sc db.Scanner) (Font, error) {
		f := Font{Weights: []int{}, UsedBy: []string{}}
		return f, sc.Scan(&f.ID, &f.Family, &f.DisplayName, &f.CSSName, &f.Source, &f.License, &f.Status, &f.Error, &f.CreatedAt, &f.SourceRef, &f.LicenseType, &f.LicenseNote, &f.CreatedByName)
	}, `SELECT f.id,f.family,f.display_name,f.css_name,f.source,f.license,f.status,f.error,f.created_at,f.source_ref,f.license_type,f.license_note,COALESCE(u.nickname,'—') FROM font_families f LEFT JOIN users u ON u.id=f.created_by ORDER BY f.display_name,f.id`)
	if err != nil {
		return FontList{}, err
	}
	out := FontList{Fonts: fonts, FacesCSSURL: "/api/admin/fonts/faces.css"}
	idx := map[int64]int{}
	for i, f := range out.Fonts {
		idx[f.ID] = i
	}
	rows, err := q.QueryContext(ctx, `SELECT family_id,weight,style,slices,bytes FROM font_faces WHERE status='ready' ORDER BY family_id,weight,style`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var id, size int64
		var weight int
		var style, raw string
		var slices []Slice
		if err := rows.Scan(&id, &weight, &style, &raw, &size); err != nil {
			_ = rows.Close()
			return out, err
		}
		if err := json.Unmarshal([]byte(raw), &slices); err != nil {
			_ = rows.Close()
			return out, err
		}
		if pos, ok := idx[id]; ok {
			if style == "normal" {
				out.Fonts[pos].Weights = append(out.Fonts[pos].Weights, weight)
			}
			out.Fonts[pos].Bytes += size
			out.Fonts[pos].Slices += len(slices)
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	regions, err := readRegions(ctx, q)
	if err != nil {
		return out, err
	}
	bodyID := bodyCustomID(regions)
	for _, r := range regions {
		if fam := effectiveID(r, bodyID); fam != nil {
			if pos, ok := idx[*fam]; ok {
				out.Fonts[pos].UsedBy = append(out.Fonts[pos].UsedBy, regionLabel(r.Region))
			}
		}
	}
	for i := range out.Fonts {
		if len(out.Fonts[i].Weights) == 0 {
			out.Fonts[i].Status = "unavailable"
		}
		out.Fonts[i].CanDelete = len(out.Fonts[i].UsedBy) == 0
		sort.Ints(out.Fonts[i].Weights)
	}
	return out, nil
}

func readFaces(ctx context.Context, q db.DBTX, id int64) ([]Face, error) {
	return db.QueryAll(ctx, q, func(sc db.Scanner) (Face, error) {
		var f Face
		var raw string
		if err := sc.Scan(&f.ID, &f.Weight, &f.Style, &raw, &f.Bytes, &f.Status, &f.Error, &f.GlyphCount); err != nil {
			return f, err
		}
		return f, json.Unmarshal([]byte(raw), &f.Slices)
	}, `SELECT id,weight,style,slices,bytes,status,error,glyph_count FROM font_faces WHERE family_id=? ORDER BY weight,style`, id)
}

func readFaceByID(ctx context.Context, q db.DBTX, id int64) (int64, Face, error) {
	var family int64
	var f Face
	var raw string
	err := q.QueryRowContext(ctx, `SELECT family_id,id,weight,style,slices,bytes,status,error,glyph_count FROM font_faces WHERE id=?`, id).
		Scan(&family, &f.ID, &f.Weight, &f.Style, &raw, &f.Bytes, &f.Status, &f.Error, &f.GlyphCount)
	if err == sql.ErrNoRows {
		return 0, f, api.NotFound("字体字重不存在")
	}
	if err != nil {
		return 0, f, err
	}
	return family, f, json.Unmarshal([]byte(raw), &f.Slices)
}

func readFont(ctx context.Context, q db.DBTX, id int64) (FontDetail, error) {
	out := FontDetail{Slices: []FaceStats{}, FacesCSSURL: "/api/admin/fonts/faces.css"}
	all, err := readFonts(ctx, q)
	if err != nil {
		return out, err
	}
	found := false
	for _, f := range all.Fonts {
		if f.ID == id {
			out.Font, found = f, true
			break
		}
	}
	if !found {
		return out, api.NotFound("字体不存在")
	}
	faces, err := readFaces(ctx, q, id)
	if err != nil {
		return out, err
	}
	regions, err := readRegions(ctx, q)
	if err != nil {
		return out, err
	}
	used := usedFacePairs(regions)
	for _, f := range faces {
		out.Slices = append(out.Slices, FaceStats{GlyphCount: f.GlyphCount, ID: f.ID, CanDelete: !used[facePair{family: id, weight: f.Weight}], Style: f.Style, Status: f.Status, Error: f.Error, Weight: f.Weight, Files: len(f.Slices), Bytes: f.Bytes})
	}
	return out, nil
}

func readTypography(ctx context.Context, q db.DBTX) (TypographyPage, error) {
	out := TypographyPage{Regions: []Region{}, Fonts: []Font{}, Warnings: []string{}}
	err := q.QueryRowContext(ctx, `SELECT version,css_path,generated_at FROM typography_state WHERE id=1`).Scan(&out.Version, &out.CSSPath, &out.GeneratedAt)
	if err == sql.ErrNoRows {
		return out, api.NotFound("排版设置不存在")
	}
	if err != nil {
		return out, err
	}
	if out.Regions, err = readRegions(ctx, q); err != nil {
		return out, err
	}
	list, err := readFonts(ctx, q)
	if err != nil {
		return out, err
	}
	out.Fonts = list.Fonts
	byID := map[int64]Font{}
	for _, f := range list.Fonts {
		byID[f.ID] = f
	}
	bodyID := bodyCustomID(out.Regions)
	for i := range out.Regions {
		r := &out.Regions[i]
		fam := effectiveID(*r, bodyID)
		if fam == nil {
			r.AvailableWeights = []int{100, 200, 300, 400, 500, 600, 700, 800, 900}
			continue
		}
		f, ok := byID[*fam]
		if !ok {
			out.Warnings = append(out.Warnings, r.Label+"选择的字体不存在。")
			continue
		}
		r.AvailableWeights = append([]int{}, f.Weights...)
		r.Bytes, r.Slices = f.Bytes, f.Slices
	}
	return out, nil
}

func validateRegions(regions []Region, fonts []Font) map[string][]string {
	fields := map[string][]string{}
	prob := func(reg, field, msg string) {
		k := "regions." + reg + "." + field
		fields[k] = append(fields[k], msg)
		fields["regions"] = append(fields["regions"], regionLabel(reg)+"："+msg)
	}
	if len(regions) != len(regionOrder) {
		fields["regions"] = []string{"请提交完整的九个排版区域。"}
		return fields
	}
	byID := map[int64]Font{}
	for _, f := range fonts {
		byID[f.ID] = f
	}
	seen := map[string]bool{}
	for _, r := range regions {
		if regionLabel(r.Region) == "" || seen[r.Region] {
			fields["regions"] = append(fields["regions"], "排版区域不正确或重复。")
			continue
		}
		seen[r.Region] = true
		if r.Mode != "system" && r.Mode != "inherit" && r.Mode != "custom" {
			prob(r.Region, "mode", "请选择有效字体来源。")
		}
		if r.Region == "body" && r.Mode == "inherit" {
			prob(r.Region, "mode", "正文区域不能选「跟随正文」。")
		}
		if !validWeight(r.Weight) {
			prob(r.Region, "weight", "字重必须为100至900的整百数。")
		}
		if r.Mode == "custom" {
			if r.FamilyID == nil {
				prob(r.Region, "family_id", "选择「字体库中的字体」时必须指定字体。")
			} else if f, ok := byID[*r.FamilyID]; !ok || f.Status != "ready" {
				prob(r.Region, "family_id", "字体不存在或未准备好。")
			} else {
				has := false
				for _, w := range f.Weights {
					has = has || w == r.Weight
				}
				if !has {
					prob(r.Region, "weight", "这个字体没有处理完成的该字重，请先处理或换一个字重。")
				}
			}
		}
		for _, c := range []struct {
			f        string
			v        *float64
			min, max float64
		}{{"size_rem", r.SizeRem, -99.999, 99.999}, {"line_height", r.LineHeight, -99.99, 99.99}, {"letter_spacing_em", r.LetterSpacingEM, -99.999, 99.999}} {
			if c.v != nil && (math.IsNaN(*c.v) || math.IsInf(*c.v, 0) || *c.v < c.min || *c.v > c.max) {
				prob(r.Region, c.f, "数值超出允许范围。")
			}
		}
	}
	return fields
}

func normalizeRegions(in []Region) []Region {
	byName := map[string]Region{}
	for _, r := range in {
		r.Label, r.AvailableWeights, r.Slices, r.Bytes = regionLabel(r.Region), []int{}, 0, 0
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

func validSavedSlice(sl Slice) bool {
	return cleanEntry(sl.Path) && strings.HasPrefix(sl.Path, "fonts/") && strings.HasSuffix(sl.Path, ".woff2") && validUnicodeRange(sl.UnicodeRange)
}

func buildCSS(ctx context.Context, q db.DBTX, regions []Region, fonts []Font) (string, error) {
	byID := map[int64]Font{}
	for _, f := range fonts {
		byID[f.ID] = f
	}
	bodyID := bodyCustomID(regions)
	var b strings.Builder
	b.WriteString("/* 由「设置 → 排版设置」生成，请勿手工编辑。 */\n")
	emitted, facesByID := map[string]bool{}, map[int64][]Face{}
	for _, r := range regions {
		fam := effectiveID(r, bodyID)
		if fam == nil {
			continue
		}
		pair := fmt.Sprintf("%d/%d", *fam, r.Weight)
		if emitted[pair] {
			continue
		}
		emitted[pair] = true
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
			if face.Weight != r.Weight || face.Style != "normal" || face.Status != "ready" {
				continue
			}
			for _, sl := range face.Slices {
				if !validSavedSlice(sl) {
					return "", api.Invalid("已保存的字体分片元数据不正确。")
				}
				b.WriteString(fmt.Sprintf("@font-face {\n  font-family: %q;\n  font-weight: %d;\n  font-style: normal;\n  font-display: swap;\n  src: url(%q) format(\"woff2\");\n", font.CSSName, face.Weight, "/media/"+sl.Path))
				if sl.UnicodeRange != "" {
					b.WriteString("  unicode-range: " + sl.UnicodeRange + ";\n")
				}
				b.WriteString("}\n")
			}
		}
	}
	vars, rules := []string{}, []string{}
	for _, r := range regions {
		suf, fb := regionVars[r.Region], "var(--font-fallback)"
		if r.Region == "mono" {
			fb = "var(--font-mono-fallback)"
		}
		fam := fb
		if r.Mode == "inherit" {
			fam = "var(--font-body)"
		} else if r.Mode == "custom" && r.FamilyID != nil {
			fam = fmt.Sprintf("%q, %s", byID[*r.FamilyID].CSSName, fb)
		}
		vars = append(vars, "  --font-"+suf+": "+fam+";")
		if r.Region == "numeric" && r.Mode == "custom" {
			vars = append(vars, "  --font-figure: "+fam+";")
		}
		decls := []string{}
		if r.Region == "body" || r.Region == "h1" || r.Region == "h2" || r.Region == "h3" || r.Region == "h4" {
			vars = append(vars, fmt.Sprintf("  --font-%s-weight: %d;", suf, r.Weight))
			if r.SizeRem != nil {
				vars = append(vars, "  --font-"+suf+"-size: "+decimal(*r.SizeRem)+"rem;")
			}
		} else {
			if r.Mode == "custom" {
				decls = append(decls, fmt.Sprintf("  font-weight: %d;", r.Weight))
			}
			if r.SizeRem != nil {
				decls = append(decls, "  font-size: "+decimal(*r.SizeRem)+"rem;")
			}
		}
		if r.LineHeight != nil {
			decls = append(decls, "  line-height: "+decimal(*r.LineHeight)+";")
		}
		if r.LetterSpacingEM != nil {
			decls = append(decls, "  letter-spacing: "+decimal(*r.LetterSpacingEM)+"em;")
		}
		if len(decls) > 0 {
			rules = append(rules, regionSelectors[r.Region]+" {\n"+strings.Join(decls, "\n")+"\n}")
		}
	}
	b.WriteString(":root {\n" + strings.Join(vars, "\n") + "\n}\n")
	for _, rule := range rules {
		b.WriteString(rule + "\n")
	}
	return b.String(), nil
}

func (s *Service) patchTypography(ctx *app.Ctx, in PatchTypographyIn) (SaveOut, error) {
	out := SaveOut{Saved: []string{}, Fields: map[string][]string{}, SavedAt: stamp(ctx.Now())}
	if err := requireSuperuser(ctx); err != nil {
		return out, err
	}
	cur, err := readTypography(ctx.Context, s.d.ReadPool())
	if err != nil {
		return out, err
	}
	out.Version = cur.Version
	if in.BaseVersion != cur.Version {
		return out, api.Stale(map[string]any{"version": cur.Version, "values": TypographyValues{Regions: cur.Regions}})
	}
	if in.Changes.Regions == nil {
		return out, nil
	}
	if fields := validateRegions(*in.Changes.Regions, cur.Fonts); len(fields) > 0 {
		return out, api.InvalidFields(fields)
	}
	regions := normalizeRegions(*in.Changes.Regions)
	css, err := buildCSS(ctx.Context, s.d.ReadPool(), regions, cur.Fonts)
	if err != nil {
		return out, err
	}
	rel := "fonts/css/fonts." + digest([]byte(css))[:20] + ".css"
	if err := s.writeBlob(rel, []byte(css)); err != nil {
		return out, err
	}
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		latest, err := readTypography(txCtx, tx)
		if err != nil {
			return err
		}
		if latest.Version != in.BaseVersion {
			return api.Stale(map[string]any{"version": latest.Version, "values": TypographyValues{Regions: latest.Regions}})
		}
		if problems := validateRegions(regions, latest.Fonts); len(problems) > 0 {
			return api.InvalidFields(problems)
		}
		st := tx.Step(txCtx)
		for _, r := range regions {
			st.Exec(`UPDATE typography_rules SET mode=?,family_id=?,weight=?,size_rem=?,line_height=?,letter_spacing_em=? WHERE region=?`, r.Mode, r.FamilyID, r.Weight, r.SizeRem, r.LineHeight, r.LetterSpacingEM, r.Region)
		}
		st.Exec(`UPDATE typography_state SET version=version+1,css_path=?,generated_at=? WHERE id=1`, "/media/"+rel, stamp(ctx.Now()))
		out.Version, out.Saved, out.Values = latest.Version+1, []string{"regions"}, &TypographyValues{Regions: regions}
		st.Do(func() error {
			return audit.Record(txCtx, tx, ctx.Viewer.ID, "typography.update", "typography", 1, map[string]any{"version": out.Version, "css_path": "/media/" + rel}, ctx.Now())
		})
		return st.Err
	})
	return out, err
}

func (s *Service) preview(ctx *app.Ctx, in PreviewIn) (PreviewOut, error) {
	if err := requireSuperuser(ctx); err != nil {
		return PreviewOut{}, err
	}
	fonts, err := readFonts(ctx.Context, s.d.ReadPool())
	if err != nil {
		return PreviewOut{}, err
	}
	if fields := validateRegions(in.Regions, fonts.Fonts); len(fields) > 0 {
		return PreviewOut{}, api.InvalidFields(fields)
	}
	css, err := buildCSS(ctx.Context, s.d.ReadPool(), normalizeRegions(in.Regions), fonts.Fonts)
	if err != nil {
		return PreviewOut{}, err
	}
	css = strings.ReplaceAll(css, ":root {", "#typography-preview {")
	for _, reg := range regionOrder {
		sel := regionSelectors[reg]
		css = strings.ReplaceAll(css, sel+" {", "#typography-preview "+strings.ReplaceAll(sel, ", ", ", #typography-preview ")+" {")
	}
	pSel := map[string]string{"body": ".p-body", "h1": ".p-h1", "h2": ".p-h2", "h3": ".p-h3", "h4": ".p-h4", "nav": ".p-nav", "button": ".p-button", "numeric": ".p-numeric", "mono": ".p-code"}
	for _, reg := range regionOrder {
		decls := "font-family: var(--font-" + regionVars[reg] + ");"
		for _, st := range in.Regions {
			if st.Region == reg {
				decls += fmt.Sprintf(" font-weight: %d;", st.Weight)
				if st.SizeRem != nil {
					decls += " font-size: " + decimal(*st.SizeRem) + "rem;"
				}
				if st.LineHeight != nil {
					decls += " line-height: " + decimal(*st.LineHeight) + ";"
				}
				if st.LetterSpacingEM != nil {
					decls += " letter-spacing: " + decimal(*st.LetterSpacingEM) + "em;"
				}
			}
		}
		css += "#typography-preview " + pSel[reg] + " { " + decls + " }\n"
	}
	rel := "fonts/css/preview." + digest([]byte(css))[:20] + ".css"
	if err := s.writeBlob(rel, []byte(css)); err != nil {
		return PreviewOut{}, err
	}
	return PreviewOut{CSSPath: "/media/" + rel}, nil
}

func (s *Service) deleteFace(ctx *app.Ctx, id int64) (FontDetail, error) {
	if err := requireSuperuser(ctx); err != nil {
		return FontDetail{}, err
	}
	var family int64
	var paths []string
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var face Face
		var err error
		if family, face, err = readFaceByID(txCtx, tx, id); err != nil {
			return err
		}
		regions, err := readRegions(txCtx, tx)
		if err != nil {
			return err
		}
		if usedFacePairs(regions)[facePair{family: family, weight: face.Weight}] {
			return api.Invalid("这个字重正在被排版设置使用，请先在排版设置里换成其他字重。")
		}
		paths = objectPaths([]Face{face})
		if _, err = tx.ExecContext(txCtx, `DELETE FROM font_faces WHERE id=?`, id); err != nil {
			return err
		}
		return audit.Record(txCtx, tx, ctx.Viewer.ID, "font.face_delete", "font", family, map[string]any{"face_id": id}, ctx.Now())
	}); err != nil {
		return FontDetail{}, err
	}
	if err := s.cleanupBlobPaths(ctx.Context, paths, ctx.Now()); err != nil {
		return FontDetail{}, err
	}
	return readFont(ctx.Context, s.d.ReadPool(), family)
}

func (s *Service) downloadFace(ctx *app.Ctx, id int64) (DownloadOut, error) {
	if err := requireSuperuser(ctx); err != nil {
		return DownloadOut{}, err
	}
	family, face, err := readFaceByID(ctx.Context, s.d.ReadPool(), id)
	if err != nil {
		return DownloadOut{}, err
	}
	detail, err := readFont(ctx.Context, s.d.ReadPool(), family)
	if err != nil {
		return DownloadOut{}, err
	}
	if face.Status != "ready" {
		return DownloadOut{}, api.Invalid("这个字重尚未处理完成。")
	}
	root, err := s.openRoot()
	if err != nil {
		return DownloadOut{}, err
	}
	defer root.Close()
	var buf bytes.Buffer
	arch := zip.NewWriter(&buf)
	defer arch.Close()
	var total int64
	seen := map[string]bool{}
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
		if err != nil || len(data) > MaxSliceBytes {
			return DownloadOut{}, api.Invalid("字体分片无法读取。")
		}
		hash := digest(data)
		if hash != sl.SHA256 {
			return DownloadOut{}, api.Invalid("字体分片校验失败。")
		}
		name := "slices/" + hash + ".woff2"
		face.Slices[idx].Path = name
		if seen[name] {
			continue
		}
		seen[name] = true
		if total += int64(len(data)); total > MaxPackageBytes {
			return DownloadOut{}, api.Invalid("字重成品包超过64MB。")
		}
		w, err := arch.Create(name)
		if err != nil {
			return DownloadOut{}, err
		}
		if _, err = w.Write(data); err != nil {
			return DownloadOut{}, err
		}
	}
	w, err := arch.Create("manifest.json")
	if err != nil {
		return DownloadOut{}, err
	}
	if err = json.NewEncoder(w).Encode(Manifest{Version: 1, Family: detail.Font.Family, DisplayName: detail.Font.DisplayName, License: detail.Font.License, LicenseConfirmed: true, Faces: []Face{face}}); err != nil {
		return DownloadOut{}, err
	}
	if err = arch.Close(); err != nil {
		return DownloadOut{}, err
	}
	return DownloadOut{Filename: fmt.Sprintf("font-%d-%d-%s.zip", family, face.Weight, face.Style), DataBase64: base64.StdEncoding.EncodeToString(buf.Bytes())}, nil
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
			if face.Status != "ready" {
				continue
			}
			for _, sl := range face.Slices {
				if !validSavedSlice(sl) {
					return "", api.Invalid("字体分片元数据不正确。")
				}
				b.WriteString(fmt.Sprintf("@font-face{font-family:%q;font-weight:%d;font-style:%s;font-display:swap;src:url(%q) format(\"woff2\");", font.CSSName, face.Weight, face.Style, "/media/"+sl.Path))
				if sl.UnicodeRange != "" {
					b.WriteString("unicode-range:" + sl.UnicodeRange + ";")
				}
				b.WriteString("}\n")
			}
			b.WriteString(fmt.Sprintf(".font-preview-%d-%d-%s{font-family:%q;font-weight:%d;font-style:%s}\n", font.ID, face.Weight, face.Style, font.CSSName, face.Weight, face.Style))
		}
		b.WriteString(fmt.Sprintf(".font-preview-%d{font-family:%q}\n", font.ID, font.CSSName))
	}
	return b.String(), nil
}

func (m *Module) facesCSS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var viewer *app.Viewer
	if m.resolver != nil {
		viewer = m.resolver(r)
	}
	if viewer == nil || viewer.Disabled || viewer.ID <= 0 {
		http.Error(w, "要先登录", http.StatusUnauthorized)
		return
	}
	if !viewer.Superuser {
		http.Error(w, "没有权限", http.StatusForbidden)
		return
	}
	css, err := m.svc.libraryCSS(r.Context())
	if err != nil {
		http.Error(w, "暂时无法加载字体预览。", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write([]byte(css))
}

func (m *Module) Routes(r *api.Registry) {
	api.Raw(r, http.MethodGet, "/api/admin/fonts/faces.css", nil, m.facesCSS)
	library := api.Nav("settings", "fonts")
	typography := api.Nav("settings", "typography")
	api.Get(r, "/api/admin/fonts", api.Superuser, func(ctx *app.Ctx, _ struct{}) (FontList, error) {
		if err := requireSuperuser(ctx); err != nil {
			return FontList{}, err
		}
		return readFonts(ctx.Context, m.svc.d.ReadPool())
	}, library)
	api.Get(r, "/api/admin/fonts/{id}", api.Superuser, func(ctx *app.Ctx, in IDIn) (FontDetail, error) {
		if err := requireSuperuser(ctx); err != nil {
			return FontDetail{}, err
		}
		return readFont(ctx.Context, m.svc.d.ReadPool(), int64(in.ID))
	}, library)
	api.Post(r, "/api/admin/fonts", api.Superuser, m.svc.importFont, library, api.NoLimit("超级管理员显式导入已授权字体，总大小有上限"))
	api.Delete(r, "/api/admin/fonts/{id}", api.Superuser, func(ctx *app.Ctx, in IDIn) (Result, error) {
		return m.svc.delete(ctx, int64(in.ID))
	}, library, api.NoLimit("超管删除未被引用的字体，事务内再次查引用"))
	api.Post(r, "/api/admin/fonts/uploads", api.Superuser, m.svc.beginUpload, library, api.NoLimit("超管成品包上传会话，总64MB、最多3个未完成"))
	api.Post(r, "/api/admin/fonts/uploads/{id}/chunks", api.Superuser, m.svc.uploadChunk, library, api.NoLimit("超管上传128KB定长分块，所有者绑定"))
	api.Get(r, "/api/admin/fonts/weights/{id}/download", api.Superuser, func(ctx *app.Ctx, in IDIn) (DownloadOut, error) {
		return m.svc.downloadFace(ctx, int64(in.ID))
	}, library)
	api.Delete(r, "/api/admin/fonts/weights/{id}", api.Superuser, func(ctx *app.Ctx, in IDIn) (FontDetail, error) {
		return m.svc.deleteFace(ctx, int64(in.ID))
	}, library, api.NoLimit("超管删除未引用字重，事务内复查"))
	api.Get(r, "/api/admin/typography", api.Superuser, func(ctx *app.Ctx, _ struct{}) (TypographyPage, error) {
		if err := requireSuperuser(ctx); err != nil {
			return TypographyPage{}, err
		}
		return readTypography(ctx.Context, m.svc.d.ReadPool())
	}, typography)
	api.Post(r, "/api/admin/typography/preview", api.Superuser, m.svc.preview, typography, api.NoLimit("超管排版草稿只生成作用域CSS预览，不写设置"))
	api.Patch(r, "/api/admin/typography", api.Superuser, m.svc.patchTypography, typography, api.NoLimit("超管排版自动保存，乐观版本且写前校验九区域"))
}
