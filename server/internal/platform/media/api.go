package media

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type Module struct {
	svc            *Service
	uploadResolver api.ViewerResolver
}

func NewModule(svc *Service) *Module                           { return &Module{svc: svc} }
func (m *Module) SetUploadResolver(resolve api.ViewerResolver) { m.uploadResolver = resolve }

type (
	idIn struct {
		ID api.ID `path:"id"`
	}
	okOut struct {
		Result string `json:"result"`
	}
	EditImageValues struct {
		Title        string `json:"title"`
		CollectionID *int64 `json:"collection_id"`
	}
	EditImageOut struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		Values  EditImageValues     `json:"values"`
		SavedAt string              `json:"saved_at"`
	}
	CollectionNameValues struct {
		Name string `json:"name"`
	}
	CollectionRenameOut struct {
		Version int64                `json:"version"`
		Saved   []string             `json:"saved"`
		Fields  map[string][]string  `json:"fields,omitempty"`
		Values  CollectionNameValues `json:"values"`
		SavedAt string               `json:"saved_at"`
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
	ListImagesOut struct {
		Items    []Image `json:"items"`
		Total    int     `json:"total"`
		Page     int     `json:"page"`
		PageSize int     `json:"page_size"`
	}
)

func collectionName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return "", api.InvalidFields(map[string][]string{"name": {"名称不能为空，且不超过255字"}})
	}
	return name, nil
}

