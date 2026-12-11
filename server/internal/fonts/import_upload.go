package fonts

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type (
	Manifest struct {
		Version          int    `json:"version"`
		Family           string `json:"family"`
		DisplayName      string `json:"display_name"`
		License          string `json:"license"`
		LicenseConfirmed bool   `json:"license_confirmed"`
		Faces            []Face `json:"faces"`
	}
	preparedFont struct {
		manifest          Manifest
		data              map[string][]byte
		source, sourceRef string
	}
	blobLease struct {
		token string
		paths map[string]struct{}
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
	upload struct {
		id, owner, total    int64
		token, name, expire string
	}
)

var (
	fontObjectPath  = regexp.MustCompile(`^fonts/objects/([0-9a-f]{64})\.woff2$`)
	unicodeRanges   = regexp.MustCompile(`(?i)^U\+[0-9A-F?]{1,6}(?:-[0-9A-F]{1,6})?(?:\s*,\s*U\+[0-9A-F?]{1,6}(?:-[0-9A-F]{1,6})?)*$`)
	familyPattern   = regexp.MustCompile(`^[\pL\pN _-]{1,120}$`)
	facePattern     = regexp.MustCompile(`(?s)@font-face\s*\{([^}]+)\}`)
	srcPattern      = regexp.MustCompile(`url\(\s*['"]?([^'"\s)]+)['"]?\s*\)`)
	blockedNetworks = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("224.0.0.0/4"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("::/128"),
		netip.MustParsePrefix("::1/128"), netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("fe80::/10"),
		netip.MustParsePrefix("ff00::/8"), netip.MustParsePrefix("2001:db8::/32"),
	}
)

func validUnicodeRange(v string) bool {
	return v == "" || (len(v) <= 65536 && unicodeRanges.MatchString(v))
}

func cleanEntry(name string) bool {
	return name != "" && !strings.HasPrefix(name, "/") && !strings.Contains(name, `\`) && path.Clean(name) == name && !strings.Contains(name, ":") && name != ".." && !strings.HasPrefix(name, "../")
}

func validateWOFF2(data []byte) error {
	if len(data) < 48 || string(data[:4]) != "wOF2" {
		return api.Invalid("成品包只接受 WOFF2 字体分片。")
	}
	if uint64(binary.BigEndian.Uint32(data[8:12])) != uint64(len(data)) {
		return api.Invalid("WOFF2 文件长度不正确。")
	}
	if binary.BigEndian.Uint16(data[12:14]) == 0 || binary.BigEndian.Uint16(data[14:16]) != 0 {
		return api.Invalid("WOFF2 文件头不正确。")
	}
	if binary.BigEndian.Uint32(data[16:20]) > 128<<20 {
		return api.Invalid("字体解压后超过大小上限。")
	}
	return nil
}

func objectPaths(faces []Face) []string {
	set := map[string]struct{}{}
	for _, f := range faces {
		for _, sl := range f.Slices {
			set[sl.Path] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func preparedPaths(data map[string][]byte) []string {
	out := make([]string, 0, len(data))
	for h := range data {
		out = append(out, "fonts/objects/"+strings.ToLower(h)+".woff2")
	}
	sort.Strings(out)
	return out
}

func (s *Service) claimBlobPaths(ctx context.Context, lease *blobLease, paths []string, now time.Time) error {
	hashes := map[string]string{}
	for _, p := range paths {
		m := fontObjectPath.FindStringSubmatch(p)
		if len(m) != 2 {
			return errors.New("字体对象路径不正确")
		}
		hashes[p] = m[1]
	}
	if err := s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		exp := stamp(now.Add(24 * time.Hour))
		for p, h := range hashes {
			if _, err := tx.ExecContext(c, `INSERT INTO font_blob_claims(path,hash,lease_token,expires_at) VALUES(?,?,?,?) ON CONFLICT(path,lease_token) DO UPDATE SET expires_at=excluded.expires_at`, p, h, lease.token, exp); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for p := range hashes {
		lease.paths[p] = struct{}{}
	}
	return nil
}

func (s *Service) removeUnreferencedBlobsTx(ctx context.Context, tx *db.Tx, paths []string, now time.Time) error {
	if len(paths) == 0 {
		return nil
	}
	readSet := func(query string, args ...any) (map[string]bool, error) {
		list, err := db.QueryAll(ctx, tx, func(sc db.Scanner) (string, error) {
			var v string
			return v, sc.Scan(&v)
		}, query, args...)
		set := map[string]bool{}
		for _, v := range list {
			set[v] = true
		}
		return set, err
	}
	refs, err := readSet(`SELECT DISTINCT json_extract(j.value,'$.path') FROM font_faces f,json_each(f.slices) j WHERE json_extract(j.value,'$.path') IS NOT NULL`)
	if err != nil {
		return err
	}
	claims, err := readSet(`SELECT DISTINCT path FROM font_blob_claims WHERE expires_at>?`, stamp(now))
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
			root, err = os.OpenRoot(s.mediaDir)
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			for _, dir := range []string{"fonts", "fonts/objects"} {
				info, err := root.Lstat(dir)
				if os.IsNotExist(err) {
					return nil
				}
				if err != nil {
					return err
				}
				if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
					return nil
				}
			}
		}
		info, err := root.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > MaxSliceBytes {
			continue
		}
		if err := root.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (s *Service) cleanupBlobPaths(ctx context.Context, paths []string, now time.Time) error {
	return s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error { return s.removeUnreferencedBlobsTx(c, tx, paths, now) })
}

func (s *Service) finishBlobLease(ctx context.Context, lease *blobLease, now time.Time) error {
	if lease == nil {
		return nil
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	paths := make([]string, 0, len(lease.paths))
	for p := range lease.paths {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return s.d.WriteTx(cctx, func(c context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(c, `DELETE FROM font_blob_claims WHERE lease_token=?`, lease.token); err != nil {
			return err
		}
		return s.removeUnreferencedBlobsTx(c, tx, paths, now)
	})
}

func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range blockedNetworks {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

func allowedGoogleURL(raw, host string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() != host || u.User != nil || (u.Port() != "" && u.Port() != "443") || u.Fragment != "" {
		return nil, api.Invalid("字体下载地址不可用。")
	}
	if host != "fonts.googleapis.com" && host != "fonts.gstatic.com" {
		return nil, api.Invalid("字体下载来源不允许。")
	}
	return u, nil
}

func fontHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			if (host != "fonts.googleapis.com" && host != "fonts.gstatic.com") || port != "443" {
				return nil, fmt.Errorf("字体下载来源不允许")
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				if err == nil {
					err = fmt.Errorf("字体下载地址没有解析结果")
				}
				return nil, err
			}
			for _, ip := range ips {
				if !publicAddress(ip) {
					return nil, fmt.Errorf("字体下载地址解析到非公网地址")
				}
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
	if resp.StatusCode != 200 {
		return nil, api.Invalid(fmt.Sprintf("字体下载失败：HTTP %d。", resp.StatusCode))
	}
	if resp.ContentLength > max {
		return nil, api.Invalid("字体下载文件超过大小上限。")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, api.Invalid("读取字体下载内容失败。")
	}
	if len(b) == 0 || int64(len(b)) > max {
		return nil, api.Invalid("字体下载文件大小不正确。")
	}
	return b, nil
}

func declaration(body, name string) string {
	m := regexp.MustCompile(`(?i)(?:^|;)\s*` + regexp.QuoteMeta(name) + `\s*:\s*([^;]+)`).FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func prepareGoogle(ctx context.Context, family string, weights []int, client *http.Client) (preparedFont, error) {
	family = strings.TrimSpace(family)
	out := preparedFont{source: "google", sourceRef: family, data: map[string][]byte{}}
	if !familyPattern.MatchString(family) {
		return out, api.InvalidFields(map[string][]string{"family": {"请输入有效的 Google Fonts 家族名称。"}})
	}
	if len(weights) == 0 {
		weights = []int{400, 700}
	}
	uniq := map[int]bool{}
	for _, w := range weights {
		if !validWeight(w) {
			return out, api.InvalidFields(map[string][]string{"weights": {"字重必须为100至900的整百数。"}})
		}
		uniq[w] = true
	}
	weights = weights[:0]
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
	q := url.Values{"family": {family + ":wght@" + strings.Join(axis, ";")}, "display": {"swap"}}
	css, err := fetchGoogle(ctx, client, "https://fonts.googleapis.com/css2?"+q.Encode(), "fonts.googleapis.com", 2<<20)
	if err != nil {
		return out, err
	}
	out.manifest = Manifest{Version: 1, Family: family, DisplayName: family, License: "Google Fonts 开源字体；添加人已确认允许本站网页嵌入。", LicenseConfirmed: true, Faces: []Face{}}
	faces, total, count := map[string]int{}, 0, 0
	for _, m := range facePattern.FindAllStringSubmatch(string(css), -1) {
		body := m[1]
		src := declaration(body, "src")
		parsed := srcPattern.FindStringSubmatch(src)
		if len(parsed) < 2 || !strings.Contains(src, "woff2") {
			return out, api.Invalid("Google Fonts 返回了不支持的字体格式。")
		}
		style := declaration(body, "font-style")
		if style == "" {
			style = "normal"
		}
		w, err := strconv.Atoi(declaration(body, "font-weight"))
		if err != nil || !uniq[w] || style != "normal" {
			continue
		}
		ur := declaration(body, "unicode-range")
		if !validUnicodeRange(ur) {
			return out, api.Invalid("Google Fonts 返回了不正确的 unicode-range。")
		}
		if count++; count > MaxSlices {
			return out, api.Invalid("Google Fonts 分片数量超过上限。")
		}
		b, err := fetchGoogle(ctx, client, parsed[1], "fonts.gstatic.com", MaxSliceBytes)
		if err != nil {
			return out, err
		}
		if err := validateWOFF2(b); err != nil {
			return out, err
		}
		if total += len(b); total > MaxPackageBytes {
			return out, api.Invalid("Google Fonts 字体总大小超过64MB。")
		}
		hash, key := digest(b), fmt.Sprintf("%d/%s", w, style)
		idx, ok := faces[key]
		if !ok {
			idx = len(out.manifest.Faces)
			faces[key] = idx
			out.manifest.Faces = append(out.manifest.Faces, Face{Weight: w, Style: style, Slices: []Slice{}})
		}
		f := &out.manifest.Faces[idx]
		f.Slices = append(f.Slices, Slice{Path: "fonts/objects/" + hash + ".woff2", UnicodeRange: ur, SHA256: hash, Bytes: int64(len(b))})
		f.Bytes += int64(len(b))
		out.data[hash] = b
	}
	if len(out.manifest.Faces) != len(weights) {
		return out, api.Invalid("Google Fonts 没有这个字体，或者它没有所选字重。")
	}
	return out, nil
}

func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, api.Invalid("成品包文件超过大小上限。")
	}
	if f.Mode()&os.ModeSymlink != 0 {
		return nil, api.Invalid("成品包不能包含符号链接。")
	}
	r, err := f.Open()
	if err != nil {
		return nil, api.Invalid("成品包文件无法打开。")
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, api.Invalid("成品包文件校验失败。")
	}
	if int64(len(data)) > limit {
		return nil, api.Invalid("成品包文件超过大小上限。")
	}
	return data, nil
}

func preparePackage(data []byte) (preparedFont, error) {
	out := preparedFont{data: map[string][]byte{}, source: "package"}
	if len(data) == 0 || len(data) > MaxPackageBytes {
		return out, api.Invalid("成品包大小不正确，最大64MB。")
	}
	arch, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return out, api.Invalid("无法打开字体成品包，请上传 ZIP 文件。")
	}
	if len(arch.File) > MaxSlices+2 {
		return out, api.Invalid("成品包文件数量超过上限。")
	}
	entries := map[string]*zip.File{}
	var total uint64
	for _, f := range arch.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !cleanEntry(f.Name) {
			return out, api.Invalid("成品包包含不安全的文件路径。")
		}
		if _, ok := entries[f.Name]; ok {
			return out, api.Invalid("成品包包含重复文件名。")
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return out, api.Invalid("成品包不能包含符号链接。")
		}
		if f.UncompressedSize64 > uint64(MaxPackageBytes)-total {
			return out, api.Invalid("成品包解压后超过64MB。")
		}
		total += f.UncompressedSize64
		entries[f.Name] = f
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
	if err := dec.Decode(&out.manifest); err != nil {
		return out, api.Invalid("成品包清单格式不正确。")
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return out, api.Invalid("成品包清单包含额外内容。")
	}
	m := &out.manifest
	m.Family, m.DisplayName = strings.TrimSpace(m.Family), strings.TrimSpace(m.DisplayName)
	if m.Version != 1 {
		return out, api.Invalid("不支持此成品包版本。")
	}
	if m.Family == "" || utf8.RuneCountInString(m.Family) > 120 {
		return out, api.Invalid("字体家族名称不正确。")
	}
	if m.DisplayName == "" {
		m.DisplayName = m.Family
	}
	if utf8.RuneCountInString(m.DisplayName) > 64 {
		return out, api.Invalid("字体显示名称不能超过64字。")
	}
	if !m.LicenseConfirmed || strings.TrimSpace(m.License) == "" {
		return out, api.Invalid("成品包必须注明授权并确认允许网页嵌入。")
	}
	if len(m.License) > 10000 {
		return out, api.Invalid("授权说明超过大小上限。")
	}
	if len(m.Faces) == 0 || len(m.Faces) > 18 {
		return out, api.Invalid("成品包字重数量不正确。")
	}
	faces, used, count := map[string]bool{}, map[string]bool{"manifest.json": true}, 0
	for fi := range m.Faces {
		face := &m.Faces[fi]
		if face.GlyphCount < 0 || face.GlyphCount > 2147483647 {
			return out, api.Invalid("字符数量不正确。")
		}
		if !validWeight(face.Weight) || (face.Style != "normal" && face.Style != "italic") {
			return out, api.Invalid("字重或字体样式不正确。")
		}
		key := fmt.Sprintf("%d/%s", face.Weight, face.Style)
		if faces[key] {
			return out, api.Invalid("成品包包含重复字重和样式。")
		}
		faces[key] = true
		if len(face.Slices) == 0 {
			return out, api.Invalid("字体字重没有分片。")
		}
		face.Bytes = 0
		for si := range face.Slices {
			sl := &face.Slices[si]
			if count++; count > MaxSlices {
				return out, api.Invalid("字体分片数量超过上限。")
			}
			if !cleanEntry(sl.Path) || !strings.HasSuffix(strings.ToLower(sl.Path), ".woff2") {
				return out, api.Invalid("字体分片路径不正确。")
			}
			if used[sl.Path] {
				return out, api.Invalid("同一个分片不能重复引用。")
			}
			used[sl.Path] = true
			if !validUnicodeRange(sl.UnicodeRange) {
				return out, api.Invalid("分片 unicode-range 不正确。")
			}
			zf, ok := entries[sl.Path]
			if !ok {
				return out, api.Invalid("成品包缺少清单中列出的分片。")
			}
			b, err := readZipFile(zf, MaxSliceBytes)
			if err != nil {
				return out, err
			}
			if err := validateWOFF2(b); err != nil {
				return out, err
			}
			hash := digest(b)
			if !strings.EqualFold(sl.SHA256, hash) || sl.Bytes != int64(len(b)) {
				return out, api.Invalid("字体分片的 SHA256 或长度校验失败。")
			}
			face.Bytes += int64(len(b))
			out.data[hash] = b
			sl.Path, sl.SHA256 = "fonts/objects/"+hash+".woff2", hash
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
	if err := requireSuperuser(ctx); err != nil {
		return FontDetail{}, err
	}
	if in.FamilyID < 0 {
		return FontDetail{}, api.Invalid("字体编号不正确。")
	}
	if !in.LicenseConfirmed {
		return FontDetail{}, api.InvalidFields(map[string][]string{"license_confirmed": {"请确认字体允许在本站使用。"}})
	}
	if in.Source == "google" {
		in.DisplayName = strings.TrimSpace(in.DisplayName)
		if utf8.RuneCountInString(in.DisplayName) > 64 {
			return FontDetail{}, api.InvalidFields(map[string][]string{"display_name": {"字体显示名称不能超过64字。"}})
		}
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
		if err != nil {
			return FontDetail{}, err
		}
		prep, err = preparePackage(b)
		prep.sourceRef = in.PackageName
	case "google":
		prep, err = prepareGoogle(ctx.Context, in.Family, in.Weights, s.googleClient)
		if err == nil && in.DisplayName != "" {
			prep.manifest.DisplayName = in.DisplayName
		}
	default:
		return FontDetail{}, api.InvalidFields(map[string][]string{"source": {"请选择成品包或 Google Fonts。"}})
	}
	if err != nil {
		return FontDetail{}, err
	}
	tok, err := randomToken()
	if err != nil {
		return FontDetail{}, err
	}
	lease := &blobLease{token: tok, paths: map[string]struct{}{}}
	if err := s.claimBlobPaths(ctx.Context, lease, preparedPaths(prep.data), ctx.Now()); err != nil {
		return FontDetail{}, err
	}
	defer func() {
		if err := s.finishBlobLease(ctx.Context, lease, ctx.Now()); err != nil {
			retErr = errors.Join(retErr, err)
		}
	}()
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
		checkUpload := func() error {
			if in.UploadID <= 0 {
				return nil
			}
			_, err := readUpload(txCtx, tx, in.UploadID, ctx.Viewer.ID, ctx.Now())
			return err
		}
		consumeUpload := func() error {
			if in.UploadID <= 0 {
				return nil
			}
			_, err := tx.ExecContext(txCtx, `UPDATE font_uploads SET state='consumed' WHERE id=? AND owner_id=?`, in.UploadID, ctx.Viewer.ID)
			return err
		}
		insertFaces := func(famID int64, checkDup bool) error {
			for _, face := range prep.manifest.Faces {
				if checkDup {
					if n, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM font_faces WHERE family_id=? AND weight=? AND style=?`, famID, face.Weight, face.Style); err != nil {
						return err
					} else if n > 0 {
						return api.InvalidFields(map[string][]string{"weights": {"这个字重已经存在，请先删除原字重。"}})
					}
				}
				raw, err := json.Marshal(face.Slices)
				if err != nil {
					return err
				}
				if _, err := tx.ExecContext(txCtx, `INSERT INTO font_faces(family_id,weight,style,slices,bytes,glyph_count) VALUES(?,?,?,?,?,?)`, famID, face.Weight, face.Style, string(raw), face.Bytes, face.GlyphCount); err != nil {
					return err
				}
			}
			return nil
		}
		if in.FamilyID > 0 {
			var existing string
			if err := tx.QueryRowContext(txCtx, `SELECT family FROM font_families WHERE id=?`, in.FamilyID).Scan(&existing); err == sql.ErrNoRows {
				return api.NotFound("字体不存在")
			} else if err != nil {
				return err
			}
			if existing != prep.manifest.Family {
				return api.InvalidFields(map[string][]string{"family_id": {"成品包字体家族与当前字体不一致。"}})
			}
			if err := checkUpload(); err != nil {
				return err
			}
			id = in.FamilyID
			if err := insertFaces(id, true); err != nil {
				return err
			}
			if err := consumeUpload(); err != nil {
				return err
			}
			return audit.Record(txCtx, tx, ctx.Viewer.ID, "font.face_add", "font", id, map[string]any{"faces": len(prep.manifest.Faces)}, ctx.Now())
		}
		err := tx.QueryRowContext(txCtx, `SELECT id FROM font_families WHERE css_name=?`, cssName).Scan(&id)
		if err == nil {
			if err := checkUpload(); err != nil {
				return err
			}
			return consumeUpload()
		}
		if err != sql.ErrNoRows {
			return err
		}
		if err := checkUpload(); err != nil {
			return err
		}
		lType, lNote := "other", prep.manifest.License
		if in.Source == "google" {
			lType, lNote = "open_source", "Google Fonts 开源字体"
		}
		id, err = db.InsertID(txCtx, tx, `INSERT INTO font_families(family,display_name,css_name,source,source_ref,license,license_type,license_note,license_confirmed,created_by,created_at) VALUES(?,?,?,?,?,?,?,?,1,?,?)`,
			prep.manifest.Family, prep.manifest.DisplayName, cssName, prep.source, prep.sourceRef, prep.manifest.License, lType, lNote, ctx.Viewer.ID, stamp(ctx.Now()))
		if err != nil {
			return err
		}
		if err := insertFaces(id, false); err != nil {
			return err
		}
		if err := consumeUpload(); err != nil {
			return err
		}
		return audit.Record(txCtx, tx, ctx.Viewer.ID, "font.import", "font", id, map[string]any{"source": prep.source, "family": prep.manifest.Family}, ctx.Now())
	})
	if err != nil {
		return FontDetail{}, err
	}
	return readFont(ctx.Context, s.d.ReadPool(), id)
}

