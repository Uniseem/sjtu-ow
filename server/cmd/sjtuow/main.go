package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/activity"
	"github.com/Uniseem/sjtu-ow/server/internal/agenda"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/backoffice"
	"github.com/Uniseem/sjtu-ow/server/internal/comments"
	"github.com/Uniseem/sjtu-ow/server/internal/content"
	"github.com/Uniseem/sjtu-ow/server/internal/fonts"
	"github.com/Uniseem/sjtu-ow/server/internal/mailpreview"
	"github.com/Uniseem/sjtu-ow/server/internal/manual"
	"github.com/Uniseem/sjtu-ow/server/internal/members"
	"github.com/Uniseem/sjtu-ow/server/internal/moderation"
	"github.com/Uniseem/sjtu-ow/server/internal/notify"
	"github.com/Uniseem/sjtu-ow/server/internal/ops"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/apigen"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/audit"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/config"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/idempotency"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/jobs"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/outbox"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
	"github.com/Uniseem/sjtu-ow/server/internal/search"
	"github.com/Uniseem/sjtu-ow/server/internal/serve"
	"github.com/Uniseem/sjtu-ow/server/internal/settings"
	"github.com/Uniseem/sjtu-ow/server/internal/tournaments"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "migrate":
		err = runMigrate()
	case "serve":
		err = runServe()
	case "worker":
		err = runWorker()
	case "apigen":
		err = runApigen()
	case "verify-email":
		err = runVerifyEmail()
	case "backup":
		err = runBackup()
	case "restore":
		err = runRestore()
	case "createsuperuser":
		err = runCreateSuperuser()
	case "reconcile":
		err = runReconcile()
	case "seed":
		err = runSeed()
	case "session":
		err = runSession()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "sjtuow:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "用法：sjtuow <migrate|serve|worker|apigen|verify-email|backup|restore|createsuperuser|reconcile|seed|session>")
}

func runMigrate() error {
	cfg, d, err := openDB()
	if err != nil {
		return err
	}
	defer d.Close()
	v, err := db.Version(context.Background(), d)
	if err != nil {
		return err
	}
	fmt.Printf("迁移完成：%s 现在在版本 %d\n", filepath.Join(cfg.DataDir, "sjtuow.sqlite3"), v)
	return nil
}

type registryOptions struct {
	data            *db.DB
	mediaDir        string
	dataDir         string
	previewResolver api.ViewerResolver
	testEnvironment bool
}

func buildRegistry(
	acctSvc *accounts.Service,
	contentSvc *content.Service,
	commentsSvc *comments.Service,
	searchSvc *search.Service,
	mediaSvc *media.Service,
	membersSvc *members.Service,
	tournamentsSvc *tournaments.Service,
	moderationSvc *moderation.Service,
	notifySvc *notify.Service,
	agendaSvc *agenda.Service,
	settingsSvc *settings.Service,
	auditMod *audit.Module,
	activitySvc *activity.Service,
	manualMod *manual.Module,
	opts registryOptions,
) *api.Registry {
	reg := &api.Registry{}
	fontService := fonts.NewService(opts.data, opts.mediaDir, filepath.Join(opts.dataDir, "fontuploads"))
	if acctSvc != nil {
		acctSvc.SetFontCSSReader(fontService.CSSPointer)
		accounts.NewModule(acctSvc).Routes(reg)
	}
	if contentSvc != nil {
		mod := content.NewModule(contentSvc)
		mod.SetComments(commentsSvc)
		mod.SetPreviewResolver(opts.previewResolver)
		mod.SetPreviewStylesheet("/static/css/reader.css")
		mod.Routes(reg)
	}
	if commentsSvc != nil {
		comments.NewModule(commentsSvc).Routes(reg)
	}
	if searchSvc != nil {
		search.NewModule(searchSvc).Routes(reg)
	}
	if mediaSvc != nil {
		mod := media.NewModule(mediaSvc)
		mod.SetUploadResolver(opts.previewResolver)
		mod.Routes(reg)
	}
	if membersSvc != nil {
		members.NewModule(membersSvc).Routes(reg)
	}
	if tournamentsSvc != nil {
		tournaments.NewModule(tournamentsSvc).Routes(reg)
	}
	if moderationSvc != nil {
		moderation.NewModule(moderationSvc).Routes(reg)
	}
	if notifySvc != nil {
		notify.NewModule(notifySvc).Routes(reg)
	}
	if agendaSvc != nil {
		agenda.NewModule(agendaSvc).Routes(reg)
	}
	if settingsSvc != nil {
		settings.NewModule(settingsSvc).Routes(reg)
	}
	if auditMod != nil {
		auditMod.Routes(reg)
	}
	if activitySvc != nil {
		mod := activity.NewModule(activitySvc)
		mod.SetViewerResolver(opts.previewResolver)
		mod.Routes(reg)
	}
	if manualMod != nil {
		manualMod.Routes(reg)
	}
	mailpreview.NewModule(opts.previewResolver).Routes(reg)
	fontMod := fonts.NewModule(fontService)
	fontMod.SetViewerResolver(opts.previewResolver)
	fontMod.Routes(reg)

	admin := backoffice.NewService(opts.data, reg).WithTestEnvironment(opts.testEnvironment)
	if opts.dataDir != "" {
		admin.SetBackupStatusReader(backupStatusReader(filepath.Join(opts.dataDir, "backups")))
	}
	adminMod := backoffice.NewModule(admin)
	adminMod.Routes(reg)
	return reg
}

