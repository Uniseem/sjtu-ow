package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/apikeys"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/backoffice"
	"github.com/Uniseem/sjtu-ow/server/internal/content"
	"github.com/Uniseem/sjtu-ow/server/internal/mcp"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/crypto"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/jobs"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/markdown"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/Uniseem/sjtu-ow/server/internal/tournaments"
	_ "modernc.org/sqlite"
)

type Config struct {
	SiteURL, SigningKey, FieldEncryptionKey, BackupEncryptionKey string
	DataDir, MediaDir, AssetsDir, APIInternalURL                 string
	TrustedProxies                                               []*net.IPNet
	EmailAllowlist                                               []string
	TestEnvironment, Prod                                        bool
}

func loadConfig(getenv func(string) string) (*Config, error) {
	c := &Config{}
	var missing []string
	need := func(name string) string {
		v := strings.TrimSpace(getenv(name))
		if v == "" {
			missing = append(missing, name)
		}
		return v
	}
	siteURL := need("SITE_URL")
	c.SigningKey, c.FieldEncryptionKey = need("SIGNING_KEY"), need("FIELD_ENCRYPTION_KEY")
	if len(missing) > 0 {
		return nil, fmt.Errorf("缺必填环境变量：%s", strings.Join(missing, "、"))
	}
	u, err := url.Parse(siteURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("SITE_URL 得是 http(s):// 开头的完整地址，现在是 %q", siteURL)
	}
	c.SiteURL = siteURL
	c.Prod = strings.EqualFold(strings.TrimSpace(getenv("SJTUOW_ENV")), "prod")
	if c.Prod {
		for _, kv := range [][2]string{{"SIGNING_KEY", c.SigningKey}, {"FIELD_ENCRYPTION_KEY", c.FieldEncryptionKey}} {
			if len(kv[1]) < 32 {
				return nil, fmt.Errorf("生产环境（SJTUOW_ENV=prod）的 %s 太短（%d 字符），至少 32", kv[0], len(kv[1]))
			}
		}
	}
	def := func(k, d string) string {
		v := strings.TrimSpace(getenv(k))
		return api.If(v != "", v, d)
	}
	list := func(k string) (out []string) {
		for _, it := range strings.Split(strings.TrimSpace(getenv(k)), ",") {
			if it = strings.TrimSpace(it); it != "" {
				out = append(out, it)
			}
		}
		return out
	}
	c.BackupEncryptionKey, c.APIInternalURL = strings.TrimSpace(getenv("BACKUP_ENCRYPTION_KEY")), strings.TrimSpace(getenv("API_INTERNAL_URL"))
	c.DataDir, c.MediaDir, c.AssetsDir = def("DATA_DIR", "data"), def("MEDIA_DIR", "media"), def("ASSETS_DIR", "assets")
	for _, cidr := range list("TRUSTED_PROXIES") {
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES 里的 %q 不是合法网段", cidr)
		}
		c.TrustedProxies = append(c.TrustedProxies, n)
	}
	c.EmailAllowlist, c.TestEnvironment = list("EMAIL_ALLOWLIST"), strings.Contains(",1,true,yes,on,", ","+strings.ToLower(strings.TrimSpace(getenv("TEST_ENVIRONMENT")))+",")
	return c, nil
}

func main() {
	cmds := map[string]func() error{
		"migrate": runMigrate, "serve": runServe, "worker": runWorker, "apigen": runApigen, "verify-email": runVerifyEmail,
		"backup": runBackup, "restore": runRestore, "admin-key": runAdminKey, "bootstrap": runBootstrap, "reconcile": runReconcile, "seed": runSeed, "session": runSession,
	}
	if len(os.Args) < 2 || cmds[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "用法：sjtuow <migrate|serve|worker|apigen|verify-email|backup|restore|admin-key|bootstrap|reconcile|seed|session>")
		os.Exit(2)
	}
	if err := cmds[os.Args[1]](); err != nil {
		fmt.Fprintln(os.Stderr, "sjtuow:", err)
		os.Exit(1)
	}
}

type stack struct {
	d                                    *db.DB
	mediaDir, dataDir, siteURL, fieldKey string
	testEnv                              bool
	resolve                              api.ViewerResolver
	acct                                 *accounts.Service
	content                              *content.Service
	media                                *media.Service
	tournaments                          *tournaments.Service
	keys                                 *apikeys.Service
	mcp                                  *mcp.Server
}

