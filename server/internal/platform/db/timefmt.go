package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

const utcLayout = "2006-01-02T15:04:05.000000"

func FormatUTC(t time.Time) string { return t.UTC().Format(utcLayout) + "Z" }

func ParseUTC(s string) (time.Time, error) {
	for _, layout := range []string{
		utcLayout + "Z07:00", utcLayout, "2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05",
		"2006-01-02 15:04:05.000000Z07:00", "2006-01-02 15:04:05.000000",
		"2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errParseUTC{s}
}

type errParseUTC struct{ s string }

func (e errParseUTC) Error() string { return "不是库里存的时间格式：" + e.s }

type Scanner interface{ Scan(dest ...any) error }

func MustTime(s string) time.Time { t, _ := ParseUTC(s); return t }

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
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func NullInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func IDArg(p *int64) any {
	if p == nil || *p <= 0 {
		return nil
	}
	return *p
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

func QueryOpt[T any](ctx context.Context, q DBTX, scan func(Scanner) (T, error), query string, args ...any) (*T, error) {
	item, err := scan(q.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

type Step struct {
	Ctx context.Context
	Q   DBTX
	Err error
}

func (tx *Tx) Step(ctx context.Context) *Step { return &Step{Ctx: ctx, Q: tx} }

func (s *Step) Exec(query string, args ...any) {
	if s.Err == nil {
		_, s.Err = s.Q.ExecContext(s.Ctx, query, args...)
	}
}

func (s *Step) Do(fn func() error) {
	if s.Err == nil {
		s.Err = fn()
	}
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