func runServe() error {
	cfg, d, err := openDB()
	if err != nil {
		return err
	}
	defer d.Close()

	acctSvc := accounts.NewService(d, nil, cfg.SiteURL, auth.NewStore(d, nil), ratelimit.NewEnforcer(d, nil))
	if err := acctSvc.ConfigureOIDC(context.Background(), os.Getenv("OIDC_ISSUER"), os.Getenv("OIDC_CLIENT_ID"), os.Getenv("OIDC_CLIENT_SECRET")); err != nil {
		return err
	}
	contentSvc := content.NewService(content.NewStore(d), cfg.SiteURL).WithTestEnvironment(cfg.TestEnvironment)
	commentsSvc := comments.NewService(comments.NewStore(d))
	searchSvc := search.NewService(d)
	mediaSvc := media.NewService(d, cfg.DataDir, cfg.MediaDir)
	acctSvc.SetMedia(mediaSvc)
	membersSvc := members.NewService(d)
	tournamentsSvc := tournaments.NewService(d, cfg.SiteURL)
	tournamentsSvc.SetViewerBuilder(acctSvc.BuildViewer)
	moderationSvc := moderation.NewService(d, cfg.SiteURL)
	notifySvc := newNotify(d, cfg, contentSvc, tournamentsSvc)
	agendaSvc := agenda.NewService(d, cfg.SiteURL, cfg.SigningKey)
	settingsSvc := settings.NewService(d, cfg.SiteURL, cfg.FieldEncryptionKey)
	notifySvc.SetViewerBuilder(acctSvc.BuildViewer)
	tournamentsSvc.SetNotifier(notifySvc)
	tournamentsSvc.SetCalendarAddressReader(func(ctx *app.Ctx) (string, string, error) {
		address, err := agendaSvc.MyAddress(ctx)
		if err != nil {
			return "", "", err
		}
		return address.URL, address.Webcal, nil
	})

	reg := buildRegistry(
		acctSvc, contentSvc, commentsSvc, searchSvc, mediaSvc, membersSvc,
		tournamentsSvc, moderationSvc, notifySvc, agendaSvc, settingsSvc,
		audit.NewModule(d), activity.NewService(d, cfg.SiteURL), manual.NewModule(),
		registryOptions{data: d, mediaDir: cfg.MediaDir, dataDir: cfg.DataDir, previewResolver: viewerOf(d, acctSvc), testEnvironment: cfg.TestEnvironment},
	)
	acctSvc.OIDCRoutes(reg)
	h := serve.Handler(d, cfg.DataDir, reg, viewerOf(d, acctSvc),
		api.WithTrustedProxies(cfg.TrustedProxies),
		api.WithLimiter(ratelimit.NewEnforcer(d, nil)),
		api.WithIdempotency(idempotency.NewStore(d, nil)),
		api.WithSecureCookies(cfg.Prod),
		api.WithLetters(d, cfg.SiteURL),
	)
	addr := os.Getenv("SJTUOW_HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	fmt.Printf("监听 %s\n", addr)
	return http.ListenAndServe(addr, h)
}

func runWorker() error {
	cfg, d, err := openDB()
	if err != nil {
		return err
	}
	defer d.Close()

	w := jobs.New(d, nil)
	mailSettings := settings.NewService(d, cfg.SiteURL, cfg.FieldEncryptionKey)
	w.Handle(outbox.KindLetter, outbox.DynamicHandler(func(ctx context.Context) (mail.SMTP, error) {
		return mailSettings.MailConfig(ctx, smtpFrom(cfg))
	}))
	acctSvc := accounts.NewService(d, nil, cfg.SiteURL, auth.NewStore(d, nil), nil)
	tournamentsSvc := tournaments.NewService(d, cfg.SiteURL)
	tournamentsSvc.SetViewerBuilder(acctSvc.BuildViewer)
	contentSvc := content.NewService(content.NewStore(d), cfg.SiteURL)
	notifySvc := newNotify(d, cfg, contentSvc, tournamentsSvc)
	w.Handle(notify.JobDeliver, notifySvc.Deliver())

	w.OnSchedule(jobs.SchedPublish, func(ctx context.Context, _ *db.DB, now time.Time) error {
		if err := contentSvc.CheckScheduledWorker(ctx, now); err != nil {
			return fmt.Errorf("定时发布：%w", err)
		}
		if _, err := tournamentsSvc.SendDueReminders(ctx, now); err != nil {
			return fmt.Errorf("活动提醒：%w", err)
		}
		return nil
	})
	w.OnSchedule(jobs.SchedCleanup, func(ctx context.Context, _ *db.DB, now time.Time) error {
		if _, err := acctSvc.CleanupCodeFlows(ctx, now); err != nil {
			return fmt.Errorf("清理验证码流程：%w", err)
		}
		if _, err := fonts.NewService(d, cfg.MediaDir, filepath.Join(cfg.DataDir, "fontuploads")).CleanupExpired(ctx, now); err != nil {
			return err
		}
		if _, err := moderation.NewService(d, cfg.SiteURL).Cleanup(ctx, now); err != nil {
			return fmt.Errorf("清理审核记录：%w", err)
		}
		return d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
			_, err := notify.CleanupHeld(txCtx, tx, now)
			return err
		})
	})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return w.Run(ctx, 0)
}

