package media

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var AllowedSpecs = map[string]struct {
	Mode string
	W, H int
}{
	"fill-96x96": {"fill", 96, 96}, "fill-2400x900-c50": {"fill", 2400, 900}, "fill-88x88": {"fill", 88, 88}, "fill-240x240": {"fill", 240, 240},
	"fill-176x176": {"fill", 176, 176}, "fill-288x288": {"fill", 288, 288}, "fill-400x400": {"fill", 400, 400}, "fill-960x540": {"fill", 960, 540},
	"fill-1280x720": {"fill", 1280, 720}, "fill-2400x1200": {"fill", 2400, 1200}, "fill-2400x640": {"fill", 2400, 640}, "fill-2400x1350": {"fill", 2400, 1350},
	"max-320x240": {"max", 320, 240}, "max-320x200": {"max", 320, 200}, "max-800x600": {"max", 800, 600}, "max-1600x1600": {"max", 1600, 1600}, "fill-1200x630": {"fill", 1200, 630},
}

const (
	MaxFileSize, MaxPixels, MasterLongSide = 10 * 1024 * 1024, 40_000_000, 2560
	contributedCollections                 = `WITH RECURSIVE allowed(id) AS (SELECT id FROM image_collections WHERE key='contributed' UNION SELECT c.id FROM image_collections c JOIN allowed a ON c.parent_id=a.id) SELECT id FROM allowed`
)

type (
	Module struct {
		svc            *Service
		uploadResolver api.ViewerResolver
	}
	Service struct {
		db                *db.DB
		dataDir, mediaDir string
		sem               sync.Mutex
	}
	Image struct {
		CanChange        bool      `json:"can_change"`
		CanDelete        bool      `json:"can_delete"`
		UploaderNickname string    `json:"uploader_nickname"`
		ID               int64     `json:"id"`
		CollectionID     *int64    `json:"collection_id"`
		Title            string    `json:"title"`
		FileName         string    `json:"file_name"`
		FileSize         int64     `json:"file_size"`
		Width            int       `json:"width"`
		Height           int       `json:"height"`
		UploaderID       *int64    `json:"uploader_id"`
		CreatedAt        time.Time `json:"created_at"`
		Version          int64     `json:"version"`
	}
	Collection struct {
		ParentID   *int64    `json:"parent_id"`
		Version    int64     `json:"version"`
		ImageCount int       `json:"image_count"`
		CanUpload  bool      `json:"can_upload"`
		CanAdd     bool      `json:"can_add"`
		CanChange  bool      `json:"can_change"`
		CanDelete  bool      `json:"can_delete"`
		ID         int64     `json:"id"`
		Name       string    `json:"name"`
		Key        string    `json:"key"`
		CreatedAt  time.Time `json:"created_at"`
	}
	UploadInput struct {
		CheckCollectionAccess          bool
		Title, FileName, CollectionKey string
		Reader                         io.Reader
		FileSize                       int64
	}
	PoolImage struct {
		ID   int64
		Role string
	}
	EditImageValues struct {
		Title        string `json:"title"`
		CollectionID *int64 `json:"collection_id"`
	}
	CollectionNameValues struct {
		Name string `json:"name"`
	}
	UploadImageIn struct {
		Title         string `json:"title"`
		CollectionKey string `json:"collection_key"`
		FileName      string `json:"file_name"`
		DataURL       string `json:"data_url"`
	}
	UploadImageOut struct {
		Image *Image `json:"image"`
	}
	ListImagesIn struct {
		CollectionKey string `query:"collection_key"`
		CollectionID  *int64 `query:"collection_id"`
		Q             string `query:"q"`
		Page          int    `query:"page"`
		PageSize      int    `query:"page_size"`
	}
)

