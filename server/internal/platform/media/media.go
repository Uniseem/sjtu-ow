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
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var AllowedSpecs = map[string]struct {
	Mode string
	W, H int
}{
	"fill-96x96": {Mode: "fill", W: 96, H: 96}, "fill-2400x900-c50": {Mode: "fill", W: 2400, H: 900},
	"fill-88x88": {Mode: "fill", W: 88, H: 88}, "fill-240x240": {Mode: "fill", W: 240, H: 240},
	"fill-176x176": {Mode: "fill", W: 176, H: 176}, "fill-288x288": {Mode: "fill", W: 288, H: 288},
	"fill-400x400": {Mode: "fill", W: 400, H: 400}, "fill-960x540": {Mode: "fill", W: 960, H: 540},
	"fill-1280x720": {Mode: "fill", W: 1280, H: 720}, "fill-2400x1200": {Mode: "fill", W: 2400, H: 1200},
	"fill-2400x640": {Mode: "fill", W: 2400, H: 640}, "fill-2400x1350": {Mode: "fill", W: 2400, H: 1350},
	"max-320x240": {Mode: "max", W: 320, H: 240}, "max-320x200": {Mode: "max", W: 320, H: 200},
	"max-800x600": {Mode: "max", W: 800, H: 600}, "max-1600x1600": {Mode: "max", W: 1600, H: 1600},
	"fill-1200x630": {Mode: "fill", W: 1200, H: 630},
}

const (
	MaxFileSize            = 10 * 1024 * 1024
	MaxPixels              = 40_000_000
	MasterLongSide         = 2560
	contributedCollections = `WITH RECURSIVE allowed(id) AS (
		SELECT id FROM image_collections WHERE key='contributed'
		UNION SELECT c.id FROM image_collections c JOIN allowed a ON c.parent_id=a.id
	) SELECT id FROM allowed`
)

type (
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
	Service struct {
		db                *db.DB
		dataDir, mediaDir string
		sem               sync.Mutex
	}
)

func NewService(database *db.DB, dataDir, mediaDir string) *Service {
	if dataDir != "" {
		_ = os.MkdirAll(filepath.Join(dataDir, "originals"), 0o755)
	}
	if mediaDir != "" {
		_ = os.MkdirAll(filepath.Join(mediaDir, "r"), 0o755)
	}
	return &Service{db: database, dataDir: dataDir, mediaDir: mediaDir}
}

func (s *Service) MasterPath(id int64) string {
	return filepath.Join(s.dataDir, "originals", fmt.Sprintf("%d.webp", id))
}
func (s *Service) ThumbnailPath(id int64, spec string) string {
	return filepath.Join(s.mediaDir, "r", strconv.FormatInt(id, 10), spec+".webp")
}

func writeAtomic(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func parseTime(raw string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, raw)
	if t.IsZero() {
		t, _ = db.ParseUTC(raw)
	}
	return t
}

func CanChooseImage(ctx context.Context, q db.DBTX, viewer *app.Viewer, id int64) (bool, error) {
	if viewer == nil || viewer.Disabled {
		return false, nil
	}
	query := "SELECT COUNT(*) FROM images WHERE id=?"
	if !viewer.HasCap("images.manage") {
		if !viewer.HasCap("images.contribute") {
			return false, nil
		}
		query += " AND collection_id IN (" + contributedCollections + ")"
	}
	var cnt int
	err := q.QueryRowContext(ctx, query, id).Scan(&cnt)
	return cnt == 1, err
}

func canUploadCollection(ctx context.Context, q db.DBTX, viewer *app.Viewer, key string) (bool, error) {
	if viewer == nil || viewer.Disabled || !viewer.HasCap("images.contribute") {
		return false, nil
	}
	query := "SELECT COUNT(*) FROM image_collections WHERE key=?"
	if !viewer.HasCap("images.manage") {
		query += " AND id IN (" + contributedCollections + ")"
	}
	var cnt int
	err := q.QueryRowContext(ctx, query, key).Scan(&cnt)
	return cnt == 1, err
}

func requireImageManagement(ctx context.Context, q db.DBTX, viewer *app.Viewer, id int64) error {
	if viewer == nil || viewer.Disabled {
		return api.Forbidden()
	}
	query, args := "SELECT COUNT(*) FROM images WHERE id=?", []any{id}
	if !viewer.HasCap("images.manage") {
		if !viewer.HasCap("images.contribute") {
			return api.Forbidden()
		}
		query, args = query+" AND uploader_id=? AND collection_id IN ("+contributedCollections+")", append(args, viewer.ID)
	}
	var cnt int
	if err := q.QueryRowContext(ctx, query, args...).Scan(&cnt); err != nil || cnt == 1 {
		return err
	}
	if viewer.HasCap("images.manage") {
		return api.NotFound("图片不存在")
	}
	return api.Forbidden()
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
	var cnt int
	err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM image_collections WHERE id=? AND id IN ("+contributedCollections+")", *id).Scan(&cnt)
	return cnt == 1, err
}