func (s *Service) delete(ctx *app.Ctx, id int64) (Result, error) {
	if err := requireSuperuser(ctx); err != nil {
		return Result{}, err
	}
	var paths []string
	if err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		detail, err := readFont(txCtx, tx, id)
		if err != nil {
			return err
		}
		if !detail.Font.CanDelete {
			return api.InvalidFields(map[string][]string{"__all__": {"字体正在被排版设置使用，不能删除。"}})
		}
		faces, err := readFaces(txCtx, tx, id)
		if err != nil {
			return err
		}
		paths = objectPaths(faces)
		if _, err := tx.ExecContext(txCtx, `DELETE FROM font_families WHERE id=?`, id); err != nil {
			return err
		}
		return audit.Record(txCtx, tx, ctx.Viewer.ID, "font.delete", "font", id, map[string]any{"family": detail.Font.Family}, ctx.Now())
	}); err != nil {
		return Result{}, err
	}
	if err := s.cleanupBlobPaths(ctx.Context, paths, ctx.Now()); err != nil {
		return Result{}, err
	}
	return Result{Result: "deleted"}, nil
}

func readUpload(ctx context.Context, q db.DBTX, id, owner int64, now time.Time) (upload, error) {
	var u upload
	var state string
	err := q.QueryRowContext(ctx, `SELECT id,token,owner_id,name,total_bytes,expires_at,state FROM font_uploads WHERE id=? AND owner_id=?`, id, owner).
		Scan(&u.id, &u.token, &u.owner, &u.name, &u.total, &u.expire, &state)
	if err == sql.ErrNoRows {
		return u, api.NotFound("上传记录不存在")
	}
	if err != nil {
		return u, err
	}
	exp, err := db.ParseUTC(u.expire)
	if err != nil {
		return u, err
	}
	if !now.Before(exp) || state != "open" {
		return u, api.Invalid("字体上传已过期或已完成，请重新上传。")
	}
	return u, nil
}

