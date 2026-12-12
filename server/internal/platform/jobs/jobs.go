package jobs

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

const (
	LaneMail, LaneDefault, LaneSlow                        = "mail", "default", "slow"
	StatusReady, StatusRunning, StatusDone, StatusFailed   = "ready", "running", "done", "failed"
	LockStale                                              = 120 * time.Second
	SchedPublish, SchedBackup, SchedCleanup, SchedOptimize = "publish", "backup", "cleanup", "optimize"
	SchedAssets                                            = "assets"
)

var (
	MailRetryDelays = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}
	ErrBusy         = errors.New("已经有一个 worker 在跑")
	shanghai        = time.FixedZone("Asia/Shanghai", 8*3600)
)

type (
	Job struct {
		ID                                       int64
		Kind, Args, Lane, Status                 string
		Priority, Attempts                       int
		LastError, DedupeKey                     string
		RunAfter, CreatedAt, StartedAt, Finished time.Time
	}
	Handler         func(ctx context.Context, d *db.DB, j Job) error
	ScheduleHandler func(ctx context.Context, d *db.DB, now time.Time) error
	Worker          struct {
		db       *db.DB
		clock    clock.Clock
		owner    string
		handlers map[string]Handler
		sched    map[string]ScheduleHandler
	}
)

func checkJob(j Job) error {
	if j.Lane != LaneMail && j.Lane != LaneDefault && j.Lane != LaneSlow {
		return fmt.Errorf("不认识的车道 %q", j.Lane)
	}
	if j.Kind == "" {
		return errors.New("任务没有 kind")
	}
	return nil
}
func Enqueue(ctx context.Context, tx *db.Tx, j Job, now time.Time) (int64, error) {
	if err := checkJob(j); err != nil {
		return 0, err
	}
	if j.Args == "" {
		j.Args = "{}"
	}
	if j.RunAfter.IsZero() {
		j.RunAfter = now
	}
	var dedupe any
	if j.DedupeKey != "" {
		dedupe = j.DedupeKey
	}
	var id int64
	return id, tx.QueryRowContext(ctx, `INSERT INTO jobs (kind, args, lane, priority, run_after, status, dedupe_key, created_at) VALUES (?, ?, ?, ?, ?, 'ready', ?, ?) RETURNING id`,
		j.Kind, j.Args, j.Lane, j.Priority, db.FormatUTC(j.RunAfter), dedupe, db.FormatUTC(now)).Scan(&id)
}
func ResetRunning(ctx context.Context, tx *db.Tx) error {
	return db.Exec(ctx, tx, `UPDATE jobs SET status = 'ready', started_at = NULL WHERE status = 'running'`)
}
func load(ctx context.Context, tx *db.Tx, id int64) (Job, error) {
	var j Job
	var runAfter, created string
	var dedupe, started, finished sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT id, kind, args, lane, priority, run_after, status, attempts, last_error, dedupe_key, created_at, started_at, finished_at FROM jobs WHERE id = ?`, id).
		Scan(&j.ID, &j.Kind, &j.Args, &j.Lane, &j.Priority, &runAfter, &j.Status, &j.Attempts, &j.LastError, &dedupe, &created, &started, &finished); err != nil {
		return Job{}, err
	}
	var err1, err2, err3, err4 error
	j.RunAfter, err1 = db.ParseUTC(runAfter)
	j.CreatedAt, err2 = db.ParseUTC(created)
	j.DedupeKey = dedupe.String
	if started.Valid {
		j.StartedAt, err3 = db.ParseUTC(started.String)
	}
	if finished.Valid {
		j.Finished, err4 = db.ParseUTC(finished.String)
	}
	return j, errors.Join(err1, err2, err3, err4)
}
func Claim(ctx context.Context, tx *db.Tx, lane string, now time.Time) (Job, bool, error) {
	var id int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM jobs WHERE lane = ? AND status = 'ready' AND run_after <= ? ORDER BY priority DESC, run_after, id LIMIT 1`, lane, db.FormatUTC(now)).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Job{}, false, nil
		}
		return Job{}, false, err
	}
	if err := db.Exec(ctx, tx, `UPDATE jobs SET status = 'running', attempts = attempts + 1, started_at = ? WHERE id = ?`, db.FormatUTC(now), id); err != nil {
		return Job{}, false, err
	}
	j, err := load(ctx, tx, id)
	return j, err == nil, err
}
func Succeed(ctx context.Context, tx *db.Tx, id int64, now time.Time) error {
	return db.Exec(ctx, tx, `UPDATE jobs SET status = 'done', finished_at = ?, last_error = '' WHERE id = ?`, db.FormatUTC(now), id)
}
func Fail(ctx context.Context, tx *db.Tx, id int64, now time.Time, cause error) error {
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	j, err := load(ctx, tx, id)
	if err != nil {
		return err
	}
	if j.Lane == LaneMail && j.Attempts >= 1 && j.Attempts <= len(MailRetryDelays) {
		return db.Exec(ctx, tx, `UPDATE jobs SET status = 'ready', run_after = ?, last_error = ?, started_at = NULL WHERE id = ?`, db.FormatUTC(now.Add(MailRetryDelays[j.Attempts-1])), msg, id)
	}
	return db.Exec(ctx, tx, `UPDATE jobs SET status = 'failed', finished_at = ?, last_error = ? WHERE id = ?`, db.FormatUTC(now), msg, id)
}
func Cleanup(ctx context.Context, d *db.DB, now time.Time) error {
	return d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		st := tx.Step(ctx)
		st.Exec(`DELETE FROM jobs WHERE status IN ('done', 'failed') AND finished_at < ?`, db.FormatUTC(now.Add(-30*24*time.Hour)))
		st.Exec(`DELETE FROM sessions WHERE expires_at < ?`, db.FormatUTC(now))
		st.Exec(`DELETE FROM idempotency_keys WHERE created_at < ?`, db.FormatUTC(now.Add(-24*time.Hour)))
		st.Exec(`DELETE FROM rate_counters WHERE substr(bucket, instr(bucket, '|') + 1) < ?`, now.Add(-48*time.Hour).UTC().Format("20060102T1504"))
		st.Exec(`DELETE FROM held_letters WHERE created_at < ?`, db.FormatUTC(now.Add(-30*24*time.Hour)))
		return st.Err
	})
}
func TryLock(ctx context.Context, tx *db.Tx, owner string, now time.Time) error {
	ts := db.FormatUTC(now)
	st := tx.Step(ctx)
	var n int64
	st.ExecRows(&n, `INSERT INTO worker_lock (id, owner, heartbeat_at) VALUES (1, ?, ?) ON CONFLICT (id) DO UPDATE SET owner = excluded.owner, heartbeat_at = excluded.heartbeat_at WHERE worker_lock.owner = excluded.owner OR worker_lock.heartbeat_at < ?`, owner, ts, db.FormatUTC(now.Add(-LockStale)))
	if n == 0 && st.Err == nil {
		return ErrBusy
	}
	st.Exec(`INSERT INTO worker_status (id, started_at, heartbeat_at) VALUES (1, ?, ?) ON CONFLICT (id) DO UPDATE SET started_at = excluded.started_at, heartbeat_at = excluded.heartbeat_at`, ts, ts)
	return st.Err
}
func Heartbeat(ctx context.Context, tx *db.Tx, owner string, now time.Time) error {
	ts := db.FormatUTC(now)
	st := tx.Step(ctx)
	var n int64
	st.ExecRows(&n, `UPDATE worker_lock SET heartbeat_at = ? WHERE id = 1 AND owner = ?`, ts, owner)
	if n == 0 && st.Err == nil {
		return ErrBusy
	}
	st.Exec(`UPDATE worker_status SET heartbeat_at = ? WHERE id = 1`, ts)
	return st.Err
}
func Unlock(ctx context.Context, tx *db.Tx, owner string) error {
	return db.Exec(ctx, tx, `DELETE FROM worker_lock WHERE id = 1 AND owner = ?`, owner)
}
func dailySlot(now time.Time, hour, minute int) time.Time {
	loc := now.In(shanghai)
	slot := time.Date(loc.Year(), loc.Month(), loc.Day(), hour, minute, 0, 0, shanghai)
	if loc.Before(slot) {
		slot = slot.AddDate(0, 0, -1)
	}
	return slot
}
func Due(name string, now, last time.Time) bool {
	if now.IsZero() {
		return false
	}
	missed := func(slot time.Time) bool { return !now.Before(slot) && last.Before(slot) }
	switch name {
	case SchedPublish:
		return last.IsZero() || now.Sub(last) >= 30*time.Second
	case SchedBackup:
		return missed(dailySlot(now, 3, 0))
	case SchedCleanup:
		return missed(dailySlot(now, 4, 0))
	case SchedAssets:
		return missed(dailySlot(now, 4, 40))
	case SchedOptimize:
		slot := dailySlot(now, 4, 30)
		for slot.Weekday() != time.Sunday {
			slot = slot.AddDate(0, 0, -1)
		}
		if now.Before(slot) {
			slot = slot.AddDate(0, 0, -7)
		}
		return missed(slot)
	}
	return false
}
func New(d *db.DB, c clock.Clock) *Worker {
	if c == nil {
		c = clock.System{}
	}
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return &Worker{
		db: d, clock: c, owner: hex.EncodeToString(buf[:]), handlers: map[string]Handler{},
		sched: map[string]ScheduleHandler{
			SchedCleanup: Cleanup,
			SchedOptimize: func(ctx context.Context, d *db.DB, _ time.Time) error {
				return errors.Join(db.Exec(ctx, d.WritePool(), `PRAGMA optimize`), db.Exec(ctx, d.WritePool(), `PRAGMA wal_checkpoint(TRUNCATE)`))
			},
		},
	}
}
func (w *Worker) Handle(kind string, h Handler)             { w.handlers[kind] = h }
func (w *Worker) OnSchedule(name string, h ScheduleHandler) { w.sched[name] = h }
func (w *Worker) Lock(ctx context.Context, now time.Time) error {
	return w.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		return errors.Join(TryLock(ctx, tx, w.owner, now), ResetRunning(ctx, tx))
	})
}
func (w *Worker) Run(ctx context.Context, every time.Duration) error {
	if every <= 0 {
		every = time.Second
	}
	if err := w.Lock(ctx, w.clock.Now()); err != nil {
		return err
	}
	tk := time.NewTicker(every)
	defer tk.Stop()
	for {
		if err := w.Tick(ctx, w.clock.Now()); err != nil {
			slog.Error("worker 这一轮没做完", "err", err.Error())
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
		}
	}
}
func (w *Worker) Tick(ctx context.Context, now time.Time) error {
	if err := w.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error { return Heartbeat(ctx, tx, w.owner, now) }); err != nil {
		return err
	}
	var errs []error
	for _, lane := range []string{LaneMail, LaneDefault, LaneSlow} {
		if err := w.drainOne(ctx, lane, now); err != nil {
			errs = append(errs, err)
		}
	}
	last := map[string]time.Time{}
	if _, err := db.QueryAll(ctx, w.db.ReadPool(), func(sc db.Scanner) (string, error) {
		var name, at string
		err := sc.Scan(&name, &at)
		if t, perr := db.ParseUTC(at); err == nil && perr == nil {
			last[name] = t
		}
		return name, err
	}, `SELECT name, last_run_at FROM schedule_runs`); err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, name := range []string{SchedPublish, SchedBackup, SchedCleanup, SchedOptimize, SchedAssets} {
		if !Due(name, now, last[name]) {
			continue
		}
		if h := w.sched[name]; h != nil {
			if err := h(ctx, w.db, now); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
				continue
			}
		}
		if err := w.db.ExecTx(ctx, `INSERT INTO schedule_runs (name, last_run_at) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET last_run_at = excluded.last_run_at`, name, db.FormatUTC(now)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
func (w *Worker) drainOne(ctx context.Context, lane string, now time.Time) error {
	var job Job
	var ok bool
	if err := w.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		var err error
		job, ok, err = Claim(ctx, tx, lane, now)
		return err
	}); err != nil || !ok {
		return err
	}
	cause := fmt.Errorf("没有处理函数 %s", job.Kind)
	if h := w.handlers[job.Kind]; h != nil {
		cause = h(ctx, w.db, job)
	}
	return w.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		if cause != nil {
			return Fail(ctx, tx, job.ID, now, cause)
		}
		return Succeed(ctx, tx, job.ID, now)
	})
}