func (st stack) registry() *api.Registry {
	reg := &api.Registry{}
	accounts.NewModule(st.acct).Routes(reg)
	apikeys.NewModule(st.keys).Routes(reg)
	if st.mcp != nil {
		st.mcp.Routes(reg)
	}
	cm := content.NewModule(st.content)
	cm.SetPreviewResolver(st.resolve)
	cm.SetPreviewStylesheet("/static/css/reader.css")
	cm.Routes(reg)
	mm := media.NewModule(st.media)
	mm.SetUploadResolver(st.resolve)
	mm.Routes(reg)
	tournaments.NewModule(st.tournaments).Routes(reg)
	admin := backoffice.NewService(st.d, reg).WithSiteURL(st.siteURL).WithFieldKey(st.fieldKey).WithTestEnvironment(st.testEnv)
	if st.dataDir != "" {
		admin.SetBackupStatusReader(backupStatusReader(filepath.Join(st.dataDir, "backups")))
	}
	bm := backoffice.NewModule(admin)
	bm.SetViewerResolver(st.resolve)
	bm.Routes(reg)
	return reg
}
func withDB(fn func(*Config, *db.DB) error) error {
	cfg, err := loadConfig(os.Getenv)
	if err != nil || os.MkdirAll(cfg.DataDir, 0o755) != nil {
		return api.ErrOr(err, fmt.Errorf("建数据目录 %s 失败", api.If(cfg != nil, cfg.DataDir, "")))
	}
	d, err := db.Open(filepath.Join(cfg.DataDir, "sjtuow.sqlite3"), api.If(cfg.Prod, db.DefaultProd(), db.DefaultDev()))
	if err != nil {
		return err
	}
	defer d.Close()
	if err := db.Migrate(context.Background(), d); err != nil {
		return err
	}
	return fn(cfg, d)
}
func runMigrate() error {
	return withDB(func(cfg *Config, d *db.DB) error {
		v, err := db.Version(context.Background(), d)
		if err == nil {
			fmt.Printf("迁移完成：%s 现在在版本 %d\n", filepath.Join(cfg.DataDir, "sjtuow.sqlite3"), v)
		}
		return err
	})
}
func runServe() error {
	return withDB(func(cfg *Config, d *db.DB) error {
		acct := accounts.NewService(d, nil, cfg.SiteURL, auth.NewStore(d, nil), api.NewLimiter(d, nil))
		accounts.EnableLiveQuoteRefresh(!cfg.TestEnvironment)
		if err := acct.ConfigureOIDC(context.Background(), os.Getenv("OIDC_ISSUER"), os.Getenv("OIDC_CLIENT_ID"), os.Getenv("OIDC_CLIENT_SECRET")); err != nil {
			return err
		}
		cnt, med := content.NewService(content.NewStore(d), cfg.SiteURL).WithTestEnvironment(cfg.TestEnvironment), media.NewService(d, cfg.DataDir, cfg.MediaDir)
		acct.SetMedia(med)
		trn := tournaments.NewService(d, cfg.SiteURL).WithSigningKey(cfg.SigningKey)
		trn.SetViewerBuilder(acct.BuildViewer)
		store := auth.NewStore(d, nil)
		keys := apikeys.NewService(d, nil, apikeys.AdminFile(os.Getenv, cfg.DataDir), acct.BuildViewer)
		resolve := func(r *http.Request) *app.Viewer {
			// 335: an API key (personal or the admin key file) speaks for
			// the request; the session cookie is then not looked at.
			if v, ok := keys.Resolve(r); ok {
				return v
			}
			if c, err := r.Cookie(auth.CookieName); err == nil {
				if s, err := store.Lookup(r.Context(), c.Value); err == nil && s != nil {
					v, _ := acct.BuildViewer(r.Context(), s.UserID)
					return v
				}
			}
			return nil
		}
		st := stack{
			d: d, mediaDir: cfg.MediaDir, dataDir: cfg.DataDir, siteURL: cfg.SiteURL, fieldKey: cfg.FieldEncryptionKey, testEnv: cfg.TestEnvironment, resolve: resolve,
			acct: acct, content: cnt, media: med, tournaments: trn, keys: keys,
			// 336: the MCP endpoint lists and calls the routes registered here.
			mcp: mcp.New(resolve, "336"),
		}
		reg := st.registry()
		st.mcp.Bind(reg)
		acct.OIDCRoutes(reg)
		h := api.ServeMux(d, cfg.DataDir, reg, resolve, api.WithTrustedProxies(cfg.TrustedProxies), api.WithLimiter(api.NewLimiter(d, nil)), api.WithIdempotency(api.NewIdemStore(d, nil)), api.WithSecureCookies(cfg.Prod))
		st.mcp.SetDispatcher(h)
		addr := api.If(os.Getenv("SJTUOW_HTTP_ADDR") != "", os.Getenv("SJTUOW_HTTP_ADDR"), ":8080")
		fmt.Printf("监听 %s\n", addr)
		return http.ListenAndServe(addr, h)
	})
}
func runWorker() error {
	return withDB(func(cfg *Config, d *db.DB) error {
		w, bo := jobs.New(d, nil), backoffice.NewService(d, nil).WithSiteURL(cfg.SiteURL).WithFieldKey(cfg.FieldEncryptionKey)
		w.Handle(mail.KindLetter, mail.DynamicHandler(func(ctx context.Context) (mail.SMTP, error) { return bo.MailConfig(ctx, smtpFrom(cfg)) }))
		acct, trn, cnt := accounts.NewService(d, nil, cfg.SiteURL, auth.NewStore(d, nil), nil), tournaments.NewService(d, cfg.SiteURL), content.NewService(content.NewStore(d), cfg.SiteURL)
		trn.SetViewerBuilder(acct.BuildViewer)
		w.OnSchedule(jobs.SchedPublish, func(ctx context.Context, _ *db.DB, now time.Time) error {
			if err := cnt.CheckScheduledWorker(ctx, now); err != nil {
				return fmt.Errorf("定时发布：%w", err)
			}
			_, err := trn.SendDueReminders(ctx, now)
			return api.If(err != nil, fmt.Errorf("活动提醒：%w", err), nil)
		})
		w.OnSchedule(jobs.SchedCleanup, func(ctx context.Context, _ *db.DB, now time.Time) error {
			_, err := acct.CleanupCodeFlows(ctx, now)
			return err
		})
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return w.Run(ctx, 0)
	})
}
func runApigen() error {
	dir := api.If(os.Getenv("SJTUOW_APIGEN_DIR") != "", os.Getenv("SJTUOW_APIGEN_DIR"), filepath.Join("..", "web", "packages", "api", "src", "gen"))
	reg := stack{
		acct: accounts.NewService(nil, nil, "", nil, nil), content: content.NewService(content.NewStore(nil), ""),
		media: media.NewService(nil, "", ""), tournaments: tournaments.NewService(nil, ""),
	}.registry()
	var err error
	docPath := filepath.Join(findRepoRoot(), "docs", "api-reference.md")
	db.Run(&err, func() error { return writeTS(dir, reg) })
	db.Run(&err, func() error { return os.WriteFile(filepath.Join(dir, "specs.ts"), []byte(media.SpecsTS()), 0o644) })
	db.Run(&err, func() error {
		return errors.Join(os.MkdirAll(filepath.Dir(docPath), 0o755), os.WriteFile(docPath, []byte(renderMarkdown(reg)), 0o644))
	})
	if err == nil {
		fmt.Printf("API 客户端代码与参考手册生成完成：%s\n", docPath)
	}
	return err
}
func smtpFrom(cfg *Config) mail.SMTP {
	port, _ := strconv.Atoi(os.Getenv("SMTP_PORT"))
	return mail.SMTP{Host: os.Getenv("SMTP_HOST"), Port: api.If(port > 0, port, 587), Username: os.Getenv("SMTP_USER"), Password: os.Getenv("SMTP_PASSWORD"), FromName: "SJTU-OW", FromAddr: os.Getenv("SMTP_FROM"), Security: os.Getenv("SMTP_SECURITY"), Prefix: mail.DefaultPrefix, Allowlist: cfg.EmailAllowlist}
}
func runSession() error {
	if len(os.Args) < 3 {
		return fmt.Errorf("用法：sjtuow session <邮箱>")
	}
	return withDB(func(_ *Config, d *db.DB) error {
		var id int64
		if err := d.ReadPool().QueryRowContext(context.Background(), `SELECT id FROM users WHERE email_norm = lower(?)`, os.Args[2]).Scan(&id); err != nil {
			return fmt.Errorf("找不到邮箱是 %s 的用户", os.Args[2])
		}
		tok, err := auth.NewStore(d, nil).Create(context.Background(), id)
		if err == nil {
			fmt.Println(tok)
		}
		return err
	})
}
func runVerifyEmail() error {
	if len(os.Args) < 3 {
		return fmt.Errorf("用法：sjtuow verify-email <email>")
	}
	return withDB(func(cfg *Config, d *db.DB) error {
		if err := accounts.NewService(d, nil, cfg.SiteURL, nil, nil).VerifyUserEmailDirectly(context.Background(), os.Args[2]); err != nil {
			return err
		}
		fmt.Printf("用户 %s 邮箱已标记为已验证。\n", os.Args[2])
		return nil
	})
}
func runBackup() error {
	return withDB(func(cfg *Config, d *db.DB) error {
		fs := flag.NewFlagSet("backup", flag.ContinueOnError)
		noUpload, outPath := fs.Bool("no-upload", false, "跳过本次异地上传"), fs.String("out", "", "输出备份文件路径")
		if err := fs.Parse(os.Args[2:]); err != nil {
			return err
		}
		target := api.If(*outPath != "", *outPath, filepath.Join(cfg.DataDir, "backups", fmt.Sprintf("sjtuow-%s.tar.gz", time.Now().UTC().Format("20060102-150405"))))
		m, err := Backup(context.Background(), d, BackupOptions{DataDir: cfg.DataDir, MediaDir: cfg.MediaDir, OutPath: target})
		if err != nil || target == "-" {
			return err
		}
		fmt.Printf("备份完成：%s (大小: %d 字节, 媒体文件: %d 个, 库校验和: %s)\n", target, m.DatabaseSize, m.MediaFilesCount, m.DatabaseChecksum)
		scfg, enabled, ret, err := backoffice.NewService(d, nil).WithFieldKey(cfg.FieldEncryptionKey).StorageConfig(context.Background())
		if err != nil {
			return fmt.Errorf("本地备份已生成，读取异地设置失败：%w", err)
		}
		st, err := CompleteBackup(context.Background(), OffsiteOptions{ArchivePath: target, EncryptionKey: cfg.BackupEncryptionKey, Config: scfg, Enabled: enabled, Skip: *noUpload, RetentionDays: ret})
		if err == nil && st.PruneWarning != "" {
			fmt.Fprintf(os.Stderr, "备份清理警告：%s\n", st.PruneWarning)
		}
		return err
	})
}
func runRestore() error {
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	yes, arch := fs.Bool("yes", false, "确认真正恢复替换现有数据"), fs.String("archive", "", "备份归档文件路径")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}
	p := api.If(*arch != "", *arch, fs.Arg(0))
	if p == "" {
		return fmt.Errorf("用法：sjtuow restore <archive.tar.gz> [--yes]")
	}
	res, err := Restore(context.Background(), RestoreOptions{ArchivePath: p, DataDir: cfg.DataDir, MediaDir: cfg.MediaDir, Apply: *yes})
	if err == nil {
		fmt.Println(api.If(res.DryRun, fmt.Sprintf("演练成功：归档完整有效 (数据库校验和: %s, 媒体文件: %d 个)。未执行任何替换。", res.Manifest.DatabaseChecksum, res.Manifest.MediaFilesCount), fmt.Sprintf("恢复完成：已还原至 %s (数据库校验和: %s, 恢复文件: %d 个)", cfg.DataDir, res.Manifest.DatabaseChecksum, res.FilesRestored)))
	}
	return err
}

// admin-key writes the deployment's admin key file (design-next 335): the
// only way to manage the site. Run it on the server; the key is printed once.
func runAdminKey() error {
	fs := flag.NewFlagSet("admin-key", flag.ContinueOnError)
	rotate, file := fs.Bool("rotate", false, "换一把新的（旧的立即失效）"), fs.String("file", "", "密钥文件路径（默认 ADMIN_API_KEY_FILE 或数据目录下 admin-api-key）")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}
	path := strings.TrimSpace(*file)
	if path == "" {
		cfg, err := loadConfig(os.Getenv)
		if err != nil {
			return err
		}
		path = apikeys.AdminFile(os.Getenv, cfg.DataDir)
	}
	key, err := apikeys.WriteAdminKey(path, *rotate)
	if err != nil {
		return err
	}
	fmt.Printf("管理密钥已写入 %s（权限 600）。只显示这一次：\n%s\n用法：Authorization: Bearer <管理密钥>\n", path, key)
	return nil
}

// bootstrap gives a fresh database the skeleton the site needs (336): the
// news column, the four news categories and the about/terms/privacy pages
// with empty bodies, to be filled with the admin key. It only adds what is
// missing, so running it again changes nothing.
func runBootstrap() error {
	return withDB(func(_ *Config, d *db.DB) error {
		added, err := Bootstrap(context.Background(), d, time.Now().UTC())
		if err == nil {
			fmt.Printf("骨架就绪：新增 %d 项（已有的不动）。\n", added)
		}
		return err
	})
}