func NewModule(svc *Service) *Module                           { return &Module{svc: svc} }
func (m *Module) SetUploadResolver(resolve api.ViewerResolver) { m.uploadResolver = resolve }
func (s *Service) MasterPath(id int64) string {
	return filepath.Join(s.dataDir, "originals", fmt.Sprintf("%d.webp", id))
}
func (s *Service) ThumbnailPath(id int64, spec string) string {
	return filepath.Join(s.mediaDir, "r", strconv.FormatInt(id, 10), spec+".webp")
}
func NewService(database *db.DB, dataDir, mediaDir string) *Service {
	if dataDir != "" {
		_ = os.MkdirAll(filepath.Join(dataDir, "originals"), 0o755)
	}
	if mediaDir != "" {
		_ = os.MkdirAll(filepath.Join(mediaDir, "r"), 0o755)
	}
	return &Service{db: database, dataDir: dataDir, mediaDir: mediaDir}
}
func writeAtomic(target string, data []byte) error {
	err := os.MkdirAll(filepath.Dir(target), 0o755)
	tmp := target + ".tmp"
	db.Run(&err, func() error { return os.WriteFile(tmp, data, 0o644) })
	db.Run(&err, func() error { return os.Rename(tmp, target) })
	return err
}
func parseTime(raw string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, raw)
	if t.IsZero() {
		t, _ = db.ParseUTC(raw)
	}
	return t
}
func collectionName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return "", api.FieldErr("name", "名称不能为空，且不超过255字")
	}
	return name, nil
}
func hasImageCap(v *app.Viewer) bool {
	return v != nil && !v.Disabled && (v.HasCap("images.manage") || v.HasCap("images.contribute"))
}
func CanChooseImage(ctx context.Context, q db.DBTX, viewer *app.Viewer, id int64) (bool, error) {
	if !hasImageCap(viewer) {
		return false, nil
	}
	cnt, err := db.Count(ctx, q, "SELECT COUNT(*) FROM images WHERE id=?"+api.If(viewer.HasCap("images.manage"), "", " AND collection_id IN ("+contributedCollections+")"), id)
	return cnt == 1, err
}
func canUploadCollection(ctx context.Context, q db.DBTX, viewer *app.Viewer, key string) (bool, error) {
	if viewer == nil || viewer.Disabled || !viewer.HasCap("images.contribute") {
		return false, nil
	}
	cnt, err := db.Count(ctx, q, "SELECT COUNT(*) FROM image_collections WHERE key=?"+api.If(viewer.HasCap("images.manage"), "", " AND id IN ("+contributedCollections+")"), key)
	return cnt == 1, err
}
func requireImageManagement(ctx context.Context, q db.DBTX, viewer *app.Viewer, id int64) error {
	if !hasImageCap(viewer) {
		return api.Forbidden()
	}
	query, args := "SELECT COUNT(*) FROM images WHERE id=?", []any{id}
	if !viewer.HasCap("images.manage") {
		query, args = query+" AND uploader_id=? AND collection_id IN ("+contributedCollections+")", append(args, viewer.ID)
	}
	cnt, err := db.Count(ctx, q, query, args...)
	if err != nil || cnt == 1 {
		return err
	}
	return api.If[error](viewer.HasCap("images.manage"), api.NotFound("图片不存在"), api.Forbidden())
}
func canMoveImageToCollection(ctx context.Context, q db.DBTX, viewer *app.Viewer, id *int64) (bool, error) {
	if viewer == nil || viewer.Disabled {
		return false, nil
	}
	if viewer.HasCap("images.manage") {
		return true, nil
	}
	if !viewer.HasCap("images.contribute") || id == nil {
		return false, nil
	}
	cnt, err := db.Count(ctx, q, "SELECT COUNT(*) FROM image_collections WHERE id=? AND id IN ("+contributedCollections+")", *id)
	return cnt == 1, err
}
func (s *Service) Upload(ctx *app.Ctx, in UploadInput) (*Image, error) {
	if in.FileSize > MaxFileSize {
		return nil, api.Invalid("图片大小不能超过 10MB")
	}
	data, err := io.ReadAll(io.LimitReader(in.Reader, MaxFileSize+1))
	if err != nil || int64(len(data)) > MaxFileSize {
		return nil, api.If[error](err != nil, errors.New("读取上传数据失败"), api.Invalid("图片大小不能超过 10MB"))
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	var ck api.Check
	if ck.Bad(err != nil, "不支持的图片格式或文件已损坏") || ck.Bad(format != "jpeg" && format != "png" && format != "webp", "仅支持 JPG、PNG 或 WebP 格式图片") || ck.Bad(int64(cfg.Width)*int64(cfg.Height) > MaxPixels, "图片像素超过 4000 万像素上限") || ck.Bad(cfg.Width < 10 || cfg.Height < 10, "图片尺寸过小（最少 10x10 像素）") {
		return nil, ck.Err
	}
	s.sem.Lock()
	img, _, decErr := image.Decode(bytes.NewReader(data))
	masterBytes, w, h := []byte(nil), 0, 0
	if decErr == nil {
		w, h = img.Bounds().Dx(), img.Bounds().Dy()
		if w > MasterLongSide || h > MasterLongSide {
			w, h = api.If(w >= h, MasterLongSide, w*MasterLongSide/h), api.If(w >= h, h*MasterLongSide/w, MasterLongSide)
			scaled := image.NewRGBA(image.Rect(0, 0, w, h))
			draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
			img = scaled
		}
		var buf bytes.Buffer
		if decErr = webp.Encode(&buf, img, webp.Options{Quality: 90, Method: 2}); decErr == nil {
			masterBytes = buf.Bytes()
		}
	}
	s.sem.Unlock()
	if decErr != nil {
		return nil, api.Invalid("图片数据解析失败")
	}
	var collectionID, uploaderID *int64
	if in.CollectionKey != "" {
		var colID int64
		if s.db.ReadPool().QueryRowContext(ctx.Context, `SELECT id FROM image_collections WHERE key=?`, in.CollectionKey).Scan(&colID) == nil {
			collectionID = &colID
		}
	}
	title := api.If(in.Title != "", in.Title, api.If(in.FileName != "", in.FileName, "未命名图片"))
	if ctx.Viewer != nil && ctx.Viewer.ID > 0 {
		uid := ctx.Viewer.ID
		uploaderID = &uid
	}
	now := ctx.Now().UTC().Format(time.RFC3339Nano)
	var rec Image
	if err := s.db.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if in.CheckCollectionAccess {
			if allowed, err := canUploadCollection(txCtx, tx, ctx.Viewer, in.CollectionKey); err != nil || !allowed {
				return api.ErrOr(err, api.Forbidden())
			}
			var id int64
			if err := tx.QueryRowContext(txCtx, "SELECT id FROM image_collections WHERE key=?", in.CollectionKey).Scan(&id); err != nil {
				return err
			}
			collectionID = &id
		}
		id, err := db.InsertID(txCtx, tx, `INSERT INTO images (collection_id, title, file_name, file_size, width, height, uploader_id, created_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)`, collectionID, title, in.FileName, len(masterBytes), w, h, uploaderID, now)
		rec = Image{ID: id, CollectionID: collectionID, Title: title, FileName: in.FileName, FileSize: int64(len(masterBytes)), Width: w, Height: h, UploaderID: uploaderID, CreatedAt: ctx.Now().UTC(), Version: 1}
		return err
	}); err != nil {
		return nil, fmt.Errorf("保存图片信息失败: %w", err)
	}
	if err := writeAtomic(s.MasterPath(rec.ID), masterBytes); err != nil {
		return nil, errors.New("保存母版失败")
	}
	return &rec, nil
}
func scanImage(r db.Scanner) (img Image, err error) {
	colID, upID, at := sql.NullInt64{}, sql.NullInt64{}, ""
	err = r.Scan(&img.ID, &colID, &img.Title, &img.FileName, &img.FileSize, &img.Width, &img.Height, &upID, &at, &img.Version)
	img.CollectionID, img.UploaderID, img.CreatedAt = db.NullInt64(colID), db.NullInt64(upID), parseTime(at)
	return img, err
}
func (s *Service) GetImageByID(ctx context.Context, id int64) (*Image, error) {
	img, err := scanImage(s.db.ReadPool().QueryRowContext(ctx, `SELECT id, collection_id, title, file_name, file_size, width, height, uploader_id, created_at, version FROM images WHERE id=?`, id))
	if err != nil {
		return nil, api.If[error](errors.Is(err, sql.ErrNoRows), api.NotFound("图片不存在"), errors.New("查询图片失败"))
	}
	return &img, nil
}
func (s *Service) RenderThumbnail(_ context.Context, id int64, spec string) (string, error) {
	sc, ok := AllowedSpecs[spec]
	if !ok {
		return "", api.Invalid("不支持的图片规格")
	}
	thumbPath := s.ThumbnailPath(id, spec)
	if _, err := os.Stat(thumbPath); err == nil {
		return thumbPath, nil
	}
	f, err := os.Open(s.MasterPath(id))
	if err != nil {
		return "", api.NotFound("原图不存在")
	}
	defer f.Close()
	s.sem.Lock()
	defer s.sem.Unlock()
	if _, err := os.Stat(thumbPath); err == nil {
		return thumbPath, nil
	}
	masterImg, err := webp.Decode(f)
	if err != nil {
		return "", errors.New("解析原图失败")
	}
	sb := masterImg.Bounds()
	tw, th, crop := sc.W, sc.H, sb
	if sc.Mode == "fill" {
		cw, ch := sb.Dx(), sb.Dy()
		cw, ch = api.If(cw*th > ch*tw, ch*tw/th, cw), api.If(cw*th > ch*tw, ch, cw*th/tw)
		x0, y0 := sb.Min.X+(sb.Dx()-cw)/2, sb.Min.Y+(sb.Dy()-ch)/2
		crop = image.Rect(x0, y0, x0+cw, y0+ch)
	} else if sb.Dx()*th > sb.Dy()*tw {
		th = max(1, sb.Dy()*tw/sb.Dx())
	} else {
		tw = max(1, sb.Dx()*th/sb.Dy())
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	draw.CatmullRom.Scale(dst, dst.Bounds(), masterImg, crop, draw.Src, nil)
	var buf bytes.Buffer
	if err := webp.Encode(&buf, dst, webp.Options{Quality: 80, Method: 2}); err != nil {
		return "", errors.New("生成缩略图失败")
	}
	if err := writeAtomic(thumbPath, buf.Bytes()); err != nil {
		return "", errors.New("保存缩略图失败")
	}
	return thumbPath, nil
}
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
func (s *Service) DeleteImageFiles(id int64) {
	if id <= 0 {
		return
	}
	manifest := s.MasterPath(id) + ".legacy.json"
	if data, err := os.ReadFile(manifest); err == nil && len(data) <= 1<<20 {
		var files []string
		absRoot, rErr := filepath.Abs(s.mediaDir)
		if json.Unmarshal(data, &files) == nil && s.mediaDir != "" && rErr == nil {
			for _, f := range files {
				if full := filepath.Clean(filepath.Join(absRoot, filepath.FromSlash(f))); LegacyRenditionPath(f) && !filepath.IsAbs(f) && strings.HasPrefix(full, absRoot+string(filepath.Separator)) {
					_ = os.Remove(full)
				}
			}
		}
		_ = os.Remove(manifest)
	}
	_ = os.Remove(s.MasterPath(id))
	_ = os.RemoveAll(filepath.Join(s.mediaDir, "r", strconv.FormatInt(id, 10)))
}
func (s *Service) DeleteImage(ctx *app.Ctx, id int64) error {
	err := s.db.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		err := requireImageManagement(txCtx, tx, ctx.Viewer, id)
		db.Run(&err, func() error { return api.ExecOne(txCtx, tx, "图片不存在", `DELETE FROM images WHERE id=?`, id) })
		if err == nil && ctx.Viewer != nil {
			err = api.Audit(txCtx, tx, ctx.Viewer.ID, "image.delete", "image", id, nil, ctx.Now())
		}
		return err
	})
	if err == nil {
		s.DeleteImageFiles(id)
	}
	return err
}
func (s *Service) RetireUnusedUserAvatar(ctx *app.Ctx, id int64) error {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return api.Forbidden()
	}
	if id <= 0 {
		return nil
	}
	var n int64
	err := s.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		var err error
		if n, err = db.ExecRows(c, tx, `DELETE FROM images WHERE id=? AND collection_id=(SELECT id FROM image_collections WHERE key='user_avatar') AND NOT EXISTS(SELECT 1 FROM users WHERE avatar_image_id=images.id) AND EXISTS(SELECT 1 FROM avatar_submissions WHERE image_id=images.id AND user_id=?)`, id, ctx.Viewer.ID); err != nil || n != 1 {
			return err
		}
		return api.Audit(c, tx, ctx.Viewer.ID, "image.delete", "image", id, map[string]any{"lifecycle": "user_avatar"}, ctx.Now())
	})
	if err == nil && n == 1 {
		s.DeleteImageFiles(id)
	}
	return err
}
func (s *Service) listImages(ctx context.Context, collectionKey string, collectionID *int64, q string, page, pageSize int, contributedOnly bool) ([]Image, int, error) {
	page, pageSize = api.ClampPage(page, pageSize, 48, 100)
	where, args := []string(nil), []any(nil)
	if contributedOnly {
		where = append(where, "collection_id IN ("+contributedCollections+")")
	}
	if collectionKey != "" {
		where, args = append(where, "collection_id=(SELECT id FROM image_collections WHERE key=?)"), append(args, collectionKey)
	} else if collectionID != nil && *collectionID > 0 {
		where, args = append(where, "collection_id=?"), append(args, *collectionID)
	}
	if q != "" {
		where, args = append(where, "title LIKE ?"), append(args, "%"+q+"%")
	}
	wc := api.If(len(where) > 0, "WHERE "+strings.Join(where, " AND "), "")
	total, err := db.Count(ctx, s.db.ReadPool(), "SELECT COUNT(*) FROM images "+wc, args...)
	var items []Image
	db.Assign(&err, &items, func() ([]Image, error) {
		return db.QueryAll(ctx, s.db.ReadPool(), scanImage, `SELECT id, collection_id, title, file_name, file_size, width, height, uploader_id, created_at, version FROM images `+wc+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	})
	return items, total, err
}
func (s *Service) ListCollections(ctx context.Context) ([]Collection, error) {
	cols, err := db.QueryAll(ctx, s.db.ReadPool(), func(r db.Scanner) (c Collection, err error) {
		var at string
		err = r.Scan(&c.ID, &c.Name, &c.Key, &at, &c.ParentID, &c.Version, &c.ImageCount)
		c.CreatedAt = parseTime(at)
		return c, err
	}, `SELECT c.id, c.name, c.key, c.created_at, c.parent_id, c.version, (SELECT COUNT(*) FROM images i WHERE i.collection_id=c.id) FROM image_collections c ORDER BY c.id ASC`)
	if err != nil {
		return nil, err
	}
	children := map[int64][]Collection{}
	for _, it := range cols {
		var p int64
		if it.ParentID != nil {
			p = *it.ParentID
		}
		children[p] = append(children[p], it)
	}
	for p := range children {
		sort.SliceStable(children[p], func(i, j int) bool {
			l, r := children[p][i], children[p][j]
			return api.If(l.Name == r.Name, l.ID < r.ID, l.Name < r.Name)
		})
	}
	ordered, seen := make([]Collection, 0, len(cols)), map[int64]bool{}
	var visit func(Collection)
	visit = func(it Collection) {
		if !seen[it.ID] {
			seen[it.ID], ordered = true, append(ordered, it)
			for _, ch := range children[it.ID] {
				visit(ch)
			}
		}
	}
	for _, it := range append(children[0], cols...) {
		visit(it)
	}
	return ordered, nil
}
func LoadPool(ctx context.Context, q db.DBTX, key string) ([]PoolImage, error) {
	return db.Cached(db.Owner(q), "media:pool:"+key, func() ([]PoolImage, error) {
		return db.QueryAll(ctx, q, func(r db.Scanner) (PoolImage, error) {
			var it PoolImage
			return it, r.Scan(&it.ID, &it.Role)
		}, `WITH RECURSIVE pool(id,role,at_root) AS (SELECT id,'',1 FROM image_collections WHERE key=? UNION SELECT c.id,CASE WHEN p.at_root=1 THEN CASE c.name WHEN '坦克' THEN 'tank' WHEN '输出' THEN 'damage' WHEN '支援' THEN 'support' ELSE '' END ELSE p.role END,0 FROM image_collections c JOIN pool p ON c.parent_id=p.id) SELECT i.id,p.role FROM images i JOIN pool p ON p.id=i.collection_id ORDER BY i.id`, key)
	})
}
func PickCover(pool []PoolImage, id, offset int64) *int64 {
	if len(pool) == 0 {
		return nil
	}
	v := pool[(id+offset)%int64(len(pool))].ID
	return &v
}
func PickAvatar(pool []PoolImage, id int64, role string) *int64 {
	if id <= 0 {
		return nil
	}
	var choices []PoolImage
	for _, it := range pool {
		if role != "" && it.Role == role {
			choices = append(choices, it)
		}
	}
	return PickCover(api.If(len(choices) > 0, choices, pool), id, 0)
}
func Banner(ctx context.Context, q db.DBTX, section string) (*int64, error) {
	col, ok := map[string]string{"news": "banner_news_id", "members": "banner_members_id", "tournaments": "banner_tournaments_id"}[section]
	if !ok {
		return nil, fmt.Errorf("未知栏目")
	}
	return db.Cached(db.Owner(q), "media:banner:"+section, func() (id *int64, err error) {
		return id, q.QueryRowContext(ctx, `SELECT `+col+` FROM site_settings WHERE id=1`).Scan(&id)
	})
}
func SpecsTS() string {
	keys := make([]string, 0, len(AllowedSpecs))
	for k := range AllowedSpecs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("// 由 sjtuow apigen 生成。不要手改。\n\nexport const IMAGE_SPECS = [\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "  %q,\n", k)
	}
	return b.String() + "] as const\n\nexport type ImageSpec = (typeof IMAGE_SPECS)[number]\n"
}
func (m *Module) Routes(r *api.Registry) {
	imgNav := api.Nav("content", "images")
	api.Patch(r, "/api/admin/images/{id}", api.Cap("admin.enter"), m.editImage, imgNav, api.NoLimit("图片元信息自动保存由客户端防抖"))
	api.Post(r, "/api/admin/image-collections", api.Superuser, m.createCollection, imgNav, api.NoLimit("超级管理员创建集合"))
	api.Patch(r, "/api/admin/image-collections/{id}", api.Superuser, m.renameCollection, imgNav, api.NoLimit("集合名称自动保存由客户端防抖"))
	api.Delete(r, "/api/admin/image-collections/{id}", api.Superuser, m.deleteCollection, imgNav, api.NoLimit("超级管理员删除空集合"))
	api.Get(r, "/api/images/{id}", api.Public, func(ctx *app.Ctx, in api.IDIn) (*Image, error) {
		image, err := m.svc.GetImageByID(ctx.Context, int64(in.ID))
		if err == nil && image.UploaderID != nil && ctx.Viewer != nil && ctx.Viewer.HasCap("images.manage") {
			err = m.svc.db.ReadPool().QueryRowContext(ctx.Context, "SELECT COALESCE((SELECT nickname FROM users WHERE id=?),'')", *image.UploaderID).Scan(&image.UploaderNickname)
		}
		return image, err
	})
	api.Delete(r, "/api/images/{id}", api.Cap("admin.enter"), func(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) {
		return api.OK(m.svc.DeleteImage(ctx, int64(in.ID)))
	}, api.NoLimit("管理员删除图片无需限流"))
	api.Raw(r, http.MethodGet, "/media/r/{id}/{file}", nil, m.ServeThumbnailHTTP)
	api.Get(r, "/api/admin/images/{id}", api.Cap("admin.enter"), func(ctx *app.Ctx, in api.IDIn) (*Image, error) {
		if !hasImageCap(ctx.Viewer) {
			return nil, api.Forbidden()
		}
		q, args := `SELECT i.id,i.collection_id,i.title,i.file_name,i.file_size,i.width,i.height,i.uploader_id,i.created_at,i.version,COALESCE(u.nickname,'') FROM images i LEFT JOIN users u ON u.id=i.uploader_id WHERE i.id=?`, []any{int64(in.ID)}
		if !ctx.Viewer.HasCap("images.manage") {
			q, args = q+" AND i.uploader_id=? AND i.collection_id IN ("+contributedCollections+")", append(args, ctx.Viewer.ID)
		}
		img, stamp := &Image{CanChange: true, CanDelete: true}, ""
		if err := m.svc.db.ReadPool().QueryRowContext(ctx.Context, q, args...).Scan(&img.ID, &img.CollectionID, &img.Title, &img.FileName, &img.FileSize, &img.Width, &img.Height, &img.UploaderID, &stamp, &img.Version, &img.UploaderNickname); err != nil {
			return nil, api.If[error](errors.Is(err, sql.ErrNoRows), api.If[error](ctx.Viewer.HasCap("images.manage"), api.NotFound("图片不存在"), api.Forbidden()), err)
		}
		img.CreatedAt, _ = db.ParseUTC(stamp)
		return img, nil
	}, imgNav)
	api.Get(r, "/api/admin/images", api.Cap("admin.enter"), func(ctx *app.Ctx, in ListImagesIn) (api.PageOut[Image], error) {
		if !hasImageCap(ctx.Viewer) {
			return api.PageOut[Image]{}, api.Forbidden()
		}
		items, total, err := m.svc.listImages(ctx.Context, in.CollectionKey, in.CollectionID, in.Q, in.Page, in.PageSize, !ctx.Viewer.HasCap("images.manage"))
		for i := range items {
			ok := ctx.Viewer.HasCap("images.manage") || (items[i].UploaderID != nil && *items[i].UploaderID == ctx.Viewer.ID)
			items[i].CanChange, items[i].CanDelete = ok, ok
		}
		return api.PageOut[Image]{Items: items, Total: total, Page: max(in.Page, 1), PageSize: api.If(in.PageSize < 1, 48, in.PageSize)}, err
	}, imgNav)
	api.Get(r, "/api/admin/image-collections", api.Cap("admin.enter"), func(ctx *app.Ctx, _ struct{}) (out struct {
		Collections []Collection `json:"collections"`
	}, err error) {
		if !hasImageCap(ctx.Viewer) {
			return out, api.Forbidden()
		}
		cols, err := m.svc.ListCollections(ctx.Context)
		out.Collections = []Collection{}
		for _, c := range cols {
			if err != nil {
				break
			}
			var ok bool
			if ok, err = canUploadCollection(ctx.Context, m.svc.db.ReadPool(), ctx.Viewer, c.Key); err == nil && (ctx.Viewer.HasCap("images.manage") || ok) {
				c.CanUpload, c.CanAdd = ok, ctx.Viewer != nil && ctx.Viewer.Superuser
				c.CanChange = c.CanAdd && c.ParentID != nil
				c.CanDelete = c.CanChange && c.ImageCount == 0
				out.Collections = append(out.Collections, c)
			}
		}
		return out, err
	}, imgNav)
	api.Post(r, "/api/admin/images/upload", api.Cap("images.contribute"), func(ctx *app.Ctx, in UploadImageIn) (UploadImageOut, error) {
		if ok, err := canUploadCollection(ctx.Context, m.svc.db.ReadPool(), ctx.Viewer, in.CollectionKey); err != nil || !ok {
			return UploadImageOut{}, api.ErrOr(err, api.Forbidden())
		}
		raw, err := api.DecodeDataURL(in.DataURL, "图片数据解析失败")
		if err != nil {
			return UploadImageOut{}, err
		}
		img, err := m.svc.Upload(ctx, UploadInput{Title: in.Title, FileName: in.FileName, CollectionKey: in.CollectionKey, CheckCollectionAccess: true, Reader: bytes.NewReader(raw), FileSize: int64(len(raw))})
		return UploadImageOut{Image: img}, err
	}, api.BodyLimit(16<<20), imgNav, api.NoLimit("上传图片"))
	api.Raw(r, http.MethodPost, "/api/admin/images/upload-file", nil, m.ServeUploadHTTP)
}
func (m *Module) editImage(ctx *app.Ctx, in api.PatchIn) (api.PatchOut[EditImageValues], error) {
	out := api.PatchOut[EditImageValues]{Saved: []string{}, Fields: map[string][]string{}}
	return out, m.svc.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		if err := requireImageManagement(c, tx, ctx.Viewer, int64(in.ID)); err != nil {
			return err
		}
		var ver int64
		if err := api.Found(tx.QueryRowContext(c, "SELECT title, collection_id, version FROM images WHERE id=?", int64(in.ID)).Scan(&out.Values.Title, &out.Values.CollectionID, &ver), "图片不存在"); err != nil || in.BaseVersion != ver {
			return api.ErrOr(err, api.Stale(map[string]any{"version": ver, "values": out.Values}))
		}
		keys := make([]string, 0, len(in.Changes))
		for k := range in.Changes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := in.Changes[k]
			switch k {
			case "title":
				if t, ok := v.(string); !ok || utf8.RuneCountInString(t) > 255 {
					out.Fields[k] = []string{"标题不超过255字"}
				} else {
					out.Values.Title, out.Saved = t, append(out.Saved, k)
				}
			case "collection_id":
				var id *int64
				valid := v == nil
				if num, ok := v.(float64); ok && num > 0 && num <= 9007199254740991 && num == float64(int64(num)) {
					n := int64(num)
					id, valid = &n, true
				}
				if !valid {
					out.Fields[k] = []string{"请选择有效集合"}
					continue
				}
				allowed, err := canMoveImageToCollection(c, tx, ctx.Viewer, id)
				exists := 1
				if err == nil && allowed && id != nil {
					exists, err = db.Count(c, tx, "SELECT COUNT(*) FROM image_collections WHERE id=?", *id)
				}
				if err != nil {
					return err
				}
				if !allowed || exists != 1 {
					out.Fields[k] = []string{api.If(!allowed, "你不能把图片放进这个集合", "集合不存在")}
					continue
				}
				out.Values.CollectionID, out.Saved = id, append(out.Saved, k)
			default:
				out.Fields[k] = []string{"这个字段不能修改"}
			}
		}
		out.Version, out.SavedAt = ver, ctx.Now().UTC()
		if len(out.Saved) == 0 {
			return nil
		}
		if err := db.Exec(c, tx, "UPDATE images SET title=?, collection_id=?, version=version+1 WHERE id=? AND version=?", out.Values.Title, out.Values.CollectionID, int64(in.ID), ver); err != nil {
			return err
		}
		out.Version++
		return api.Audit(c, tx, ctx.Viewer.ID, "image.update", "image", int64(in.ID), map[string]any{"saved": out.Saved}, ctx.Now())
	})
}
func (m *Module) createCollection(ctx *app.Ctx, in struct {
	Name     string `json:"name"`
	ParentID api.ID `json:"parent_id"`
}) (out struct {
	Collection *Collection `json:"collection"`
}, err error) {
	name, err := collectionName(in.Name)
	if err != nil {
		return out, err
	}
	pid := int64(in.ParentID)
	node := &Collection{Name: name, ParentID: &pid, Version: 1, CanAdd: true, CanChange: true, CanDelete: true, CreatedAt: ctx.Now().UTC()}
	err = m.svc.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		var parent int64
		if err := tx.QueryRowContext(c, "SELECT id FROM image_collections WHERE id=?", pid).Scan(&parent); err != nil {
			return api.If[error](errors.Is(err, sql.ErrNoRows), api.FieldErr("parent_id", "上级集合不存在"), err)
		}
		if dup, err := db.Count(c, tx, "SELECT COUNT(*) FROM image_collections WHERE parent_id=? AND name=?", parent, name); err != nil || dup > 0 {
			return api.ErrOr(err, api.FieldErr("name", "同一级已经有这个名称的集合"))
		}
		st := tx.Step(c)
		st.Scan("SELECT COALESCE(MAX(id),0)+1 FROM image_collections", nil, &node.ID)
		node.Key = fmt.Sprintf("collection_%d", node.ID)
		st.Exec("INSERT INTO image_collections(id,name,key,parent_id,version,created_at) VALUES(?,?,?,?,1,?)", node.ID, name, node.Key, parent, node.CreatedAt.Format(time.RFC3339Nano))
		if st.Err != nil {
			return st.Err
		}
		return api.Audit(c, tx, ctx.Viewer.ID, "collection.create", "image_collection", node.ID, map[string]any{"name": name, "parent_id": parent}, ctx.Now())
	})
	out.Collection = node
	return out, err
}
func (m *Module) renameCollection(ctx *app.Ctx, in api.PatchIn) (api.PatchOut[CollectionNameValues], error) {
	out := api.PatchOut[CollectionNameValues]{Saved: []string{}, Fields: map[string][]string{}}
	return out, m.svc.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		var parent *int64
		if err := api.Found(tx.QueryRowContext(c, "SELECT name,parent_id,version FROM image_collections WHERE id=?", int64(in.ID)).Scan(&out.Values.Name, &parent, &out.Version), "集合不存在"); err != nil || parent == nil {
			return api.ErrOr(err, api.Forbidden())
		}
		if in.BaseVersion != out.Version {
			return api.Stale(map[string]any{"version": out.Version, "values": out.Values})
		}
		for k, v := range in.Changes {
			raw, ok := v.(string)
			name, nErr := collectionName(raw)
			if k != "name" || !ok || nErr != nil {
				out.Fields[k] = []string{api.If(k != "name", "这个字段不能修改", api.If(!ok, "名称格式无效", "名称不能为空，且不超过255字"))}
			} else if dup, err := db.Count(c, tx, "SELECT COUNT(*) FROM image_collections WHERE parent_id=? AND name=? AND id<>?", *parent, name, int64(in.ID)); err != nil {
				return err
			} else if dup > 0 {
				out.Fields[k] = []string{"同一级已经有这个名称的集合"}
			} else {
				out.Values.Name, out.Saved = name, append(out.Saved, k)
			}
		}
		out.SavedAt = ctx.Now().UTC()
		if len(out.Saved) == 0 {
			return nil
		}
		if err := db.Exec(c, tx, "UPDATE image_collections SET name=?,version=version+1 WHERE id=? AND version=?", out.Values.Name, int64(in.ID), out.Version); err != nil {
			return err
		}
		out.Version++
		return api.Audit(c, tx, ctx.Viewer.ID, "collection.rename", "image_collection", int64(in.ID), map[string]any{"name": out.Values.Name}, ctx.Now())
	})
}
func (m *Module) deleteCollection(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) {
	return api.OK(m.svc.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		var parent *int64
		if err := api.Found(tx.QueryRowContext(c, "SELECT parent_id FROM image_collections WHERE id=?", int64(in.ID)).Scan(&parent), "集合不存在"); err != nil || parent == nil {
			return api.ErrOr(err, api.Forbidden())
		}
		var images, children int
		if err := tx.QueryRowContext(c, "SELECT (SELECT COUNT(*) FROM images WHERE collection_id=?),(SELECT COUNT(*) FROM image_collections WHERE parent_id=?)", int64(in.ID), int64(in.ID)).Scan(&images, &children); err != nil || images > 0 || children > 0 {
			return api.ErrOr(err, api.FieldErr("__all__", "集合里还有图片或子集合，不能删除"))
		}
		if err := db.Exec(c, tx, "DELETE FROM image_collections WHERE id=?", int64(in.ID)); err != nil {
			return err
		}
		return api.Audit(c, tx, ctx.Viewer.ID, "collection.delete", "image_collection", int64(in.ID), nil, ctx.Now())
	}))
}
func (m *Module) ServeThumbnailHTTP(w http.ResponseWriter, r *http.Request) {
	id, okID := api.ParseID(r.PathValue("id"))
	spec, okExt := strings.CutSuffix(r.PathValue("file"), ".webp")
	if _, okSpec := AllowedSpecs[spec]; !okID || !okExt || !okSpec {
		http.NotFound(w, r)
		return
	}
	p, err := m.svc.RenderThumbnail(r.Context(), int64(id), spec)
	if err != nil {
		var ae *api.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			http.NotFound(w, r)
			return
		}
		slog.Error("缩略图没生成出来", "id", int64(id), "spec", spec, "err", err.Error())
		http.Error(w, "服务器开小差了，稍后再试", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, p)
}
func (m *Module) ServeUploadHTTP(w http.ResponseWriter, r *http.Request) {
	if m.uploadResolver == nil {
		http.Error(w, "上传暂时不可用", http.StatusServiceUnavailable)
		return
	}
	v := m.uploadResolver(r)
	if v == nil || v.Disabled || !v.HasCap("images.contribute") {
		http.Error(w, api.If(v == nil || v.Disabled, "要先登录", "没有权限"), api.If(v == nil || v.Disabled, http.StatusUnauthorized, http.StatusForbidden))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxFileSize+(1<<20))
	if err := r.ParseMultipartForm(MaxFileSize); err != nil {
		http.Error(w, "文件过大或表单解析失败", http.StatusBadRequest)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "未找到上传的文件", http.StatusBadRequest)
		return
	}
	defer file.Close()
	colKey := r.FormValue("collection_key")
	if ok, err := canUploadCollection(r.Context(), m.svc.db.ReadPool(), v, colKey); err != nil || !ok {
		http.Error(w, api.If(err != nil, "上传暂时不可用", "没有权限"), api.If(err != nil, http.StatusInternalServerError, http.StatusForbidden))
		return
	}
	img, err := m.svc.Upload(&app.Ctx{Context: r.Context(), Viewer: v}, UploadInput{Title: r.FormValue("title"), FileName: header.Filename, CollectionKey: colKey, CheckCollectionAccess: true, Reader: file, FileSize: header.Size})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(UploadImageOut{Image: img})
}