func runApigen() error {
	dir := os.Getenv("SJTUOW_APIGEN_DIR")
	if dir == "" {
		dir = filepath.Join("..", "web", "packages", "api", "src", "gen")
	}
	reg := buildRegistry(
		accounts.NewService(nil, nil, "", nil, nil),
		content.NewService(content.NewStore(nil), ""),
		comments.NewService(comments.NewStore(nil)),
		search.NewService(nil),
		media.NewService(nil, "", ""),
		members.NewService(nil),
		tournaments.NewService(nil, ""),
		moderation.NewService(nil, ""),
		notify.NewService(nil, "", "", nil),
		agenda.NewService(nil, "", ""),
		settings.NewService(nil, "", ""),
		audit.NewModule(nil),
		activity.NewService(nil, ""),
		manual.NewModule(),
		registryOptions{},
	)
	if err := apigen.Write(dir, reg); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "specs.ts"), []byte(media.SpecsTS()), 0o644); err != nil {
		return err
	}
	docPath := filepath.Join(findRepoRoot(), "docs", "api-reference.md")
	if err := apigen.WriteMarkdown(docPath, reg); err != nil {
		return fmt.Errorf("生成 API 手册失败: %w", err)
	}
	fmt.Printf("API 客户端代码与参考手册生成完成：%s\n", docPath)
	return nil
}

func openDB() (*config.Config, *db.DB, error) {
	cfg, err := config.FromEnv()
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("建数据目录 %s：%w", cfg.DataDir, err)
	}
	opts := []db.Option{db.DefaultDev()}
	if cfg.Prod {
		opts = []db.Option{db.DefaultProd()}
	}
	d, err := db.Open(filepath.Join(cfg.DataDir, "sjtuow.sqlite3"), opts...)
	if err != nil {
		return nil, nil, err
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		d.Close()
		return nil, nil, err
	}
	return cfg, d, nil
}