var bootstrapSitePageBodies = map[string]string{
	"about": strings.TrimSpace(`
## 前后端架构

本站采用轻量前后端分层与单一类型契约驱动架构。前台由 Vue 3、TypeScript 与 Tailwind CSS v4 构建，通过 Node.js 服务端渲染（SSR）直出首屏 HTML 与 SEO 元信息，并在浏览器端完成水合与路由切换；写作与密钥管理工作台（` + "`/admin/`" + `）作为独立单页应用分发。后端采用 Go 1.26 模块化单体服务，统一承载业务 REST 接口、无状态 MCP Streamable HTTP 端点（` + "`/api/mcp`" + `）以及同二进制 ` + "`worker`" + ` 后台调度进程；前后端接口类型与调用客户端由 ` + "`sjtuow apigen`" + ` 从后端接口注册表自动生成。

边缘入口由 Caddy 反向代理网关统一承载，负责指纹静态资源强缓存、前后台路由分流与接口透传。数据层使用开启 WAL 模式的 SQLite 数据库，通过 ` + "`WriteTx`" + ` 单写连接串行化写事务，配合多读连接池与写代数感知热点缓存支撑并发读取；用户上传图像在本地持久化媒体卷内完成安全解码与多尺寸 WebP 转码。

![SJTU-OW 前后端整体架构图](/assets/ow/about/arch-fullstack.webp)

## 网络配备

源站部署于美国西海岸（洛杉矶）云主机，应用组件运行于本机回环（` + "`127.0.0.1`" + `）隔离的 Docker Compose 容器组内，业务容器端口不直接暴露于公网，统一由宿主机 443 端口 TLS 边界网关终止回源加密连接并自动续期证书。

公网访问采用多级 CNAME 调度与境内外智能 DNS 分流解析架构。社区主域名 ` + "`sjtu.ow-shanghaiuniversity.com`" + ` 经优选分流 CNAME 层衔接多线路权威解析域 ` + "`sjtu-ow.syntrofic.com`" + `，依据访客递归 DNS 出口归属地分区应答：中国大陆默认线路由境内优化边缘反向代理节点就近接入，在境内完成 TLS 握手与静态缓存后经加密长连接回源；海外及港澳台线路由 Cloudflare 全球 Anycast 边缘节点（Custom Hostname）就近接入并经严格证书校验（Full Strict）回源。

![SJTU-OW 部署拓扑与境内外 DNS 智能分流图](/assets/ow/about/arch-network.webp)

## 站点功能

SJTU-OW 为上海交通大学《守望先锋》校园玩家社区网站，提供以下功能模块：

- **赛事与活动报名**：发布校内水友赛、娱乐赛、观赛活动与高校联赛选拔日程，支持绑定完整战网 ID 或填写联系方式的注册成员在线完成个人报名与名单查询。
- **开放式资讯与攻略发布**：设有公告、战报、攻略与暴雪官方四个栏目；已验证账号均可直接在后台使用 Markdown 编辑器撰写并发布文章，不设人工审稿流程。
- **代表战队与教练组名录**：按代表战队与教练组分类展示社区阵容编制、职责构成、三位置竞技段位、选手宣言与常用英雄信息。
- **成员名片与隐私控制**：支持自定义头像、英雄横幅名片、0 至 3 位常用英雄、多组战网游戏 ID 与三位置竞技段位，段位与联系方式均提供独立公开开关。
- **多渠道登录与数据自主**：支持微信、Google、GitHub 第三方授权登录与电子邮箱验证码注册，提供个人数据 JSON 全量自助导出与账号永久注销功能。
- **个人 API 密钥与 MCP 接口**：支持成员签发个人 API 密钥（` + "`owk_*`" + `），通过标准 MCP Streamable HTTP 协议（` + "`/api/mcp`" + `）调用与本人网页权限一致的工具集；全站不设网页管理员账号，站务维护仅由部署机本地管理密钥鉴权执行。
- **字体与排印**：全站界面中英文与数字排印统一使用未修改的 HarmonyOS Sans 开源字体文件（遵循 HarmonyOS Sans Fonts License Agreement 原样嵌入分发）。
`),
	"terms": strings.TrimSpace(`
欢迎访问并使用 SJTU-OW 社区网站（以下简称「本站」）。注册账号、使用第三方账号登录或使用本站服务，即表示你已阅读、理解并同意遵守本《用户协议》。

## 一、服务性质与适用范围

1. 本站为学生玩家自发维护的非营利游戏同好社区，面向上海交通大学在校师生、校友及受邀友校《守望先锋》爱好者提供活动报名、文章交流与成员展示服务。
2. 本站非上海交通大学官方网站，亦非暴雪娱乐或其授权运营商的官方平台。站内使用的《守望先锋》英雄形象、段位图标与相关美术素材版权均归暴雪娱乐所有。

## 二、账号注册、登录与使用安全

1. 你可通过微信、Google、GitHub 第三方授权登录，或使用本人有效电子邮箱完成验证码注册。
2. 请妥善保管你的账号密码及在后台生成的个人 API 密钥（` + "`owk_*`" + `）。因个人保管不当造成的账号操作后果由本人承担。
3. 请使用真实、合法的个人资料，不得冒用他人身份、昵称或战网游戏 ID。

## 三、社区内容与行为规范

在使用本站（包括但不限于设置昵称、头像、个人宣言、绑定游戏 ID 及发表文章）时，你同意遵守相关法律法规及以下社区准则：

1. **友善与尊重**：尊重每一位队友、对手与社区成员，不发布侮辱、诽谤、歧视、引战、人肉搜索或骚扰他人的内容。
2. **公平竞技**：严禁宣传、售卖或分享游戏外挂、脚本、作弊工具、恶意炸鱼及违规代练信息。
3. **合法合规**：严禁上传或发布含有违法违规、色情低俗、暴力血腥、赌博诈骗、商业广告刷屏或侵犯他人知识产权、肖像权与隐私权的内容。

## 四、活动报名与守约

1. 报名本站活动或赛事时，你需至少绑定一个包含 ` + "`#数字`" + ` 后缀的完整游戏 ID，或填写至少一种有效联系方式，以便活动组织者建联与编排对阵。
2. 报名成功后如因故无法按时参加，请在报名截止时间前前往「我的报名与账号」或活动详情页主动取消报名，避免影响其他参与成员的赛程安排。

## 五、知识产权与免责声明

1. 你在本站发表的原创文章著作权归你本人所有；发布即视为授予本站非独占、免费的站内展示与归档传播许可。
2. 本站按「现状」尽力提供稳定服务，但不对因网络波动、服务器维护或不可抗力导致的服务中断作商业担保。

## 六、违规处理与账号终止

1. 若你发布的内容或使用的头像违反本协议，站务管理有权依法依规予以撤下或限制相关功能，严重违规者将被停用账号。
2. 你有权随时在「我的报名与账号」页面导出个人数据，或自助申请永久注销账号。
`),
	"privacy": strings.TrimSpace(`
SJTU-OW 重视并尊重每一位社区成员的个人隐私。本《隐私政策》以清晰易懂的方式说明我们如何收集、使用、展示与保护你的个人信息，以及你所享有的自主控制权。

## 一、我们收集哪些信息

我们遵循「最小必要」原则，仅收集维持社区功能所必需的信息：

1. **账号身份信息**
   - **邮箱注册**：你填写的电子邮箱地址、经 Argon2id 单向高强度哈希后的密码摘要、昵称及是否来自上海交通大学的标记。
   - **第三方快捷登录（微信 / Google / GitHub）**：由统一身份认证服务返回并经数字签名校验的发行方与唯一主体标识（` + "`issuer` / `subject`" + `）、显示名称及已验证邮箱（如有）。我们不会也无法获取你在第三方平台的密码。
2. **你自愿选填的社区资料**
   - 自定义头像图片、名片背景、个人宣言、常用位置、绑定的游戏 ID 与各位置竞技段位。
   - **联系方式（QQ、微信、手机号或其他）**：**完全选填，绝不强制要求**。仅在你希望对外公开交友或需要凭联系方式报名活动时由你自愿填写。
3. **安全与防滥用记录**
   - 登录会话令牌摘要、必要的访问频率限制计数（如防范密码与验证码暴力破解）及管理操作审计日志。

## 二、信息的展示范围与你的自主开关

你可以随时在「个人中心」自主决定哪些信息对外可见：

1. **社区公开名片**：你的昵称、头像、名片背景、个人宣言、常用位置及已绑定游戏 ID 会在成员墙与你的个人主页展示。
2. **竞技段位公开控制**：在个人资料中勾选「公开展示我的段位」后，你已填写的各位置段位将在成员名片与个人主页公开展示；取消勾选后对外立即隐藏。
3. **联系方式公开控制**：默认**不对外公开**。仅当你主动勾选「公开展示我的联系方式」时，才会在你的个人主页显示；报名活动时，活动组织者仅在赛事联络范围内查看必要联络信息。
4. **电子邮箱**：仅用于账号登录、验证码校验与你参与的活动通知，不会在任何公开页面向访客或其他普通成员展示。

## 三、Cookie 与本地存储（Local Storage）使用说明

正如主流互联网服务一样，本站使用 Cookie 与浏览器本地存储保障核心体验，且**不使用任何跨站广告追踪或第三方画像分析插件**：

1. **严格必要 Cookie（始终启用）**：用于保持登录会话（` + "`HttpOnly`" + `、` + "`Secure`" + `、` + "`SameSite`" + `）、跨站请求伪造（CSRF）防护、邮箱验证码安全流程，以及记录你的 Cookie 确认状态。没有这些 Cookie，登录与账号安全功能将无法运作。
2. **功能偏好存储（可选）**：用于记住你的界面交互与显示偏好。
3. **体验与运行统计（可选）**：仅用于匿名评估页面可用性与加载体验，不关联广告商。

你可以随时通过首次访问时的底部 Cookie 确认栏，或点击网站页脚的「Cookie 设置」查看与更改你的偏好选择。

## 四、数据安全保护

1. 全站通信强制启用 HTTPS / TLS 加密传输，页面启用严格的内容安全策略（CSP）。
2. 用户密码采用 Argon2id 单向哈希存储，系统发信等业务凭据采用对称加密存储，任何人均无法查看明文密码。
3. 我们不会向任何第三方广告商、数据经纪商出售、出租或交易你的个人信息。

## 五、你的权利：随时查阅、导出与永久注销

你对自己的账号数据拥有完整控制权，无需人工审批即可在「个人中心 → 我的报名与账号」自助完成：

1. **更正与删除单项信息**：随时修改昵称、撤回公开段位/联系方式开关、恢复默认头像或删除已绑定的游戏 ID 与联系方式。
2. **可携带数据导出**：点击「导出我的个人信息」，一键下载包含你账号资料、游戏 ID、联系方式与分组记录的完整 JSON 文件。
3. **永久注销账号**：执行「注销账号」后，系统将立即删除你的邮箱、第三方登录绑定、游戏 ID、联系方式、自定义头像图片并使全部登录会话与 API 密钥失效，原账号昵称脱敏为「已注销用户」且不可恢复。
`),
}