func (m *Module) Routes(r *api.Registry) {
	imgNav := api.Nav("content", "images")
	api.Patch(r, "/api/admin/images/{id}", api.Cap("admin.enter"), m.editImage, imgNav, api.NoLimit("图片元信息自动保存由客户端防抖"))
	api.Post(r, "/api/admin/image-collections", api.Superuser, m.createCollection, imgNav, api.NoLimit("超级管理员创建集合"))
	api.Patch(r, "/api/admin/image-collections/{id}", api.Superuser, m.renameCollection, imgNav, api.NoLimit("集合名称自动保存由客户端防抖"))
	api.Delete(r, "/api/admin/image-collections/{id}", api.Superuser, m.deleteCollection, imgNav, api.NoLimit("超级管理员删除空集合"))

	api.Get(r, "/api/images/{id}", api.Public, func(ctx *app.Ctx, in idIn) (*Image, error) {
		image, err := m.svc.GetImageByID(ctx.Context, int64(in.ID))
		if err != nil || image == nil {
			if err == nil {
				err = api.NotFound("图片不存在")
			}
			return nil, err
		}
		if image.UploaderID != nil && ctx.Viewer != nil && ctx.Viewer.HasCap("images.manage") {
			err = m.svc.db.ReadPool().QueryRowContext(ctx.Context, "SELECT COALESCE((SELECT nickname FROM users WHERE id=?),'')", *image.UploaderID).Scan(&image.UploaderNickname)
		}
		return image, err
	})
	delHandler := func(ctx *app.Ctx, in idIn) (okOut, error) {
		return okOut{Result: "ok"}, m.svc.DeleteImage(ctx, int64(in.ID))
	}
	api.Delete(r, "/api/images/{id}", api.Cap("admin.enter"), delHandler, api.NoLimit("管理员删除图片无需限流"))
	api.Delete(r, "/api/admin/images/{id}", api.Cap("admin.enter"), delHandler, imgNav, api.NoLimit("图片管理删除"))
	api.Raw(r, http.MethodGet, "/media/r/{id}/{file}", nil, m.ServeThumbnailHTTP)

	api.Get(r, "/api/admin/images/{id}", api.Cap("admin.enter"), func(ctx *app.Ctx, in idIn) (*Image, error) {
		if ctx.Viewer == nil || ctx.Viewer.Disabled || (!ctx.Viewer.HasCap("images.manage") && !ctx.Viewer.HasCap("images.contribute")) {
			return nil, api.Forbidden()
		}
		q, args := `SELECT i.id,i.collection_id,i.title,i.file_name,i.file_size,i.width,i.height,i.uploader_id,i.created_at,i.version,COALESCE(u.nickname,'') FROM images i LEFT JOIN users u ON u.id=i.uploader_id WHERE i.id=?`, []any{int64(in.ID)}
		if !ctx.Viewer.HasCap("images.manage") {
			q, args = q+" AND i.uploader_id=? AND i.collection_id IN ("+contributedCollections+")", append(args, ctx.Viewer.ID)
		}
		img := &Image{CanChange: true, CanDelete: true}
		var stamp string
		err := m.svc.db.ReadPool().QueryRowContext(ctx.Context, q, args...).Scan(&img.ID, &img.CollectionID, &img.Title, &img.FileName, &img.FileSize, &img.Width, &img.Height, &img.UploaderID, &stamp, &img.Version, &img.UploaderNickname)
		if errors.Is(err, sql.ErrNoRows) {
			if ctx.Viewer.HasCap("images.manage") {
				return nil, api.NotFound("图片不存在")
			}
			return nil, api.Forbidden()
		}
		img.CreatedAt, _ = db.ParseUTC(stamp)
		return img, err
	}, imgNav)
	api.Get(r, "/api/admin/images", api.Cap("admin.enter"), func(ctx *app.Ctx, in ListImagesIn) (ListImagesOut, error) {
		if !ctx.Viewer.HasCap("images.manage") && !ctx.Viewer.HasCap("images.contribute") {
			return ListImagesOut{}, api.Forbidden()
		}
		items, total, err := m.svc.listImages(ctx.Context, in.CollectionKey, in.CollectionID, in.Q, in.Page, in.PageSize, !ctx.Viewer.HasCap("images.manage"))
		if err != nil {
			return ListImagesOut{}, err
		}
		for i := range items {
			ok := ctx.Viewer.HasCap("images.manage") || (items[i].UploaderID != nil && *items[i].UploaderID == ctx.Viewer.ID)
			items[i].CanChange, items[i].CanDelete = ok, ok
		}
		ps := in.PageSize
		if ps < 1 {
			ps = 48
		}
		return ListImagesOut{Items: items, Total: total, Page: max(in.Page, 1), PageSize: ps}, nil
	}, imgNav)
	api.Get(r, "/api/admin/image-collections", api.Cap("admin.enter"), func(ctx *app.Ctx, _ struct{}) (struct {
		Collections []Collection `json:"collections"`
	}, error) {
		if !ctx.Viewer.HasCap("images.manage") && !ctx.Viewer.HasCap("images.contribute") {
			return struct {
				Collections []Collection `json:"collections"`
			}{}, api.Forbidden()
		}
		cols, err := m.svc.ListCollections(ctx.Context)
		if err != nil {
			return struct {
				Collections []Collection `json:"collections"`
			}{}, err
		}
		vis := []Collection{}
		for _, c := range cols {
			ok, err := canUploadCollection(ctx.Context, m.svc.db.ReadPool(), ctx.Viewer, c.Key)
			if err != nil {
				return struct {
					Collections []Collection `json:"collections"`
				}{}, err
			}
			if !ctx.Viewer.HasCap("images.manage") && !ok {
				continue
			}
			c.CanUpload, c.CanAdd = ok, ctx.Viewer != nil && ctx.Viewer.Superuser
			c.CanChange = c.CanAdd && c.ParentID != nil
			c.CanDelete = c.CanChange && c.ImageCount == 0
			vis = append(vis, c)
		}
		return struct {
			Collections []Collection `json:"collections"`
		}{Collections: vis}, nil
	}, imgNav)
	api.Post(r, "/api/admin/images/upload", api.Cap("images.contribute"), func(ctx *app.Ctx, in UploadImageIn) (UploadImageOut, error) {
		ok, err := canUploadCollection(ctx.Context, m.svc.db.ReadPool(), ctx.Viewer, in.CollectionKey)
		if err != nil || !ok {
			if err == nil {
				err = api.Forbidden()
			}
			return UploadImageOut{}, err
		}
		s := strings.TrimSpace(in.DataURL)
		if strings.HasPrefix(s, "data:") {
			if parts := strings.SplitN(s, ",", 2); len(parts) == 2 {
				s = parts[1]
			}
		}
		raw, err := base64.StdEncoding.DecodeString(s)
		if err != nil || len(raw) == 0 {
			return UploadImageOut{}, api.Invalid("图片数据解析失败")
		}
		img, err := m.svc.Upload(ctx, UploadInput{Title: in.Title, FileName: in.FileName, CollectionKey: in.CollectionKey, CheckCollectionAccess: true, Reader: bytes.NewReader(raw), FileSize: int64(len(raw))})
		return UploadImageOut{Image: img}, err
	}, api.BodyLimit(16<<20), imgNav, api.NoLimit("上传图片"))
	api.Raw(r, http.MethodPost, "/api/admin/images/upload-file", nil, m.ServeUploadHTTP)
}