func viewerOf(d *db.DB, acctSvc *accounts.Service) api.ViewerResolver {
	store := auth.NewStore(d, nil)
	return func(r *http.Request) *app.Viewer {
		c, err := r.Cookie(auth.CookieName)
		if err != nil {
			return nil
		}
		s, err := store.Lookup(r.Context(), c.Value)
		if err != nil || s == nil {
			return nil
		}
		v, _ := acctSvc.BuildViewer(r.Context(), s.UserID)
		return v
	}
}

func newNotify(d *db.DB, cfg *config.Config, contentSvc *content.Service, tournamentsSvc *tournaments.Service) *notify.Service {
	ready := func() bool {
		smtp, err := settings.NewService(d, cfg.SiteURL, cfg.FieldEncryptionKey).MailConfig(context.Background(), smtpFrom(cfg))
		return err == nil && smtp.Host != "" && smtp.FromAddr != ""
	}
	n := notify.NewService(d, cfg.SiteURL, cfg.SigningKey, ready)
	n.Register(contentSvc.AnnounceKind())
	n.Register(tournamentsSvc.AnnounceKind())
	return n
}

func smtpFrom(cfg *config.Config) mail.SMTP {
	port, _ := strconv.Atoi(os.Getenv("SMTP_PORT"))
	if port <= 0 {
		port = 587
	}
	return mail.SMTP{
		Host: os.Getenv("SMTP_HOST"), Port: port, Username: os.Getenv("SMTP_USER"), Password: os.Getenv("SMTP_PASSWORD"),
		FromName: "SJTU-OW", FromAddr: os.Getenv("SMTP_FROM"), Security: os.Getenv("SMTP_SECURITY"),
		Prefix: mail.DefaultPrefix, Allowlist: cfg.EmailAllowlist,
	}
}

func runSession() error {
	if len(os.Args) < 3 {
		return fmt.Errorf("用法：sjtuow session <邮箱>")
	}
	_, d, err := openDB()
	if err != nil {
		return err
	}
	defer d.Close()
	var id int64
	if err := d.ReadPool().QueryRowContext(context.Background(), `SELECT id FROM users WHERE email_norm = lower(?)`, os.Args[2]).Scan(&id); err != nil {
		return fmt.Errorf("找不到邮箱是 %s 的用户", os.Args[2])
	}
	token, err := auth.NewStore(d, nil).Create(context.Background(), id)
	if err != nil {
		return err
	}
	fmt.Println(token)
	return nil
}

func runVerifyEmail() error {
	if len(os.Args) < 3 {
		return fmt.Errorf("用法：sjtuow verify-email <email>")
	}
	cfg, d, err := openDB()
	if err != nil {
		return err
	}
	defer d.Close()
	if err := accounts.NewService(d, nil, cfg.SiteURL, nil, nil).VerifyUserEmailDirectly(context.Background(), os.Args[2]); err != nil {
		return err
	}
	fmt.Printf("用户 %s 邮箱已标记为已验证。\n", os.Args[2])
	return nil
}

func runBackup() error {
	cfg, d, err := openDB()
	if err != nil {
		return err
	}
	defer d.Close()
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	noUpload := fs.Bool("no-upload", false, "跳过本次异地上传")
	outPath := fs.String("out", "", "输出备份文件路径")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}
	target := *outPath
	if target == "" {
		target = filepath.Join(cfg.DataDir, "backups", fmt.Sprintf("sjtuow-%s.tar.gz", time.Now().UTC().Format("20060102-150405")))
	}
	manifest, err := ops.Backup(context.Background(), d, ops.BackupOptions{DataDir: cfg.DataDir, MediaDir: cfg.MediaDir, OutPath: target})
	if err != nil {
		return err
	}
	if target != "-" {
		fmt.Printf("备份完成：%s (大小: %d 字节, 媒体文件: %d 个, 库校验和: %s)\n", target, manifest.DatabaseSize, manifest.MediaFilesCount, manifest.DatabaseChecksum)
		storageCfg, enabled, retention, err := settings.NewService(d, cfg.SiteURL, cfg.FieldEncryptionKey).StorageConfig(context.Background())
		if err != nil {
			return fmt.Errorf("本地备份已生成，读取异地设置失败：%w", err)
		}
		status, err := ops.CompleteBackup(context.Background(), ops.OffsiteOptions{ArchivePath: target, EncryptionKey: cfg.BackupEncryptionKey, Config: storageCfg, Enabled: enabled, Skip: *noUpload, RetentionDays: retention})
		if err != nil {
			return err
		}
		if status.PruneWarning != "" {
			fmt.Fprintf(os.Stderr, "备份清理警告：%s\n", status.PruneWarning)
		}
	}
	return nil
}