// Bootstrap is runBootstrap's work, returning how many rows it added.
func Bootstrap(ctx context.Context, d *db.DB, now time.Time) (int64, error) {
	ts := db.FormatUTC(now)
	var added int64
	err := d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		run := func(q string, args ...any) error {
			res, err := tx.ExecContext(c, q, args...)
			if err == nil {
				var n int64
				n, err = res.RowsAffected()
				added += n
			}
			return err
		}
		pages := []struct{ kind, slug, title string }{{"news_index", "news", "新闻"}, {"site_page", "about", "关于站点"}, {"site_page", "terms", "用户协议"}, {"site_page", "privacy", "隐私政策"}}
		for _, p := range pages {
			if err := run(`INSERT INTO pages (kind,slug,title,live,is_public,search_public,first_published_at,last_published_at,created_at,updated_at) VALUES (?,?,?,1,1,1,?,?,?,?) ON CONFLICT(kind,slug) DO NOTHING`, p.kind, p.slug, p.title, ts, ts, ts, ts); err != nil {
				return err
			}
			if p.kind == "news_index" {
				if err := run(`INSERT INTO news_index (page_id,intro) SELECT id,'' FROM pages WHERE kind=? AND slug=? ON CONFLICT(page_id) DO NOTHING`, p.kind, p.slug); err != nil {
					return err
				}
			} else {
				md := bootstrapSitePageBodies[p.slug]
				rendered, plain, _, _, _, rErr := markdown.Facts(md, "https://sjtu.ow-shanghaiuniversity.com", nil)
				if rErr != nil {
					return rErr
				}
				if err := run(`INSERT INTO site_pages (page_id,body_md,body_html,body_plain) SELECT id,?,?,? FROM pages WHERE kind=? AND slug=? ON CONFLICT(page_id) DO NOTHING`, md, rendered, plain, p.kind, p.slug); err != nil {
					return err
				}
			}
		}
		for i, cat := range [][2]string{{"公告", "notice"}, {"战报", "reports"}, {"攻略", "guides"}, {"暴雪官方", "blizzard"}} {
			if err := run(`INSERT INTO article_categories (name,slug,sort_order,allow_submission,created_at,updated_at) VALUES (?,?,?,1,?,?) ON CONFLICT DO NOTHING`, cat[0], cat[1], i+1, ts, ts); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(c, `UPDATE site_settings SET site_description=? WHERE id=1 AND TRIM(site_description)=''`, "SJTU-OW（上海交通大学守望先锋社区 / 上海交大守望先锋社团）是上海交大《守望先锋》（Overwatch）玩家交流与高校电竞活动平台，汇集交大守望先锋校队战队、教练组、水友赛与高校联赛活动报名、成员名片展示、官方版本资讯与实战攻略。"); err != nil {
			return err
		}
		return nil
	})
	return added, err
}
func runReconcile() error {
	return withDB(func(_ *Config, d *db.DB) error {
		res, err := Reconcile(context.Background(), d)
		if err != nil {
			return err
		}
		fmt.Print(res.FormatReport())
		return api.If(!res.IntegrityOK || !res.FKCheckOK, fmt.Errorf("数据库一致性检查未通过"), nil)
	})
}
func findRepoRoot() string {
	for dir, err := os.Getwd(); err == nil; {
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		if p := filepath.Dir(dir); p == dir {
			break
		} else {
			dir = p
		}
	}
	return "."
}
func runSeed() error {
	return withDB(func(_ *Config, d *db.DB) error {
		ctx, now := context.Background(), time.Now().UTC()
		nowStr, tomorrowStr := db.FormatUTC(now), db.FormatUTC(now.Add(24*time.Hour))
		if err := d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
			st := tx.Step(ctx)
			st.Exec(`UPDATE site_settings SET founded_on='2020-09-01T00:00:00Z',qq_group_url='https://qm.qq.com/test' WHERE id=1`)
			passHash := "$argon2id$v=19$m=65536,t=1,p=4$c29tZXNhbHQ$abcdefg"
			for _, u := range []struct {
				id          int64
				email, nick string
				admin       int
			}{{1, "member@screens.test", "星野", 0}, {2, "captain@screens.test", "苍穹", 0}, {3, "mate@screens.test", "白露", 0}, {4, "officer@screens.test", "社区站长", 1}} {
				st.Exec(`INSERT INTO users (id,email,email_norm,nickname,password_hash,is_sjtu,email_verified_at,agreed_terms_at,agreed_cross_border_at,is_active,is_superuser,motto,main_role,flex_roles,show_rank,show_contacts,created_at,updated_at) VALUES (?,?,?,?,?,1,?,?,?,1,?,'周末晚上在线，欢迎约局。','tank','support',1,1,?,?) ON CONFLICT(id) DO UPDATE SET email_verified_at=excluded.email_verified_at,is_superuser=excluded.is_superuser`, u.id, u.email, u.email, u.nick, passHash, nowStr, nowStr, nowStr, u.admin, nowStr, nowStr)
			}
			st.Exec(`INSERT INTO game_accounts (id,user_id,battletag,battletag_norm,rank_tank,rank_damage,rank_support,ranks_updated_at,created_at,updated_at) VALUES (1,1,'Starfield#5123','starfield#5123',18,20,24,?,?,?),(2,1,'Hoshino','hoshino',0,0,22,?,?,?) ON CONFLICT(id) DO NOTHING`, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr)
			st.Exec(`INSERT INTO contacts (id,user_id,type,value,created_at,updated_at) VALUES (1,1,'qq','123456789',?,?) ON CONFLICT(id) DO NOTHING`, nowStr, nowStr)
			st.Exec(`INSERT INTO tournaments (id,title,summary,status,starts_at,registration_opens_at,registration_closes_at,created_at,updated_at) VALUES (1,'秋季校内娱乐赛','面向全体社员的周末娱乐对抗活动','published',?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, tomorrowStr, db.FormatUTC(now.Add(-2*time.Hour)), tomorrowStr, nowStr, nowStr)
			st.Exec(`INSERT INTO article_categories (id,name,slug,description,sort_order,created_at,updated_at) VALUES (1,'公告','notice','社区重要通知',1,?,?) ON CONFLICT(id) DO NOTHING`, nowStr, nowStr)
			st.Exec(`INSERT INTO article_categories (id,name,slug,description,sort_order,created_at,updated_at) VALUES (4,'暴雪官方','blizzard','',4,?,?) ON CONFLICT DO NOTHING`, nowStr, nowStr)
			st.Exec(`INSERT INTO pages (id,parent_id,slug,title,kind,live,is_public,search_public,first_published_at,last_published_at,created_at,updated_at) VALUES (2,1,'news','新闻','news_index',1,1,0,?,?,?,?),(3,1,'about','关于站点','site_page',1,1,1,?,?,?,?),(4,1,'terms','用户协议','site_page',1,1,1,?,?,?,?),(5,1,'privacy','隐私政策','site_page',1,1,1,?,?,?,?),(10,2,'welcome','欢迎来到交大守望先锋社区','article',1,1,1,?,?,?,?) ON CONFLICT(id) DO UPDATE SET parent_id=excluded.parent_id`, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr, nowStr)
			st.Exec(`INSERT INTO news_index (page_id,intro) VALUES (2,'社区动态、活动战报与版本攻略。') ON CONFLICT(page_id) DO NOTHING; INSERT INTO site_pages (page_id,body_md,body_html,body_plain) VALUES (3,'上海交通大学守望先锋玩家社区。','<p>上海交通大学守望先锋玩家社区。</p>','上海交通大学守望先锋玩家社区。'),(4,'请遵守社区公约与友善交流规范。','<p>请遵守社区公约与友善交流规范。</p>','请遵守社区公约与友善交流规范。'),(5,'仅保存社区运行必需的账号与报名信息。','<p>仅保存社区运行必需的账号与报名信息。</p>','仅保存社区运行必需的账号与报名信息。') ON CONFLICT(page_id) DO NOTHING`)
			st.Exec(`INSERT INTO articles (page_id,category_id,author_id,summary,body_md,body_html,body_plain,reading_time) VALUES (10,1,4,'交大守望先锋社区正式起航。','欢迎加入交大守望先锋大家庭！','<p>欢迎加入交大守望先锋大家庭！</p>','欢迎加入交大守望先锋大家庭！',2) ON CONFLICT(page_id) DO NOTHING`)
			return st.Err
		}); err != nil {
			return err
		}
		as := auth.NewStore(d, nil)
		memTok, _ := as.Create(ctx, 1)
		offTok, _ := as.Create(ctx, 4)
		data, _ := json.Marshal(map[string]any{"member": memTok, "officer": offTok, "cup": 1})
		fmt.Println(string(data))
		return nil
	})
}
func backupStatusReader(root string) backoffice.BackupStatusReader {
	return func(ctx context.Context, now time.Time) ([]string, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		st, err := ReadBackupStatus(root)
		if os.IsNotExist(err) {
			return []string{"还没有任何备份，每天夜里的备份定时任务可能没设好"}, nil
		}
		if err != nil {
			return nil, err
		}
		if now.Sub(st.FinishedAt) > 36*time.Hour {
			return []string{fmt.Sprintf("最近一次备份是 %d 小时前，每天夜里的备份定时任务可能没在跑", int(now.Sub(st.FinishedAt).Hours()))}, nil
		}
		return []string{}, nil
	}
}

const (
	apigenHeader  = "// 由 sjtuow apigen 生成。不要手改。\n\n"
	apigenImports = "import type { CallExtras, Requester } from \"../client.ts\"\n\n"
)

var (
	rawMessageType = reflect.TypeOf(json.RawMessage{})
	apigenTimeType = reflect.TypeOf(time.Time{})
)

func sortedRoutes(reg *api.Registry) []*api.Route {
	routes := append([]*api.Route(nil), reg.Routes()...)
	sort.Slice(routes, func(i, j int) bool {
		return api.If(routes[i].Method != routes[j].Method, routes[i].Method < routes[j].Method, routes[i].Pattern < routes[j].Pattern)
	})
	return routes
}
func writeTS(dir string, reg *api.Registry) error {
	index, nav := renderTS(reg)
	return errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, "index.ts"), []byte(index), 0o644), os.WriteFile(filepath.Join(dir, "nav.ts"), []byte(nav), 0o644))
}
func renderTS(reg *api.Registry) (index, nav string) {
	routes := sortedRoutes(reg)
	var b strings.Builder
	b.WriteString(apigenHeader + apigenImports)
	var types []reflect.Type
	for _, rt := range routes {
		types = append(types, rt.InType, rt.OutType)
	}
	names := recursiveStructs(types)
	ordered := make([]reflect.Type, 0, len(names))
	for t := range names {
		ordered = append(ordered, t)
	}
	sort.Slice(ordered, func(i, j int) bool { return names[ordered[i]] < names[ordered[j]] })
	for _, t := range ordered {
		b.WriteString("export interface " + names[t] + " {\n" + structFields(t, map[reflect.Type]bool{}, names) + "}\n\n")
	}
	var navItems []string
	for _, rt := range routes {
		name := funcName(rt.Method, rt.Pattern)
		typeName := exportName(name)
		inName, qName, outName := "", "", typeName+"Out"
		if hasJSON(rt.InType) {
			inName = typeName + "In"
			b.WriteString("export interface " + inName + " {\n" + bodyFields(rt.InType, names) + "}\n\n")
		}
		if q := queryFields(rt.InType); q != "" {
			qName = typeName + "Query"
			b.WriteString("export interface " + qName + " {\n" + q + "}\n\n")
		}
		if rt.OutType != nil && deref(rt.OutType).Kind() == reflect.Struct && deref(rt.OutType) != apigenTimeType {
			b.WriteString("export interface " + outName + " {\n" + structFields(deref(rt.OutType), map[reflect.Type]bool{}, names) + "}\n\n")
		} else {
			fmt.Fprintf(&b, "export type %s = %s\n\n", outName, tsType(rt.OutType, map[reflect.Type]bool{}, names))
		}
		writeFunc(&b, name, inName, qName, outName, rt)
		if sec, tab, ok := strings.Cut(rt.Nav, "/"); ok && sec != "" && tab != "" {
			navItems = append(navItems, fmt.Sprintf("  { section: %q, tab: %q, method: %q, path: %q },", sec, tab, rt.Method, rt.Pattern))
		}
	}
	return b.String(), apigenHeader + "export const nav: { section: string; tab: string; method: string; path: string }[] = [\n" + strings.Join(navItems, "\n") + api.If(len(navItems) > 0, "\n", "") + "]\n"
}
func writeFunc(b *strings.Builder, name, inName, qName, outName string, rt *api.Route) {
	params, parts, keys := []string{"r: Requester"}, []string{}, []string{}
	if rt.InType != nil && deref(rt.InType).Kind() == reflect.Struct {
		api.WalkFields(deref(rt.InType), func(f reflect.StructField, _ []int) {
			if p, ok := f.Tag.Lookup("path"); ok {
				keys, params = append(keys, p), append(params, p+": string | number")
			}
		})
	}
	if len(keys) > 0 {
		parts = append(parts, "params: { "+strings.Join(keys, ", ")+" }")
	}
	if inName != "" {
		params, parts = append(params, "body: "+inName), append(parts, "body")
	}
	if qName != "" {
		params, parts = append(params, "query: "+qName+" = {}"), append(parts, "query: { ...query }")
	}
	params, parts = append(params, "extras: CallExtras = {}"), append([]string{"...extras"}, parts...)
	fmt.Fprintf(b, "export function %s(%s): Promise<%s> {\n  return r<%s>(%q, %q, { %s })\n}\n\n", name, strings.Join(params, ", "), outName, outName, rt.Method, rt.Pattern, strings.Join(parts, ", "))
}
func bodyFields(t reflect.Type, named map[reflect.Type]string) string {
	var b strings.Builder
	api.WalkFields(deref(t), func(f reflect.StructField, _ []int) {
		if name, opts, _ := strings.Cut(f.Tag.Get("json"), ","); f.PkgPath == "" && !isPath(f) && !isQuery(f) && name != "" && name != "-" {
			fmt.Fprintf(&b, "  %s%s: %s;\n", name, optional(opts), tsType(f.Type, map[reflect.Type]bool{}, named))
		}
	})
	return b.String()
}
func queryFields(t reflect.Type) string {
	if t == nil || deref(t).Kind() != reflect.Struct {
		return ""
	}
	var b strings.Builder
	api.WalkFields(deref(t), func(f reflect.StructField, _ []int) {
		if key, ok := f.Tag.Lookup("query"); ok && f.PkgPath == "" {
			k := deref(f.Type).Kind()
			ts := api.If(k == reflect.Bool, "boolean", api.If(k >= reflect.Int && k <= reflect.Uint64, "number", "string"))
			fmt.Fprintf(&b, "  %s?: %s;\n", key, ts)
		}
	})
	return b.String()
}
func structFields(t reflect.Type, visited map[reflect.Type]bool, named map[reflect.Type]string) string {
	cp := make(map[reflect.Type]bool, len(visited)+1)
	for k, v := range visited {
		cp[k] = v
	}
	cp[t] = true
	var b strings.Builder
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" || isPath(f) || isQuery(f) {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if name == "" && f.Anonymous && deref(f.Type).Kind() == reflect.Struct && deref(f.Type) != apigenTimeType {
			b.WriteString(structFields(deref(f.Type), cp, named))
		} else if f.PkgPath == "" {
			fmt.Fprintf(&b, "  %s%s: %s;\n", api.If(name == "", f.Name, name), optional(opts), tsType(f.Type, cp, named))
		}
	}
	return b.String()
}
func tsType(t reflect.Type, visited map[reflect.Type]bool, named map[reflect.Type]string) string {
	if t == nil {
		return "unknown"
	}
	nullable := t.Kind() == reflect.Pointer
	t, out := deref(t), "unknown"
	switch t.Kind() {
	case reflect.String:
		out = "string"
	case reflect.Bool:
		out = "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		out = "number"
	case reflect.Slice, reflect.Array:
		if t == rawMessageType {
			out = "unknown"
		} else if t.Elem().Kind() == reflect.Uint8 {
			out = "string"
		} else {
			elem := tsType(t.Elem(), visited, named)
			out = api.If(strings.Contains(elem, " | "), "("+elem+")", elem) + "[]"
		}
	case reflect.Map:
		out = "Record<" + tsType(t.Key(), visited, named) + ", " + tsType(t.Elem(), visited, named) + ">"
	case reflect.Struct:
		switch {
		case t == apigenTimeType:
			out = "string"
		case named[t] != "":
			out = named[t]
		case !visited[t]:
			body := structFields(t, visited, named)
			out = api.If(body == "", "Record<string, never>", "{ "+strings.ReplaceAll(strings.TrimRight(body, "\n"), "\n", " ")+" }")
		}
	}
	return out + api.If(nullable, " | null", "")
}
func recursiveStructs(types []reflect.Type) map[reflect.Type]string {
	names, seen, active, stk := map[reflect.Type]string{}, map[reflect.Type]bool{}, map[reflect.Type]int{}, []reflect.Type{}
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		if t == nil {
			return
		}
		t = deref(t)
		if at, ok := active[t]; ok {
			for _, it := range stk[at:] {
				if it.Kind() == reflect.Struct && it.Name() != "" && it != apigenTimeType {
					sum := sha256.Sum256([]byte(it.PkgPath()))
					names[it] = fmt.Sprintf("Api%s%s_%x", exportName(path.Base(it.PkgPath())), exportName(it.Name()), sum[:3])
				}
			}
			return
		}
		if seen[t] || t == apigenTimeType {
			return
		}
		seen[t], active[t], stk = true, len(stk), append(stk, t)
		switch t.Kind() {
		case reflect.Struct:
			for i := range t.NumField() {
				if f := t.Field(i); f.PkgPath == "" && f.Tag.Get("json") != "-" && !isPath(f) && !isQuery(f) {
					walk(f.Type)
				}
			}
		case reflect.Slice, reflect.Array:
			walk(t.Elem())
		case reflect.Map:
			walk(t.Key())
			walk(t.Elem())
		}
		stk = stk[:len(stk)-1]
		delete(active, t)
	}
	for _, t := range types {
		walk(t)
	}
	return names
}
func hasJSON(t reflect.Type) bool {
	if t == nil || deref(t).Kind() != reflect.Struct {
		return false
	}
	found := false
	api.WalkFields(deref(t), func(f reflect.StructField, _ []int) {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		found = found || (name != "" && name != "-" && !isPath(f) && !isQuery(f))
	})
	return found
}
func isPath(f reflect.StructField) bool  { _, ok := f.Tag.Lookup("path"); return ok }
func isQuery(f reflect.StructField) bool { _, ok := f.Tag.Lookup("query"); return ok }
func optional(opts string) string        { return api.If(strings.Contains(opts, "omitempty"), "?", "") }
func deref(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}
func funcName(method, pattern string) string {
	parts := []string{strings.ToLower(method)}
	for _, seg := range strings.Split(pattern, "/") {
		if seg = strings.Trim(seg, "{}"); seg != "" {
			parts = append(parts, exportName(seg))
		}
	}
	return strings.Join(parts, "")
}
func exportName(s string) string {
	parts := strings.Split(s, "-")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}
func renderMarkdown(reg *api.Registry) string {
	routes := sortedRoutes(reg)
	pub, mem, admin := 0, 0, 0
	for _, rt := range routes {
		d := rt.Gate.Describe()
		switch {
		case strings.HasPrefix(d, "Public"):
			pub++
		case strings.HasPrefix(d, "Superuser"), strings.HasPrefix(d, "Cap"):
			admin++
		default:
			mem++
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# SJTU-OW 接口注册表与权限全景手册\n\n> **注意**：本文档由 `sjtuow apigen` 从 Go 服务端注册表自动生成，单向派生，保证代码实现与架构文档 100%% 同步。**严禁手动编辑**。\n\n## 1. 架构概览与指标\n\n- **注册接口总数**：%d 个\n- **公开访问接口 (Public)**：%d 个\n- **登录会员接口 (Member / Verified / Feature)**：%d 个\n- **干部管理接口 (Cap / Superuser)**：%d 个\n- **限流保护**：全量写接口均显式声明 `ratelimit.Decl` 集中限流规则，杜绝内联魔法数字；\n- **查询预算**：关键列表接口显式声明 `api.Budget(n)` 查询上限，防范 N+1 慢查询。\n\n## 2. 全量接口清单与准入门禁\n\n| 方法 | 路径 | 准入门禁 (Gate) | 限流规则 (Rate Limits) | 查询预算 | 后台分类/标签 |\n|---|---|---|---|---|---|\n", len(routes), pub, mem, admin)
	for _, rt := range routes {
		var lims []string
		if len(rt.Limits) > 0 {
			for _, l := range rt.Limits {
				lims = append(lims, fmt.Sprintf("%s (%d/%s)", l.Name, l.N, l.Window))
			}
		} else {
			lims = []string{api.If(rt.NoLimitStr != "", fmt.Sprintf("不限流 (%s)", rt.NoLimitStr), "默认")}
		}
		fmt.Fprintf(&sb, "| `%s` | `%s` | %s | %s | %s | %s |\n", rt.Method, rt.Pattern, rt.Gate.Describe(), strings.Join(lims, "<br>"), api.If(rt.Budget > 0, fmt.Sprintf("≤ %d 次", rt.Budget), "-"), api.If(rt.Nav != "", rt.Nav, "-"))
	}
	sb.WriteString("\n## 3. 干部角色能力对照表 (Who Can Do What)\n\n依据系统设计，后台功能实行细粒度能力权限控制，超级管理员与具备特定能力的角色可进入对应后台标签：\n\n| 干部角色 | 对应后台能力 (Capabilities) | 负责后台大类/标签 |\n|---|---|---|\n| **超级管理员 (Superuser)** | 全量所有能力 (`*`) | 全站后台所有分类与所有页面 |\n| **活动管理员 (Activity Admin)** | `tournaments.manage`<br>`contacts.view` | 活动（活动发布与编辑、个人报名名单、报名者联系方式、活动通知） |\n| **内容编辑 (Content Editor)** | `articles.edit_any`<br>`articles.publish_own`<br>`site_pages.manage`<br>`member_groups.manage` | 内容与成员分组（文章与页面、首页置顶、分类、媒体库、成员分组、内容审核） |\n| **普通会员 (Member)** | 基础身份权限 | 个人中心资料、个人报名活动、文章评论、投稿、头像上传 |\n| **访客 (Visitor)** | 公开访问 | 首页、公开新闻阅读、活动公开展示、校队展示、成员墙浏览 |\n")
	return sb.String()
}

var backupName = regexp.MustCompile(`^(?:sjtuow|sjtu-ow)-([0-9]{8}-[0-9]{6})\.tar\.gz(?:\.enc)?$`)

type (
	Manifest struct {
		CreatedAt        string `json:"created_at"`
		SchemaVersion    int64  `json:"schema_version"`
		DatabaseChecksum string `json:"database_checksum"`
		DatabaseSize     int64  `json:"database_size"`
		MediaFilesCount  int    `json:"media_files_count"`
	}
	BackupOptions  struct{ DataDir, MediaDir, OutPath string }
	RestoreOptions struct {
		ArchivePath, DataDir, MediaDir string
		Apply                          bool
	}
	RestoreResult struct {
		Manifest                       *Manifest
		IntegrityOK, FKCheckOK, DryRun bool
		FilesRestored                  int
	}
	ReconcileResult struct {
		IntegrityOK  bool             `json:"integrity_ok"`
		FKCheckOK    bool             `json:"fk_check_ok"`
		FKViolations []string         `json:"fk_violations,omitempty"`
		UserStats    map[string]int64 `json:"user_stats"`
		DomainStats  map[string]int64 `json:"domain_stats"`
		OverallOK    bool             `json:"overall_ok"`
	}
	BackupStatus struct {
		FinishedAt   time.Time `json:"finished_at"`
		Archive      string    `json:"archive"`
		Size         int64     `json:"size"`
		Offsite      string    `json:"offsite"`
		Error        string    `json:"error,omitempty"`
		PruneWarning string    `json:"prune_warning,omitempty"`
	}
	OffsiteOptions struct {
		ArchivePath, EncryptionKey string
		Config                     crypto.StorageConfig
		Enabled, Skip              bool
		RetentionDays              int
		Now                        time.Time
	}
)

func resolveDirs(dataDir, mediaDir string) (string, string) {
	dataDir = api.If(dataDir == "", "data", dataDir)
	return dataDir, api.If(mediaDir == "", filepath.Join(dataDir, "media"), mediaDir)
}
func fileSHA256(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}
func safeJoin(base, rel string) (string, error) {
	clean := filepath.Clean(rel)
	return filepath.Join(base, clean), api.If(strings.HasPrefix(clean, "..") || filepath.IsAbs(clean), fmt.Errorf("非法路径越界: %s", rel), nil)
}
func writeTarEntry(tw *tar.Writer, name string, content []byte, mode int64) error {
	err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(content)), ModTime: time.Now()})
	db.Run(&err, func() error { _, e := tw.Write(content); return e })
	return err
}
func Backup(ctx context.Context, d *db.DB, opts BackupOptions) (*Manifest, error) {
	if d == nil {
		return nil, fmt.Errorf("数据库连接为空")
	}
	dataDir, mediaDir := resolveDirs(opts.DataDir, opts.MediaDir)
	tmpDir, err := os.MkdirTemp(dataDir, ".staging-backup-*")
	if err != nil {
		if tmpDir, err = os.MkdirTemp("", "sjtuow-backup-*"); err != nil {
			return nil, fmt.Errorf("创建临时目录失败: %w", err)
		}
	}
	defer os.RemoveAll(tmpDir)
	tempDB := filepath.Join(tmpDir, "sjtuow.sqlite3")
	if _, err := d.WritePool().ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", strings.ReplaceAll(tempDB, "'", "''"))); err != nil {
		return nil, fmt.Errorf("执行 VACUUM INTO 备份失败: %w", err)
	}
	dbChecksum, dbSize, err := fileSHA256(tempDB)
	if err != nil {
		return nil, err
	}
	schemaVer, _ := db.Version(ctx, d)
	originalsDir, mediaCount := filepath.Join(dataDir, "originals"), 0
	for _, dir := range []string{originalsDir, mediaDir} {
		_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				mediaCount++
			}
			return nil
		})
	}
	manifest := &Manifest{CreatedAt: time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.RFC3339), SchemaVersion: schemaVer, DatabaseChecksum: dbChecksum, DatabaseSize: dbSize, MediaFilesCount: mediaCount}
	var outWriter io.Writer = os.Stdout
	var targetFile *os.File
	var tempOut string
	if opts.OutPath != "-" && opts.OutPath != "" {
		err = os.MkdirAll(filepath.Dir(opts.OutPath), 0755)
		tempOut = opts.OutPath + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
		db.Assign(&err, &targetFile, func() (*os.File, error) { return os.Create(tempOut) })
		if err != nil {
			return nil, fmt.Errorf("创建输出文件失败: %w", err)
		}
		outWriter = targetFile
		defer func() {
			if targetFile != nil {
				_ = targetFile.Close()
				_ = os.Remove(tempOut)
			}
		}()
	}
	gw := gzip.NewWriter(outWriter)
	tw := tar.NewWriter(gw)
	mb, _ := json.MarshalIndent(manifest, "", "  ")
	dbData, err := os.ReadFile(tempDB)
	db.Run(&err, func() error { return writeTarEntry(tw, "manifest.json", mb, 0644) })
	db.Run(&err, func() error { return writeTarEntry(tw, "sjtuow.sqlite3", dbData, 0644) })
	for _, p := range [][2]string{{originalsDir, "originals"}, {mediaDir, "media"}} {
		if _, sErr := os.Stat(p[0]); err == nil && !os.IsNotExist(sErr) {
			err = filepath.Walk(p[0], func(fpath string, info os.FileInfo, wErr error) error {
				rel, rErr := filepath.Rel(p[0], fpath)
				if wErr != nil || info.IsDir() || rErr != nil {
					return nil
				}
				data, dErr := os.ReadFile(fpath)
				if dErr != nil {
					return dErr
				}
				return writeTarEntry(tw, filepath.ToSlash(filepath.Join(p[1], rel)), data, 0644)
			})
		}
	}
	db.Run(&err, tw.Close)
	db.Run(&err, gw.Close)
	if err == nil && targetFile != nil {
		err, targetFile = errors.Join(targetFile.Sync(), targetFile.Close()), nil
		if err == nil && os.Rename(tempOut, opts.OutPath) != nil {
			_ = os.Remove(tempOut)
			err = fmt.Errorf("重命名备份文件失败")
		}
	}
	return manifest, err
}
func Restore(ctx context.Context, opts RestoreOptions) (*RestoreResult, error) {
	dataDir, mediaDir := resolveDirs(opts.DataDir, opts.MediaDir)
	err := os.MkdirAll(dataDir, 0755)
	var stagingDir string
	db.Assign(&err, &stagingDir, func() (string, error) { return os.MkdirTemp(dataDir, ".staging-restore-*") })
	if err != nil {
		return nil, fmt.Errorf("准备解包目录失败: %w", err)
	}
	_ = os.Chmod(stagingDir, 0700)
	defer os.RemoveAll(stagingDir)
	var inReader io.Reader = os.Stdin
	if opts.ArchivePath != "-" && opts.ArchivePath != "" {
		f, err := os.Open(opts.ArchivePath)
		if err != nil {
			return nil, fmt.Errorf("打开备份归档文件失败: %w", err)
		}
		defer f.Close()
		inReader = f
	}
	gr, err := gzip.NewReader(inReader)
	if err != nil {
		return nil, fmt.Errorf("解压 gzip 失败: %w", err)
	}
	defer gr.Close()
	tr, filesCount := tar.NewReader(gr), 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		var targetPath string
		db.Assign(&err, &targetPath, func() (string, error) { return safeJoin(stagingDir, hdr.Name) })
		if err == nil && hdr.Typeflag == tar.TypeDir {
			err = os.MkdirAll(targetPath, 0755)
		} else if err == nil && hdr.Typeflag == tar.TypeReg {
			err = os.MkdirAll(filepath.Dir(targetPath), 0755)
			var f *os.File
			db.Assign(&err, &f, func() (*os.File, error) { return os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644) })
			if err == nil {
				_, err = io.Copy(f, tr)
				err, filesCount = errors.Join(err, f.Close()), filesCount+1
			}
		}
		if err != nil {
			return nil, err
		}
	}
	mData, err := os.ReadFile(filepath.Join(stagingDir, "manifest.json"))
	var manifest Manifest
	db.Run(&err, func() error { return json.Unmarshal(mData, &manifest) })
	if err != nil {
		return nil, fmt.Errorf("读取或解析 manifest.json 失败: %w", err)
	}
	stagingDB := filepath.Join(stagingDir, "sjtuow.sqlite3")
	if actualChecksum, _, err := fileSHA256(stagingDB); err != nil || !strings.EqualFold(actualChecksum, manifest.DatabaseChecksum) {
		return nil, api.If(err != nil, fmt.Errorf("备份归档缺少 sjtuow.sqlite3: %w", err), fmt.Errorf("数据库 SHA256 校验和不匹配: 期望 %s, 实际 %s", manifest.DatabaseChecksum, actualChecksum))
	}
	dbConn, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro", stagingDB))
	if err != nil {
		return nil, fmt.Errorf("打开解包数据库失败: %w", err)
	}
	var integrity string
	if err = dbConn.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&integrity); err != nil || integrity != "ok" {
		_ = dbConn.Close()
		return nil, fmt.Errorf("PRAGMA integrity_check 校验失败: %s (err: %v)", integrity, err)
	}
	fkOK := true
	if fkRows, err := dbConn.QueryContext(ctx, "PRAGMA foreign_key_check;"); err == nil {
		fkOK = !fkRows.Next()
		_ = fkRows.Close()
	}
	_ = dbConn.Close()
	res := &RestoreResult{Manifest: &manifest, IntegrityOK: true, FKCheckOK: fkOK, FilesRestored: filesCount, DryRun: !opts.Apply}
	if !opts.Apply {
		return res, nil
	}
	targetDB := filepath.Join(dataDir, "sjtuow.sqlite3")
	if _, err := os.Stat(targetDB); err == nil {
		_ = os.Remove(targetDB + "-wal")
		_ = os.Remove(targetDB + "-shm")
		_ = os.Rename(targetDB, fmt.Sprintf("%s.bak-%s", targetDB, time.Now().Format("20060102150405")))
	}
	if err := copyOrMoveFile(stagingDB, targetDB); err != nil {
		return nil, fmt.Errorf("还原数据库文件失败: %w", err)
	}
	for _, p := range [][2]string{{filepath.Join(stagingDir, "originals"), filepath.Join(dataDir, "originals")}, {filepath.Join(stagingDir, "media"), mediaDir}} {
		if _, err := os.Stat(p[0]); err == nil {
			if err := copyDir(p[0], p[1]); err != nil {
				return nil, err
			}
		}
	}
	return res, nil
}
func copyOrMoveFile(src, dst string) error {
	if os.Rename(src, dst) == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	err = os.MkdirAll(filepath.Dir(dst), 0755)
	var out *os.File
	db.Assign(&err, &out, func() (*os.File, error) { return os.Create(dst) })
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Sync(), out.Close())
}
func copyDir(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return err
	}
	return filepath.Walk(srcDir, func(fpath string, info os.FileInfo, err error) error {
		rel, rErr := filepath.Rel(srcDir, fpath)
		if err != nil || rErr != nil {
			return api.ErrOr(err, rErr)
		}
		target := filepath.Join(dstDir, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		return copyOrMoveFile(fpath, target)
	})
}
func Reconcile(ctx context.Context, d *db.DB) (*ReconcileResult, error) {
	if d == nil {
		return nil, fmt.Errorf("数据库连接为空")
	}
	q, res := d.ReadPool(), &ReconcileResult{UserStats: map[string]int64{}, DomainStats: map[string]int64{}, OverallOK: true}
	var integrity string
	if err := q.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&integrity); err != nil || integrity != "ok" {
		res.OverallOK = false
		return res, fmt.Errorf("PRAGMA integrity_check 失败: %s (err: %v)", integrity, err)
	}
	res.IntegrityOK, res.FKCheckOK = true, true
	vios, err := db.QueryAll(ctx, q, func(sc db.Scanner) (string, error) {
		var table, parent string
		var rowid, fkid int64
		return fmt.Sprintf("表 %s rowid=%d 父表 %s", table, rowid, parent), sc.Scan(&table, &rowid, &parent, &fkid)
	}, "PRAGMA foreign_key_check")
	if err != nil {
		return res, err
	}
	if len(vios) > 0 {
		res.FKCheckOK, res.OverallOK, res.FKViolations = false, false, vios
	}
	for _, m := range []struct {
		name, query string
		user        bool
	}{
		{"total_users", "SELECT count(*) FROM users", true}, {"active_users", "SELECT count(*) FROM users WHERE is_active=1", true}, {"superusers", "SELECT count(*) FROM users WHERE is_superuser=1", true},
		{"articles_published", "SELECT count(*) FROM articles a JOIN pages p ON p.id=a.page_id WHERE p.live=1", false}, {"tournaments_active", "SELECT count(*) FROM tournaments WHERE status='published'", false},
		{"individual_signups", "SELECT count(*) FROM individual_signups", false}, {"comments_normal", "SELECT count(*) FROM comments WHERE is_hidden=0", false},
	} {
		n, err := db.Count(ctx, q, m.query)
		if err != nil {
			return res, fmt.Errorf("健康检查指标 %s 读取失败: %w", m.name, err)
		}
		api.If(m.user, res.UserStats, res.DomainStats)[m.name] = int64(n)
	}
	return res, nil
}
func (r *ReconcileResult) FormatReport() string {
	b := func(ok bool) string { return api.If(ok, "[PASS]", "[FAIL]") }
	var sb strings.Builder
	fmt.Fprintf(&sb, "=== SJTU-OW 数据库一致性报告 ===\n综合自检结果: %s\nPRAGMA integrity_check: %s\nPRAGMA foreign_key_check: %s\n", b(r.OverallOK), b(r.IntegrityOK), b(r.FKCheckOK))
	for _, v := range r.FKViolations {
		sb.WriteString("  - " + v + "\n")
	}
	sb.WriteString("--- 业务领域状态指标 ---\n")
	for k, v := range r.DomainStats {
		fmt.Fprintf(&sb, "  %-22s: %d\n", k, v)
	}
	return sb.String()
}
func CompleteBackup(ctx context.Context, opts OffsiteOptions) (*BackupStatus, error) {
	now := api.If(opts.Now.IsZero(), time.Now().UTC(), opts.Now)
	info, err := os.Stat(opts.ArchivePath)
	if err != nil {
		return nil, err
	}
	st, root := &BackupStatus{FinishedAt: now, Archive: filepath.Base(opts.ArchivePath), Size: info.Size(), Offsite: "off"}, filepath.Dir(opts.ArchivePath)
	var opErr error
	if opts.Enabled {
		st.Offsite = "skipped"
		if !opts.Skip {
			if opErr = uploadBackup(ctx, opts); opErr != nil {
				st.Offsite, st.Error = "failed", opErr.Error()
			} else {
				st.Offsite = "uploaded"
				if opts.RetentionDays > 0 {
					c, err := crypto.NewStorage(opts.Config, nil)
					db.Run(&err, func() error {
						_, e := pruneOffsite(ctx, c, opts.Config.Prefix, now.Add(-time.Duration(opts.RetentionDays)*24*time.Hour))
						return e
					})
					if err != nil {
						st.PruneWarning = err.Error()
					}
				}
			}
		}
	}
	if opts.RetentionDays > 0 {
		if _, err := PruneLocalBackups(root, now.Add(-time.Duration(opts.RetentionDays)*24*time.Hour), opts.ArchivePath); err != nil {
			st.PruneWarning = api.If(st.PruneWarning != "", st.PruneWarning+"；", "") + err.Error()
		}
	}
	if err := WriteBackupStatus(root, *st); err != nil {
		return st, fmt.Errorf("备份已生成，但状态未能保存：%w", err)
	}
	return st, api.If(opErr != nil, fmt.Errorf("本地备份已生成，但异地上传失败：%w", opErr), nil)
}
func uploadBackup(ctx context.Context, opts OffsiteOptions) error {
	c, err := crypto.NewStorage(opts.Config, nil)
	if err != nil || opts.EncryptionKey == "" {
		return api.ErrOr(err, errors.New("没有设置 BACKUP_ENCRYPTION_KEY，不能上传未加密的备份。"))
	}
	tmp, err := os.CreateTemp(filepath.Dir(opts.ArchivePath), ".sjtuow-offsite-*")
	if err != nil {
		return err
	}
	enc := tmp.Name()
	defer os.Remove(enc)
	err = tmp.Close()
	db.Run(&err, func() error { return crypto.EncryptFile(ctx, opts.EncryptionKey, opts.ArchivePath, enc) })
	var f *os.File
	db.Assign(&err, &f, func() (*os.File, error) { return os.Open(enc) })
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	var prefix string
	db.Assign(&err, &prefix, func() (string, error) { return crypto.NormalizeStoragePrefix(opts.Config.Prefix) })
	if err != nil {
		return err
	}
	return c.PutFile(ctx, prefix+filepath.Base(opts.ArchivePath)+".enc", f, info.Size())
}
func backupTime(name string) (time.Time, bool) {
	m := backupName.FindStringSubmatch(name)
	if len(m) != 2 {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("20060102-150405", m[1], api.If(strings.HasPrefix(name, "sjtu-ow-"), time.FixedZone("Asia/Shanghai", 8*3600), time.UTC))
	return t, err == nil
}
func PruneLocalBackups(root string, cutoff time.Time, preserve string) (removed int, err error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	preserved, _ := filepath.Abs(preserve)
	for _, e := range entries {
		p := filepath.Join(root, e.Name())
		abs, _ := filepath.Abs(p)
		t, ok := backupTime(e.Name())
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasSuffix(e.Name(), ".enc") || !ok || !t.Before(cutoff) || abs == preserved {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return removed, err
		}
		if info.Mode().IsRegular() {
			if err := os.Remove(p); err != nil {
				return removed, fmt.Errorf("清理本地旧备份失败：%w", err)
			}
			removed++
		}
	}
	return removed, nil
}
func pruneOffsite(ctx context.Context, c *crypto.StorageClient, rawPrefix string, cutoff time.Time) (int, error) {
	prefix, err := crypto.NormalizeStoragePrefix(rawPrefix)
	if err != nil {
		return 0, err
	}
	next, seen, removed := "", map[string]bool{}, 0
	for range 1000 {
		if err := ctx.Err(); err != nil {
			return removed, err
		}
		page, err := c.List(ctx, prefix, next)
		if err != nil {
			return removed, err
		}
		for _, obj := range page.Items {
			name := strings.TrimPrefix(obj.Key, prefix)
			if t, ok := backupTime(name); strings.HasPrefix(obj.Key, prefix) && !strings.Contains(name, "/") && strings.HasSuffix(name, ".tar.gz.enc") && ok && t.Before(cutoff) {
				if err := c.Delete(ctx, obj.Key); err != nil {
					return removed, err
				}
				removed++
			}
		}
		if page.Next == "" || seen[page.Next] {
			return removed, api.If(page.Next == "", nil, errors.New("对象存储返回重复分页标识，已停止清理。"))
		}
		seen[page.Next], next = true, page.Next
	}
	return removed, errors.New("对象存储分页过多，已停止清理。")
}
func WriteBackupStatus(root string, st BackupStatus) error {
	data, err := json.MarshalIndent(st, "", "  ")
	var f *os.File
	db.Assign(&err, &f, func() (*os.File, error) { return os.CreateTemp(root, ".backup-status-*") })
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	_, wErr := f.Write(append(data, '\n'))
	if err = errors.Join(f.Chmod(0600), wErr, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(root, "last-backup.json"))
}
func ReadBackupStatus(root string) (*BackupStatus, error) {
	data, err := os.ReadFile(filepath.Join(root, "last-backup.json"))
	if err != nil || len(data) > 64*1024 {
		return nil, api.ErrOr(err, errors.New("备份状态文件过大。"))
	}
	var st BackupStatus
	if err := json.Unmarshal(data, &st); err != nil || st.FinishedAt.IsZero() {
		return nil, api.ErrOr(err, errors.New("备份完成时间缺失。"))
	}
	return &st, nil
}