func (m *Module) editImage(ctx *app.Ctx, in struct {
	ID          api.ID         `path:"id"`
	BaseVersion int64          `json:"base_version"`
	Changes     map[string]any `json:"changes"`
}) (EditImageOut, error) {
	out := EditImageOut{Saved: []string{}, Fields: map[string][]string{}}
	err := m.svc.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		if err := requireImageManagement(c, tx, ctx.Viewer, int64(in.ID)); err != nil {
			return err
		}
		var ver int64
		if err := tx.QueryRowContext(c, "SELECT title, collection_id, version FROM images WHERE id=?", int64(in.ID)).Scan(&out.Values.Title, &out.Values.CollectionID, &ver); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return api.NotFound("图片不存在")
			}
			return err
		}
		if in.BaseVersion != ver {
			return &api.Error{Status: 409, Code: "stale", Message: "另一个人刚改过，已换成最新内容", Current: map[string]any{"version": ver, "values": out.Values}}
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
				if err != nil {
					return err
				}
				if !allowed {
					out.Fields[k] = []string{"你不能把图片放进这个集合"}
					continue
				}
				if id != nil {
					var found int
					if err := tx.QueryRowContext(c, "SELECT COUNT(*) FROM image_collections WHERE id=?", *id).Scan(&found); err != nil {
						return err
					}
					if found != 1 {
						out.Fields[k] = []string{"集合不存在"}
						continue
					}
				}
				out.Values.CollectionID, out.Saved = id, append(out.Saved, k)
			default:
				out.Fields[k] = []string{"这个字段不能修改"}
			}
		}
		out.Version, out.SavedAt = ver, ctx.Now().UTC().Format("2006-01-02T15:04:05.999999999Z07:00")
		if len(out.Saved) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(c, "UPDATE images SET title=?, collection_id=?, version=version+1 WHERE id=? AND version=?", out.Values.Title, out.Values.CollectionID, int64(in.ID), ver); err != nil {
			return err
		}
		out.Version++
		return audit.Record(c, tx, ctx.Viewer.ID, "image.update", "image", int64(in.ID), map[string]any{"saved": out.Saved}, ctx.Now())
	})
	return out, err
}

func (m *Module) createCollection(ctx *app.Ctx, in struct {
	Name     string `json:"name"`
	ParentID api.ID `json:"parent_id"`
}) (struct {
	Collection *Collection `json:"collection"`
}, error) {
	name, err := collectionName(in.Name)
	if err != nil {
		return struct {
			Collection *Collection `json:"collection"`
		}{}, err
	}
	pid := int64(in.ParentID)
	node := &Collection{Name: name, ParentID: &pid, Version: 1, CanAdd: true, CanChange: true, CanDelete: true, CreatedAt: ctx.Now().UTC()}
	err = m.svc.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		var parent int64
		if err := tx.QueryRowContext(c, "SELECT id FROM image_collections WHERE id=?", pid).Scan(&parent); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return api.InvalidFields(map[string][]string{"parent_id": {"上级集合不存在"}})
			}
			return err
		}
		var dup int
		if err := tx.QueryRowContext(c, "SELECT COUNT(*) FROM image_collections WHERE parent_id=? AND name=?", parent, name).Scan(&dup); err != nil {
			return err
		}
		if dup > 0 {
			return api.InvalidFields(map[string][]string{"name": {"同一级已经有这个名称的集合"}})
		}
		if err := tx.QueryRowContext(c, "SELECT COALESCE(MAX(id),0)+1 FROM image_collections").Scan(&node.ID); err != nil {
			return err
		}
		node.Key = fmt.Sprintf("collection_%d", node.ID)
		if _, err := tx.ExecContext(c, "INSERT INTO image_collections(id,name,key,parent_id,version,created_at) VALUES(?,?,?,?,1,?)", node.ID, name, node.Key, parent, node.CreatedAt.Format("2006-01-02T15:04:05.999999999Z07:00")); err != nil {
			return err
		}
		return audit.Record(c, tx, ctx.Viewer.ID, "collection.create", "image_collection", node.ID, map[string]any{"name": name, "parent_id": parent}, ctx.Now())
	})
	return struct {
		Collection *Collection `json:"collection"`
	}{Collection: node}, err
}