func (s *Service) Upload(ctx *app.Ctx, in UploadInput) (*Image, error) {
	if in.FileSize > MaxFileSize {
		return nil, api.Invalid("图片大小不能超过 10MB")
	}
	data, err := io.ReadAll(io.LimitReader(in.Reader, MaxFileSize+1))
	if err != nil {
		return nil, errors.New("读取上传数据失败")
	}
	if int64(len(data)) > MaxFileSize {
		return nil, api.Invalid("图片大小不能超过 10MB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, api.Invalid("不支持的图片格式或文件已损坏")
	}
	if format != "jpeg" && format != "png" && format != "webp" {
		return nil, api.Invalid("仅支持 JPG、PNG 或 WebP 格式图片")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels || cfg.Width < 10 || cfg.Height < 10 {
		if int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
			return nil, api.Invalid("图片像素超过 4000 万像素上限")
		}
		return nil, api.Invalid("图片尺寸过小（最少 10x10 像素）")
	}
	s.sem.Lock()
	img, _, decErr := image.Decode(bytes.NewReader(data))
	var masterBytes []byte
	var w, h int
	if decErr == nil {
		w, h = img.Bounds().Dx(), img.Bounds().Dy()
		if w > MasterLongSide || h > MasterLongSide {
			if w >= h {
				w, h = MasterLongSide, h*MasterLongSide/w
			} else {
				w, h = w*MasterLongSide/h, MasterLongSide
			}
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

	var collectionID *int64
	if in.CollectionKey != "" {
		var colID int64
		if s.db.ReadPool().QueryRowContext(ctx.Context, `SELECT id FROM image_collections WHERE key=?`, in.CollectionKey).Scan(&colID) == nil {
			collectionID = &colID
		}
	}
	title := in.Title
	if title == "" {
		title = in.FileName
	}
	if title == "" {
		title = "未命名图片"
	}
	var uploaderID *int64
	if ctx.Viewer != nil && ctx.Viewer.ID > 0 {
		uid := ctx.Viewer.ID
		uploaderID = &uid
	}
	now := ctx.Now().UTC().Format(time.RFC3339Nano)
	var rec Image
	if err := s.db.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if in.CheckCollectionAccess {
			allowed, err := canUploadCollection(txCtx, tx, ctx.Viewer, in.CollectionKey)
			if err != nil || !allowed {
				if err == nil {
					err = api.Forbidden()
				}
				return err
			}
			var id int64
			if err := tx.QueryRowContext(txCtx, "SELECT id FROM image_collections WHERE key=?", in.CollectionKey).Scan(&id); err != nil {
				return err
			}
			collectionID = &id
		}
		res, err := tx.ExecContext(txCtx, `INSERT INTO images (collection_id, title, file_name, file_size, width, height, uploader_id, created_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)`,
			collectionID, title, in.FileName, len(masterBytes), w, h, uploaderID, now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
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

func scanImage(r db.Scanner) (Image, error) {
	var img Image
	var colID, upID sql.NullInt64
	var at string
	err := r.Scan(&img.ID, &colID, &img.Title, &img.FileName, &img.FileSize, &img.Width, &img.Height, &upID, &at, &img.Version)
	img.CollectionID, img.UploaderID, img.CreatedAt = db.NullInt64(colID), db.NullInt64(upID), parseTime(at)
	return img, err
}

func (s *Service) GetImageByID(ctx context.Context, id int64) (*Image, error) {
	img, err := scanImage(s.db.ReadPool().QueryRowContext(ctx, `SELECT id, collection_id, title, file_name, file_size, width, height, uploader_id, created_at, version FROM images WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, api.NotFound("图片不存在")
	}
	if err != nil {
		return nil, errors.New("查询图片失败")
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
		if cw*th > ch*tw {
			cw = ch * tw / th
		} else {
			ch = cw * th / tw
		}
		x0, y0 := sb.Min.X+(sb.Dx()-cw)/2, sb.Min.Y+(sb.Dy()-ch)/2
		crop = image.Rect(x0, y0, x0+cw, y0+ch)
	} else {
		if sb.Dx()*th > sb.Dy()*tw {
			th = max(1, sb.Dy()*tw/sb.Dx())
		} else {
			tw = max(1, sb.Dx()*th/sb.Dy())
		}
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
		if json.Unmarshal(data, &files) == nil && s.mediaDir != "" {
			if absRoot, err := filepath.Abs(s.mediaDir); err == nil {
				for _, f := range files {
					if LegacyRenditionPath(f) && !filepath.IsAbs(f) {
						if full := filepath.Clean(filepath.Join(absRoot, filepath.FromSlash(f))); strings.HasPrefix(full, absRoot+string(filepath.Separator)) {
							_ = os.Remove(full)
						}
					}
				}
			}
		}
		_ = os.Remove(manifest)
	}
	_ = os.Remove(s.MasterPath(id))
	_ = os.RemoveAll(filepath.Join(s.mediaDir, "r", strconv.FormatInt(id, 10)))
}

func (s *Service) DeleteImage(ctx *app.Ctx, id int64) error {
	if err := s.db.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if err := requireImageManagement(txCtx, tx, ctx.Viewer, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(txCtx, `DELETE FROM images WHERE id=?`, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return api.NotFound("图片不存在")
		}
		if ctx.Viewer != nil {
			return audit.Record(txCtx, tx, ctx.Viewer.ID, "image.delete", "image", id, nil, ctx.Now())
		}
		return nil
	}); err != nil {
		return err
	}
	s.DeleteImageFiles(id)
	return nil
}

func (s *Service) RetireUnusedUserAvatar(ctx *app.Ctx, id int64) error {
	if ctx == nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID <= 0 {
		return api.Forbidden()
	}
	if id <= 0 {
		return nil
	}
	removed := false
	if err := s.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		res, err := tx.ExecContext(c, `DELETE FROM images WHERE id=? AND collection_id=(SELECT id FROM image_collections WHERE key='user_avatar')
			AND NOT EXISTS(SELECT 1 FROM users WHERE avatar_image_id=images.id) AND EXISTS(SELECT 1 FROM avatar_submissions WHERE image_id=images.id AND user_id=?)`, id, ctx.Viewer.ID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		removed = n == 1
		if removed {
			return audit.Record(c, tx, ctx.Viewer.ID, "image.delete", "image", id, map[string]any{"lifecycle": "user_avatar"}, ctx.Now())
		}
		return nil
	}); err != nil {
		return err
	}
	if removed {
		s.DeleteImageFiles(id)
	}
	return nil
}

func (s *Service) ListImages(ctx context.Context, collectionKey string, collectionID *int64, q string, page, pageSize int) ([]Image, int, error) {
	return s.listImages(ctx, collectionKey, collectionID, q, page, pageSize, false)
}

func (s *Service) listImages(ctx context.Context, collectionKey string, collectionID *int64, q string, page, pageSize int, contributedOnly bool) ([]Image, int, error) {
	if pageSize < 1 {
		pageSize = 48
	}
	page, pageSize = max(page, 1), min(pageSize, 100)
	var where []string
	var args []any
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
	wc := ""
	if len(where) > 0 {
		wc = "WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := s.db.ReadPool().QueryRowContext(ctx, "SELECT COUNT(*) FROM images "+wc, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := db.QueryAll(ctx, s.db.ReadPool(), scanImage, `SELECT id, collection_id, title, file_name, file_size, width, height, uploader_id, created_at, version FROM images `+wc+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	return items, total, err
}

func (s *Service) ListCollections(ctx context.Context) ([]Collection, error) {
	cols, err := db.QueryAll(ctx, s.db.ReadPool(), func(r db.Scanner) (Collection, error) {
		var c Collection
		var at string
		err := r.Scan(&c.ID, &c.Name, &c.Key, &at, &c.ParentID, &c.Version, &c.ImageCount)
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
			if l.Name == r.Name {
				return l.ID < r.ID
			}
			return l.Name < r.Name
		})
	}
	ordered, seen := make([]Collection, 0, len(cols)), map[int64]bool{}
	var visit func(Collection)
	visit = func(it Collection) {
		if !seen[it.ID] {
			seen[it.ID] = true
			ordered = append(ordered, it)
			for _, ch := range children[it.ID] {
				visit(ch)
			}
		}
	}
	for _, it := range children[0] {
		visit(it)
	}
	for _, it := range cols {
		visit(it)
	}
	return ordered, nil
}

func LoadPool(ctx context.Context, q db.DBTX, key string) ([]PoolImage, error) {
	return db.QueryAll(ctx, q, func(r db.Scanner) (PoolImage, error) {
		var it PoolImage
		return it, r.Scan(&it.ID, &it.Role)
	}, `WITH RECURSIVE pool(id,role,at_root) AS (
		SELECT id,'',1 FROM image_collections WHERE key=?
		UNION SELECT c.id,CASE WHEN p.at_root=1 THEN CASE c.name WHEN '坦克' THEN 'tank' WHEN '输出' THEN 'damage' WHEN '支援' THEN 'support' ELSE '' END ELSE p.role END,0
		FROM image_collections c JOIN pool p ON c.parent_id=p.id
	) SELECT i.id,p.role FROM images i JOIN pool p ON p.id=i.collection_id ORDER BY i.id`, key)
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
	if len(choices) == 0 {
		choices = pool
	}
	return PickCover(choices, id, 0)
}

func Banner(ctx context.Context, q db.DBTX, section string) (*int64, error) {
	col, ok := map[string]string{"news": "banner_news_id", "members": "banner_members_id", "tournaments": "banner_tournaments_id"}[section]
	if !ok {
		return nil, fmt.Errorf("未知栏目")
	}
	var id *int64
	return id, q.QueryRowContext(ctx, `SELECT `+col+` FROM site_settings WHERE id=1`).Scan(&id)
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
	b.WriteString("] as const\n\nexport type ImageSpec = (typeof IMAGE_SPECS)[number]\n")
	return b.String()
}