func runRestore() error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "确认真正恢复替换现有数据")
	archive := fs.String("archive", "", "备份归档文件路径")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}
	archivePath := *archive
	if archivePath == "" && len(fs.Args()) > 0 {
		archivePath = fs.Arg(0)
	}
	if archivePath == "" {
		return fmt.Errorf("用法：sjtuow restore <archive.tar.gz> [--yes]")
	}
	res, err := ops.Restore(context.Background(), ops.RestoreOptions{ArchivePath: archivePath, DataDir: cfg.DataDir, MediaDir: cfg.MediaDir, Apply: *yes})
	if err != nil {
		return err
	}
	if res.DryRun {
		fmt.Printf("演练成功：归档完整有效 (数据库校验和: %s, 媒体文件: %d 个)。未执行任何替换。\n", res.Manifest.DatabaseChecksum, res.Manifest.MediaFilesCount)
	} else {
		fmt.Printf("恢复完成：已还原至 %s (数据库校验和: %s, 恢复文件: %d 个)\n", cfg.DataDir, res.Manifest.DatabaseChecksum, res.FilesRestored)
	}
	return nil
}

func runCreateSuperuser() error {
	_, d, err := openDB()
	if err != nil {
		return err
	}
	defer d.Close()
	fs := flag.NewFlagSet("createsuperuser", flag.ContinueOnError)
	email := fs.String("email", "", "超级管理员邮箱")
	nickname := fs.String("nickname", "", "昵称")
	password := fs.String("password", "", "登录密码")
	isSJTU := fs.Bool("is-sjtu", true, "是否交大校内人员")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}
	reader := bufio.NewReader(os.Stdin)
	prompt := func(val, label, def string) string {
		val = strings.TrimSpace(val)
		if val == "" {
			fmt.Print(label)
			line, _ := reader.ReadString('\n')
			val = strings.TrimSpace(line)
			if val == "" {
				val = def
			}
		}
		return val
	}
	targetEmail := prompt(*email, "邮箱: ", "")
	targetNick := prompt(*nickname, "昵称 (默认: 超级管理员): ", "超级管理员")
	targetPass := prompt(*password, "密码: ", "")
	if err := ops.CreateSuperuser(context.Background(), d, ops.SuperuserOptions{Email: targetEmail, Nickname: targetNick, Password: targetPass, IsSJTU: *isSJTU}); err != nil {
		return err
	}
	fmt.Printf("超级管理员 %s 创建成功。\n", targetEmail)
	return nil
}

func runReconcile() error {
	_, d, err := openDB()
	if err != nil {
		return err
	}
	defer d.Close()
	res, err := ops.Reconcile(context.Background(), d)
	if err != nil {
		return err
	}
	fmt.Print(res.FormatReport())
	if !res.IntegrityOK || !res.FKCheckOK {
		return fmt.Errorf("数据库一致性检查未通过")
	}
	return nil
}

func findRepoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
	}
}

