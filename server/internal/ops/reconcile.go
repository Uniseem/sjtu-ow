package ops

import (
	"context"
	"fmt"
	"strings"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

type ReconcileResult struct {
	IntegrityOK  bool             `json:"integrity_ok"`
	FKCheckOK    bool             `json:"fk_check_ok"`
	FKViolations []string         `json:"fk_violations,omitempty"`
	UserStats    map[string]int64 `json:"user_stats"`
	DomainStats  map[string]int64 `json:"domain_stats"`
	OverallOK    bool             `json:"overall_ok"`
}

func Reconcile(ctx context.Context, d *db.DB) (*ReconcileResult, error) {
	if d == nil {
		return nil, fmt.Errorf("数据库连接为空")
	}
	q := d.ReadPool()
	res := &ReconcileResult{
		UserStats:   make(map[string]int64),
		DomainStats: make(map[string]int64),
		OverallOK:   true,
	}
	var integrity string
	if err := q.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&integrity); err != nil || integrity != "ok" {
		res.OverallOK = false
		return res, fmt.Errorf("PRAGMA integrity_check 失败: %s (err: %v)", integrity, err)
	}
	res.IntegrityOK = true

	rows, err := q.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return res, err
	}
	res.FKCheckOK = true
	for rows.Next() {
		var table, parent string
		var rowid, fkid int64
		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			rows.Close()
			return res, err
		}
		res.FKCheckOK, res.OverallOK = false, false
		res.FKViolations = append(res.FKViolations, fmt.Sprintf("表 %s rowid=%d 父表 %s", table, rowid, parent))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}

	for _, m := range []struct {
		name, query string
		user        bool
	}{
		{"total_users", "SELECT count(*) FROM users", true},
		{"active_users", "SELECT count(*) FROM users WHERE is_active=1", true},
		{"superusers", "SELECT count(*) FROM users WHERE is_superuser=1", true},
		{"articles_published", "SELECT count(*) FROM articles a JOIN pages p ON p.id=a.page_id WHERE p.live=1", false},
		{"tournaments_active", "SELECT count(*) FROM tournaments WHERE status='published'", false},
		{"individual_signups", "SELECT count(*) FROM individual_signups", false},
		{"comments_normal", "SELECT count(*) FROM comments WHERE is_hidden=0", false},
	} {
		var count int64
		if err := q.QueryRowContext(ctx, m.query).Scan(&count); err != nil {
			return res, fmt.Errorf("健康检查指标 %s 读取失败: %w", m.name, err)
		}
		if m.user {
			res.UserStats[m.name] = count
		} else {
			res.DomainStats[m.name] = count
		}
	}
	return res, nil
}

func statusBadge(ok bool) string {
	if ok {
		return "[PASS]"
	}
	return "[FAIL]"
}

func (r *ReconcileResult) FormatReport() string {
	var sb strings.Builder
	sb.WriteString("=== SJTU-OW 数据库一致性报告 ===\n")
	sb.WriteString(fmt.Sprintf("综合自检结果: %s\n", statusBadge(r.OverallOK)))
	sb.WriteString(fmt.Sprintf("PRAGMA integrity_check: %s\n", statusBadge(r.IntegrityOK)))
	sb.WriteString(fmt.Sprintf("PRAGMA foreign_key_check: %s\n", statusBadge(r.FKCheckOK)))
	for _, v := range r.FKViolations {
		sb.WriteString("  - " + v + "\n")
	}
	sb.WriteString("--- 业务领域状态指标 ---\n")
	for k, v := range r.DomainStats {
		sb.WriteString(fmt.Sprintf("  %-22s: %d\n", k, v))
	}
	return sb.String()
}
