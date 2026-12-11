package health

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"syscall"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

const (
	DiskMinFree    = 0.20
	HeartbeatStale = 120 * time.Second
	BacklogAfter   = 10 * time.Minute
)

type (
	Result struct {
		Status string           `json:"status"`
		Checks map[string]Check `json:"checks"`
		OK     bool             `json:"-"`
	}
	Check struct {
		OK     bool   `json:"ok"`
		Detail string `json:"detail,omitempty"`
	}
	probeRollback struct{}
)

func (probeRollback) Error() string { return "health probe rollback" }

var readDisk = func(path string) (uint64, uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), uint64(st.Blocks) * uint64(st.Bsize), nil
}

func Report(ctx context.Context, d *db.DB, dataDir string, now time.Time, detail bool) Result {
	checks := map[string]Check{
		"database":         checkDatabase(ctx, d),
		"disk":             checkDisk(dataDir),
		"worker_heartbeat": checkHeartbeat(ctx, d, now),
		"task_backlog":     checkBacklog(ctx, d, now),
	}
	ok := true
	for name, c := range checks {
		ok = ok && c.OK
		if !detail {
			c.Detail = ""
			checks[name] = c
		}
	}
	status := "ok"
	if !ok {
		status = "error"
	}
	return Result{Status: status, Checks: checks, OK: ok}
}

func checkDatabase(ctx context.Context, d *db.DB) Check {
	err := d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO health_probe (token) VALUES ('__healthz__')`); err != nil {
			return err
		}
		if n, err := db.Count(ctx, tx, `SELECT COUNT(*) FROM health_probe WHERE token = '__healthz__'`); err != nil {
			return err
		} else if n != 1 {
			return fmt.Errorf("database write did not persist")
		}
		return probeRollback{}
	})
	if errors.Is(err, probeRollback{}) {
		return Check{OK: true, Detail: "ok"}
	}
	if err == nil {
		return Check{OK: false, Detail: "probe committed"}
	}
	return Check{OK: false, Detail: err.Error()}
}

func checkDisk(path string) Check {
	free, total, err := readDisk(path)
	if err != nil {
		return Check{OK: false, Detail: err.Error()}
	}
	ratio := 0.0
	if total > 0 {
		ratio = float64(free) / float64(total)
	}
	if total == 0 || free*5 <= total {
		return Check{OK: false, Detail: fmt.Sprintf("free space %.1f%% is at or below %.0f%%", ratio*100, DiskMinFree*100)}
	}
	return Check{OK: true, Detail: fmt.Sprintf("free space %.1f%%", ratio*100)}
}

func checkHeartbeat(ctx context.Context, d *db.DB, now time.Time) Check {
	var raw string
	if d.ReadPool().QueryRowContext(ctx, `SELECT heartbeat_at FROM worker_status WHERE id = 1`).Scan(&raw) != nil {
		return Check{OK: false, Detail: "心跳缺失"}
	}
	stamp, err := db.ParseUTC(raw)
	if err != nil {
		return Check{OK: false, Detail: "心跳无效"}
	}
	if age := now.Sub(stamp); age > HeartbeatStale {
		return Check{OK: false, Detail: fmt.Sprintf("心跳过期（%d 秒未更新）", int(age.Seconds()))}
	} else {
		return Check{OK: true, Detail: fmt.Sprintf("ok (%ds ago)", int(age.Seconds()))}
	}
}

func checkBacklog(ctx context.Context, d *db.DB, now time.Time) Check {
	n, err := db.Count(ctx, d.ReadPool(), `SELECT COUNT(*) FROM jobs WHERE status = 'ready' AND run_after < ?`, db.FormatUTC(now.Add(-BacklogAfter)))
	if err != nil {
		return Check{OK: false, Detail: err.Error()}
	}
	if n > 0 {
		return Check{OK: false, Detail: fmt.Sprintf("%d 个任务等待超过 10 分钟", n)}
	}
	return Check{OK: true, Detail: "ok"}
}

func Handler(d *db.DB, dataDir string, now func() time.Time, detail func(*http.Request) bool) http.Handler {
	if now == nil {
		now = time.Now
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		res := Report(r.Context(), d, dataDir, now().UTC(), detail != nil && detail(r))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if !res.OK {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(res)
	})
}