func (s *Service) uploadRoot() (*os.Root, error) {
	dir := s.uploadDir
	if dir == "" {
		dir = filepath.Join(filepath.Dir(s.mediaDir), "fontuploads")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}

func (s *Service) beginUpload(ctx *app.Ctx, in BeginUploadIn) (UploadOut, error) {
	if err := requireSuperuser(ctx); err != nil {
		return UploadOut{}, err
	}
	if !in.LicenseConfirmed {
		return UploadOut{}, api.InvalidFields(map[string][]string{"license_confirmed": {"请确认允许本站网页嵌入。"}})
	}
	if in.TotalBytes < 1 || in.TotalBytes > MaxPackageBytes {
		return UploadOut{}, api.Invalid("成品包大小不正确，最大64MB。")
	}
	if len(in.Name) > 200 || path.Base(in.Name) != in.Name {
		return UploadOut{}, api.Invalid("成品包文件名不正确。")
	}
	tok, err := randomToken()
	if err != nil {
		return UploadOut{}, err
	}
	u := upload{token: tok, owner: ctx.Viewer.ID, name: in.Name, total: in.TotalBytes, expire: stamp(ctx.Now().Add(time.Hour))}
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		n, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM font_uploads WHERE owner_id=? AND state='open' AND expires_at>?`, u.owner, stamp(ctx.Now()))
		if err != nil {
			return err
		}
		if n >= 3 {
			return api.Invalid("同时最多上传3份成品包，请等待已打开的上传记录过期。")
		}
		u.id, err = db.InsertID(txCtx, tx, `INSERT INTO font_uploads(owner_id,token,name,total_bytes,created_at,expires_at) VALUES(?,?,?,?,?,?)`, u.owner, u.token, u.name, u.total, stamp(ctx.Now()), u.expire)
		return err
	})
	return UploadOut{ID: u.id, TotalBytes: u.total, ChunkSize: ChunkBytes, ExpiresAt: u.expire}, err
}

func (s *Service) uploadChunk(ctx *app.Ctx, in UploadChunkIn) (UploadOut, error) {
	if err := requireSuperuser(ctx); err != nil {
		return UploadOut{}, err
	}
	u, err := readUpload(ctx.Context, s.d.ReadPool(), int64(in.ID), ctx.Viewer.ID, ctx.Now())
	if err != nil {
		return UploadOut{}, err
	}
	if in.Offset < 0 || in.Offset >= u.total || in.Offset%ChunkBytes != 0 {
		return UploadOut{}, api.Invalid("分块位置不正确。")
	}
	if len(in.DataBase64) > base64.StdEncoding.EncodedLen(ChunkBytes) {
		return UploadOut{}, api.Invalid("字体分块超过128KB。")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(in.DataBase64)
	if err != nil {
		return UploadOut{}, api.Invalid("字体分块编码不正确。")
	}
	expected := min(int64(ChunkBytes), u.total-in.Offset)
	if int64(len(data)) != expected {
		return UploadOut{}, api.Invalid("字体分块长度不正确。")
	}
	root, err := s.uploadRoot()
	if err != nil {
		return UploadOut{}, err
	}
	defer root.Close()
	if err := root.MkdirAll(u.token, 0700); err != nil {
		return UploadOut{}, err
	}
	rel := fmt.Sprintf("%s/%d.chunk", u.token, in.Offset)
	tok, err := randomToken()
	if err != nil {
		return UploadOut{}, err
	}
	tmp := rel + ".tmp-" + tok
	defer root.Remove(tmp)
	if err := writeAtomicTemp(root, tmp, 0600, data); err != nil {
		return UploadOut{}, err
	}
	if err := root.Link(tmp, rel); os.IsExist(err) {
		f, err := root.Open(rel)
		if err != nil {
			return UploadOut{}, err
		}
		defer f.Close()
		prev, err := io.ReadAll(io.LimitReader(f, ChunkBytes+1))
		if err != nil {
			return UploadOut{}, err
		}
		if !bytes.Equal(prev, data) {
			return UploadOut{}, api.Invalid("这个位置已有不同的分块，请重新开始上传。")
		}
	} else if err != nil {
		return UploadOut{}, err
	}
	return UploadOut{ID: u.id, TotalBytes: u.total, ChunkSize: ChunkBytes, ExpiresAt: u.expire}, nil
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
		if os.IsNotExist(err) {
			return nil, api.Invalid("字体成品包尚未上传完整，请继续上传。")
		}
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, ChunkBytes+1))
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		if int64(len(data)) != min(int64(ChunkBytes), u.total-off) {
			return nil, api.Invalid("字体成品包分块长度不正确，请重新上传。")
		}
		buf.Write(data)
	}
	return buf.Bytes(), nil
}

func (s *Service) CleanupExpired(ctx context.Context, now time.Time) (int, error) {
	if err := s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		paths, err := db.QueryAll(c, tx, func(sc db.Scanner) (string, error) {
			var p string
			return p, sc.Scan(&p)
		}, `SELECT DISTINCT path FROM font_blob_claims WHERE expires_at<=?`, stamp(now))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(c, `DELETE FROM font_blob_claims WHERE expires_at<=?`, stamp(now)); err != nil {
			return err
		}
		return s.removeUnreferencedBlobsTx(c, tx, paths, now)
	}); err != nil {
		return 0, err
	}
	list, err := db.QueryAll(ctx, s.d.ReadPool(), func(sc db.Scanner) (upload, error) {
		var u upload
		return u, sc.Scan(&u.id, &u.token)
	}, `SELECT id,token FROM font_uploads WHERE expires_at<=? OR state='consumed'`, stamp(now))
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
		if len(u.token) != 48 {
			continue
		}
		if err := root.RemoveAll(u.token); err != nil {
			return count, err
		}
		if err := s.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
			_, err := tx.ExecContext(txCtx, `DELETE FROM font_uploads WHERE id=? AND (expires_at<=? OR state='consumed')`, u.id, stamp(now))
			return err
		}); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}