func (m *Module) renameCollection(ctx *app.Ctx, in struct {
	ID          api.ID         `path:"id"`
	BaseVersion int64          `json:"base_version"`
	Changes     map[string]any `json:"changes"`
}) (CollectionRenameOut, error) {
	out := CollectionRenameOut{Saved: []string{}, Fields: map[string][]string{}}
	err := m.svc.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		var parent *int64
		if err := tx.QueryRowContext(c, "SELECT name,parent_id,version FROM image_collections WHERE id=?", int64(in.ID)).Scan(&out.Values.Name, &parent, &out.Version); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return api.NotFound("集合不存在")
			}
			return err
		}
		if parent == nil {
			return api.Forbidden()
		}
		if in.BaseVersion != out.Version {
			return &api.Error{Status: 409, Code: "stale", Message: "集合刚被修改，已换成最新内容", Current: map[string]any{"version": out.Version, "values": out.Values}}
		}
		for k, v := range in.Changes {
			if k != "name" {
				out.Fields[k] = []string{"这个字段不能修改"}
				continue
			}
			raw, ok := v.(string)
			if !ok {
				out.Fields[k] = []string{"名称格式无效"}
				continue
			}
			name, err := collectionName(raw)
			if err != nil {
				out.Fields[k] = []string{"名称不能为空，且不超过255字"}
				continue
			}
			var dup int
			if err := tx.QueryRowContext(c, "SELECT COUNT(*) FROM image_collections WHERE parent_id=? AND name=? AND id<>?", *parent, name, int64(in.ID)).Scan(&dup); err != nil {
				return err
			}
			if dup > 0 {
				out.Fields[k] = []string{"同一级已经有这个名称的集合"}
				continue
			}
			out.Values.Name, out.Saved = name, append(out.Saved, k)
		}
		out.SavedAt = ctx.Now().UTC().Format("2006-01-02T15:04:05.999999999Z07:00")
		if len(out.Saved) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(c, "UPDATE image_collections SET name=?,version=version+1 WHERE id=? AND version=?", out.Values.Name, int64(in.ID), out.Version); err != nil {
			return err
		}
		out.Version++
		return audit.Record(c, tx, ctx.Viewer.ID, "collection.rename", "image_collection", int64(in.ID), map[string]any{"name": out.Values.Name}, ctx.Now())
	})
	return out, err
}

func (m *Module) deleteCollection(ctx *app.Ctx, in idIn) (okOut, error) {
	err := m.svc.db.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		var parent *int64
		if err := tx.QueryRowContext(c, "SELECT parent_id FROM image_collections WHERE id=?", int64(in.ID)).Scan(&parent); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return api.NotFound("集合不存在")
			}
			return err
		}
		if parent == nil {
			return api.Forbidden()
		}
		var images, children int
		if err := tx.QueryRowContext(c, "SELECT (SELECT COUNT(*) FROM images WHERE collection_id=?),(SELECT COUNT(*) FROM image_collections WHERE parent_id=?)", int64(in.ID), int64(in.ID)).Scan(&images, &children); err != nil {
			return err
		}
		if images > 0 || children > 0 {
			return api.InvalidFields(map[string][]string{"__all__": {"集合里还有图片或子集合，不能删除"}})
		}
		if _, err := tx.ExecContext(c, "DELETE FROM image_collections WHERE id=?", int64(in.ID)); err != nil {
			return err
		}
		return audit.Record(c, tx, ctx.Viewer.ID, "collection.delete", "image_collection", int64(in.ID), nil, ctx.Now())
	})
	return okOut{Result: "ok"}, err
}

func (m *Module) ServeThumbnailHTTP(w http.ResponseWriter, r *http.Request) {
	id, okID := api.ParseID(r.PathValue("id"))
	spec, okExt := strings.CutSuffix(r.PathValue("file"), ".webp")
	_, okSpec := AllowedSpecs[spec]
	if !okID || !okExt || !okSpec {
		http.NotFound(w, r)
		return
	}
	path, err := m.svc.RenderThumbnail(r.Context(), int64(id), spec)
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
	http.ServeFile(w, r, path)
}

func (m *Module) ServeUploadHTTP(w http.ResponseWriter, r *http.Request) {
	if m.uploadResolver == nil {
		http.Error(w, "上传暂时不可用", http.StatusServiceUnavailable)
		return
	}
	v := m.uploadResolver(r)
	if v == nil || v.Disabled {
		http.Error(w, "要先登录", http.StatusUnauthorized)
		return
	}
	if !v.HasCap("images.contribute") {
		http.Error(w, "没有权限", http.StatusForbidden)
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
	ok, err := canUploadCollection(r.Context(), m.svc.db.ReadPool(), v, colKey)
	if err != nil {
		http.Error(w, "上传暂时不可用", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "没有权限", http.StatusForbidden)
		return
	}
	img, err := m.svc.Upload(&app.Ctx{Context: r.Context(), Viewer: v}, UploadInput{
		Title: r.FormValue("title"), FileName: header.Filename, CollectionKey: colKey,
		CheckCollectionAccess: true, Reader: file, FileSize: header.Size,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(UploadImageOut{Image: img})
}