func runSeed() error {
	_, d, err := openDB()
	if err != nil {
		return err
	}
	defer d.Close()
	ctx := context.Background()
	now := time.Now().UTC()
	nowStr, tomorrowStr := db.FormatUTC(now), db.FormatUTC(now.Add(24*time.Hour))
	err = d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		_, _ = tx.ExecContext(ctx, `UPDATE site_settings SET founded_on='2020-09-01T00:00:00Z',qq_group_url='https://qm.qq.com/test' WHERE id=1`)
		passHash := "$argon2id$v=19$m=65536,t=1,p=4$c29tZXNhbHQ$abcdefg"
		for _, u := range []struct {
			id    int64
			email string
			nick  string
			admin int
		}{
			{1, "member@screens.test", "星野", 0},
			{2, "captain@screens.test", "苍穹", 0},
			{3, "mate@screens.test", "白露", 0},
			{4, "officer@screens.test", "社区站长", 1},
		} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO users (id,email,email_norm,nickname,password_hash,is_sjtu,email_verified_at,agreed_terms_at,agreed_cross_border_at,is_active,is_superuser,motto,main_role,flex_roles,show_rank,show_contacts,created_at,updated_at)
				VALUES (?,?,?,?,?,1,?,?,?,1,?,'周末晚上在线，欢迎约局。','tank','support',1,1,?,?)
				ON CONFLICT(id) DO UPDATE SET email_verified_at=excluded.email_verified_at,is_superuser=excluded.is_superuser`,
				u.id, u.email, u.email, u.nick, passHash, nowStr, nowStr, nowStr, u.admin, nowStr, nowStr); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO game_accounts (id,user_id,battletag,battletag_norm,rank_tank,rank_damage,rank_support,ranks_updated_at,created_at,updated_at) VALUES (1,1,'Starfield#5123','starfield#5123',18,20,24,?,?,?) ON CONFLICT(id) DO NOTHING`, nowStr, nowStr, nowStr); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO game_accounts (id,user_id,battletag,battletag_norm,rank_tank,rank_damage,rank_support,ranks_updated_at,created_at,updated_at) VALUES (2,1,'Hoshino','hoshino',0,0,22,?,?,?) ON CONFLICT(id) DO NOTHING`, nowStr, nowStr, nowStr); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO contacts (id,user_id,type,value,created_at,updated_at) VALUES (1,1,'qq','123456789',?,?) ON CONFLICT(id) DO NOTHING`, nowStr, nowStr); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tournaments (id,title,summary,status,starts_at,registration_opens_at,registration_closes_at,created_at,updated_at)
			VALUES (1,'秋季校内娱乐赛','面向全体社员的周末娱乐对抗活动','published',?,?,?,?,?) ON CONFLICT(id) DO NOTHING`,
			tomorrowStr, db.FormatUTC(now.Add(-2*time.Hour)), tomorrowStr, nowStr, nowStr); err != nil {
			return err
		}
		_, _ = tx.ExecContext(ctx, `INSERT INTO article_categories (id,name,slug,description,sort_order,created_at,updated_at) VALUES (1,'公告','notice','社区重要通知',1,?,?) ON CONFLICT(id) DO NOTHING`, nowStr, nowStr)
		_, _ = tx.ExecContext(ctx, `INSERT INTO pages (id,slug,title,kind,live,is_public,search_public,first_published_at,last_published_at,created_at,updated_at) VALUES (10,'welcome','欢迎来到交大守望先锋社区','article',1,1,1,?,?,?,?) ON CONFLICT(id) DO NOTHING`, nowStr, nowStr, nowStr, nowStr)
		_, _ = tx.ExecContext(ctx, `INSERT INTO articles (page_id,category_id,author_id,summary,body_md,body_html,body_plain,reading_time) VALUES (10,1,4,'交大守望先锋社区正式起航。','欢迎加入交大守望先锋大家庭！','<p>欢迎加入交大守望先锋大家庭！</p>','欢迎加入交大守望先锋大家庭！',2) ON CONFLICT(page_id) DO NOTHING`)
		return nil
	})
	if err != nil {
		return err
	}
	authStore := auth.NewStore(d, nil)
	memTok, _ := authStore.Create(ctx, 1)
	offTok, _ := authStore.Create(ctx, 4)
	data, _ := json.Marshal(map[string]any{"member": memTok, "officer": offTok, "cup": 1})
	fmt.Println(string(data))
	return nil
}

func backupStatusReader(root string) backoffice.BackupStatusReader {
	return func(ctx context.Context, now time.Time) ([]string, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		status, err := ops.ReadBackupStatus(root)
		if os.IsNotExist(err) {
			return []string{"还没有任何备份，每天夜里的备份定时任务可能没设好"}, nil
		}
		if err != nil {
			return nil, err
		}
		if now.Sub(status.FinishedAt) > 36*time.Hour {
			return []string{fmt.Sprintf("最近一次备份是 %d 小时前，每天夜里的备份定时任务可能没在跑", int(now.Sub(status.FinishedAt).Hours()))}, nil
		}
		return []string{}, nil
	}
}
