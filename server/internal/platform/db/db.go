package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	dbmigrations "github.com/Uniseem/sjtu-ow/server/db"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

const utcLayout = "2006-01-02T15:04:05.000000"

var (
	ErrSlowTx = errors.New("写事务超过看门狗阈值，已回滚")
	readPools sync.Map
)

type (
	watchdog   struct{ failAfter, warnAfter time.Duration }
	cacheEntry struct {
		gen uint64
		exp int64
		val any
	}
	DB struct {
		write, read *sql.DB
		lockFile    *os.File
		mu          sync.Mutex
		cache       sync.Map
		gen         atomic.Uint64
		wd          watchdog
		path        string
	}
	Tx     struct{ *sql.Tx }
	Option func(*DB)
	DBTX   interface {
		ExecContext(context.Context, string, ...any) (sql.Result, error)
		QueryContext(context.Context, string, ...any) (*sql.Rows, error)
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}
	Counter struct{ n atomic.Int64 }
	counted struct {
		inner DBTX
		c     *Counter
	}
	Scanner     interface{ Scan(dest ...any) error }
	errParseUTC struct{ s string }
	Step        struct {
		Ctx context.Context
		Q   DBTX
		Err error
	}
)

func WithWatchdog(failAfter, warnAfter time.Duration) Option {
	return func(d *DB) { d.wd = watchdog{failAfter: failAfter, warnAfter: warnAfter} }
}
func DefaultDev() Option                        { return WithWatchdog(time.Second, 0) }
func DefaultProd() Option                       { return WithWatchdog(0, 200*time.Millisecond) }
func (d *DB) ReadPool() *sql.DB                 { return d.read }
func (d *DB) WritePool() *sql.DB                { return d.write }
func (c *Counter) Add()                         { c.n.Add(1) }
func (c *Counter) Count() int64                 { return c.n.Load() }
func (c *Counter) Counted(inner DBTX) DBTX      { return counted{inner: inner, c: c} }
func (e errParseUTC) Error() string             { return "不是库里存的时间格式：" + e.s }
func FormatUTC(t time.Time) string              { return t.UTC().Format(utcLayout) + "Z" }
func MustTime(s string) time.Time               { t, _ := ParseUTC(s); return t }
func NewStep(ctx context.Context, q DBTX) *Step { return &Step{Ctx: ctx, Q: q} }
func (tx *Tx) Step(ctx context.Context) *Step   { return &Step{Ctx: ctx, Q: tx} }
func (w counted) ExecContext(ctx context.Context, q string, a ...any) (sql.Result, error) {
	w.c.Add()
	return w.inner.ExecContext(ctx, q, a...)
}
func (w counted) QueryContext(ctx context.Context, q string, a ...any) (*sql.Rows, error) {
	w.c.Add()
	return w.inner.QueryContext(ctx, q, a...)
}
func (w counted) QueryRowContext(ctx context.Context, q string, a ...any) *sql.Row {
	w.c.Add()
	return w.inner.QueryRowContext(ctx, q, a...)
}
func dsn(path string, write bool) string {
	q := "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-32000)"
	if write {
		q = "_txlock=immediate&" + q
	} else {
		q += "&mode=ro&_pragma=mmap_size(134217728)"
	}
	return "file:" + path + "?" + q
}
func Open(path string, opts ...Option) (*DB, error) {
	d := &DB{path: path, wd: watchdog{failAfter: time.Second}}
	for _, opt := range opts {
		opt(d)
	}
	w, err := sql.Open("sqlite", dsn(path, true))
	if err != nil {
		return nil, fmt.Errorf("打开写池：%w", err)
	}
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)
	if err := w.Ping(); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("连不上数据库 %s：%w", path, err)
	}
	r, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("打开读池：%w", err)
	}
	rp := max(4, min(8, runtime.NumCPU()))
	r.SetMaxOpenConns(rp)
	r.SetMaxIdleConns(rp)
	lock, err := os.OpenFile(path+".wlock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		_ = w.Close()
		_ = r.Close()
		return nil, fmt.Errorf("建写锁文件：%w", err)
	}
	d.write, d.read, d.lockFile = w, r, lock
	readPools.Store(r, d)
	return d, nil
}
func (d *DB) Invalidate() {
	if d != nil {
		d.gen.Add(1)
		d.cache.Clear()
	}
}
func Owner(q DBTX) *DB {
	v, _ := readPools.Load(q)
	d, _ := v.(*DB)
	return d
}
func (d *DB) Close() error {
	readPools.Delete(d.read)
	d.Invalidate()
	return errors.Join(d.write.Close(), d.read.Close(), d.lockFile.Close())
}
func (d *DB) WriteTx(ctx context.Context, fn func(context.Context, *Tx) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	start := time.Now()
	var fired atomic.Bool
	if d.wd.failAfter > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		timer := time.AfterFunc(d.wd.failAfter, func() { fired.Store(true); cancel() })
		defer timer.Stop()
	}
	if err := syscall.Flock(int(d.lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("拿跨进程写锁：%w", err)
	}
	defer func() { _ = syscall.Flock(int(d.lockFile.Fd()), syscall.LOCK_UN) }()
	tx, err := d.write.BeginTx(ctx, nil)
	if err != nil {
		if fired.Load() {
			return fmt.Errorf("%w（开事务前等锁超过 %s）", ErrSlowTx, d.wd.failAfter)
		}
		return fmt.Errorf("开写事务：%w", err)
	}
	fnErr, afterFn := fn(ctx, &Tx{tx}), time.Since(start)
	if d.wd.failAfter > 0 && (afterFn > d.wd.failAfter || (fnErr != nil && fired.Load())) {
		_ = tx.Rollback()
		return fmt.Errorf("%w（%s 超过 %s）", ErrSlowTx, afterFn.Round(time.Millisecond), d.wd.failAfter)
	}
	if fnErr != nil {
		_ = tx.Rollback()
		return fnErr
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交写事务：%w", err)
	}
	d.Invalidate()
	if w := d.wd.warnAfter; w > 0 && time.Since(start) > w {
		slog.WarnContext(ctx, "写事务偏慢", "elapsed", time.Since(start).String(), "threshold", w.String())
	}
	return nil
}
func newProvider(d *DB) (*goose.Provider, error) {
	fsys, err := fs.Sub(dbmigrations.FS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("嵌入的迁移目录：%w", err)
	}
	return goose.NewProvider(goose.DialectSQLite3, d.write, fsys)
}
func Migrate(ctx context.Context, d *DB) error {
	p, err := newProvider(d)
	if err == nil {
		_, err = p.Up(ctx)
		d.Invalidate()
	}
	return err
}
func Version(ctx context.Context, d *DB) (int64, error) {
	p, err := newProvider(d)
	if err != nil {
		return 0, err
	}
	return p.GetDBVersion(ctx)
}
func ParseUTC(s string) (time.Time, error) {
	for _, layout := range []string{utcLayout + "Z07:00", utcLayout, "2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05", "2006-01-02 15:04:05.000000Z07:00", "2006-01-02 15:04:05.000000", "2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errParseUTC{s}
}
func NullTime(ns sql.NullString) *time.Time {
	if ns.Valid && ns.String != "" {
		if t, err := ParseUTC(ns.String); err == nil {
			return &t
		}
	}
	return nil
}
func TimeArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return FormatUTC(*t)
}
func NullInt64(n sql.NullInt64) *int64 {
	if n.Valid {
		return &n.Int64
	}
	return nil
}
func NullInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}
func IDArg(p *int64) any {
	if p != nil && *p > 0 {
		return *p
	}
	return nil
}
func BoolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
func InClause(ids []int64) (string, []any) {
	if len(ids) == 0 {
		return "", nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(ids)), ","), args
}
func QueryAll[T any](ctx context.Context, q DBTX, scan func(Scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func QueryCol[T any](ctx context.Context, q DBTX, query string, args ...any) ([]T, error) {
	return QueryAll(ctx, q, func(r Scanner) (T, error) { var v T; return v, r.Scan(&v) }, query, args...)
}
func QueryOpt[T any](ctx context.Context, q DBTX, scan func(Scanner) (T, error), query string, args ...any) (*T, error) {
	item, err := scan(q.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return nil, err
	}
	return &item, nil
}
func (s *Step) Exec(query string, args ...any) {
	if s.Err == nil {
		_, s.Err = s.Q.ExecContext(s.Ctx, query, args...)
	}
}
func (s *Step) Scan(query string, args []any, dest ...any) {
	if s.Err == nil {
		s.Err = s.Q.QueryRowContext(s.Ctx, query, args...).Scan(dest...)
	}
}
func (s *Step) ScanOpt(query string, args []any, dest ...any) bool {
	if s.Err != nil {
		return false
	}
	err := s.Q.QueryRowContext(s.Ctx, query, args...).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	s.Err = err
	return err == nil
}
func (s *Step) Do(fn func() error) { Run(&s.Err, fn) }
func (s *Step) Count(dst *int, q string, a ...any) {
	Assign(&s.Err, dst, func() (int, error) { return Count(s.Ctx, s.Q, q, a...) })
}
func (s *Step) InsertID(d *int64, q string, a ...any) {
	Assign(&s.Err, d, func() (int64, error) { return InsertID(s.Ctx, s.Q, q, a...) })
}
func (s *Step) ExecRows(d *int64, q string, a ...any) {
	Assign(&s.Err, d, func() (int64, error) { return ExecRows(s.Ctx, s.Q, q, a...) })
}
func Exec(ctx context.Context, q DBTX, query string, args ...any) error {
	_, err := q.ExecContext(ctx, query, args...)
	return err
}
func (d *DB) ExecTx(ctx context.Context, query string, args ...any) error {
	return d.WriteTx(ctx, func(ctx context.Context, tx *Tx) error { return Exec(ctx, tx, query, args...) })
}
func Count(ctx context.Context, q DBTX, query string, args ...any) (int, error) {
	var n int
	return n, q.QueryRowContext(ctx, query, args...).Scan(&n)
}
func InsertID(ctx context.Context, q DBTX, query string, args ...any) (int64, error) {
	res, err := q.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
func ExecRows(ctx context.Context, q DBTX, query string, args ...any) (int64, error) {
	res, err := q.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
func Assign[T any](errp *error, dst *T, fn func() (T, error)) {
	if *errp == nil {
		*dst, *errp = fn()
	}
}
func Run(errp *error, fn func() error) {
	if *errp == nil {
		*errp = fn()
	}
}
func Cached[T any](d *DB, key string, fn func() (T, error)) (T, error) {
	if d == nil {
		return fn()
	}
	gen, now := d.gen.Load(), time.Now().UnixNano()
	if raw, ok := d.cache.Load(key); ok {
		if e := raw.(cacheEntry); e.gen == gen && now < e.exp {
			return e.val.(T), nil
		}
	}
	val, err := fn()
	if err == nil && d.gen.Load() == gen {
		d.cache.Store(key, cacheEntry{gen: gen, exp: time.Now().Add(2 * time.Second).UnixNano(), val: val})
	}
	return val, err
}
func Parallel(fns ...func() error) error {
	if len(fns) <= 1 {
		if len(fns) == 1 {
			return fns[0]()
		}
		return nil
	}
	errs, wg := make([]error, len(fns)), sync.WaitGroup{}
	wg.Add(len(fns))
	for i, fn := range fns {
		go func(i int, fn func() error) { defer wg.Done(); errs[i] = fn() }(i, fn)
	}
	wg.Wait()
	return errors.Join(errs...)
}
