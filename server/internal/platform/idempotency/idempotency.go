package idempotency

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

const TTL = 24 * time.Hour

type Outcome int

const (
	Created Outcome = iota
	Replay
	Busy
	Mismatch
)

type (
	Receipt struct {
		Status int
		Body   []byte
	}
	Store struct {
		db    *db.DB
		clock clock.Clock
	}
)

func NewStore(d *db.DB, c clock.Clock) *Store {
	if c == nil {
		c = clock.System{}
	}
	return &Store{db: d, clock: c}
}

func (s *Store) Claim(ctx context.Context, userID int64, key, method, path string) (Outcome, *Receipt, error) {
	now, outcome := s.clock.Now(), Created
	var receipt *Receipt
	err := s.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		var status int
		var body, m, p, createdAt string
		err := tx.QueryRowContext(ctx, `SELECT status, response, method, path, created_at FROM idempotency_keys WHERE user_id = ? AND key = ?`, userID, key).
			Scan(&status, &body, &m, &p, &createdAt)
		if errors.Is(err, sql.ErrNoRows) {
			_, err = tx.ExecContext(ctx, `INSERT INTO idempotency_keys (user_id, key, method, path, status, response, created_at) VALUES (?, ?, ?, ?, 0, '', ?)`,
				userID, key, method, path, db.FormatUTC(now))
			return err
		}
		if err != nil {
			return err
		}
		if created, perr := db.ParseUTC(createdAt); perr == nil && now.Sub(created) > TTL {
			_, err = tx.ExecContext(ctx, `UPDATE idempotency_keys SET method = ?, path = ?, status = 0, response = '', created_at = ? WHERE user_id = ? AND key = ?`,
				method, path, db.FormatUTC(now), userID, key)
			return err
		}
		if m != method || p != path {
			outcome = Mismatch
		} else if status == 0 {
			outcome = Busy
		} else {
			outcome, receipt = Replay, &Receipt{Status: status, Body: []byte(body)}
		}
		return nil
	})
	return outcome, receipt, err
}

func (s *Store) Complete(ctx context.Context, userID int64, key string, status int, body []byte) error {
	return s.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE idempotency_keys SET status = ?, response = ?, created_at = ? WHERE user_id = ? AND key = ? AND status = 0`,
			status, string(body), db.FormatUTC(s.clock.Now()), userID, key)
		return err
	})
}

func (s *Store) Release(ctx context.Context, userID int64, key string) error {
	return s.db.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM idempotency_keys WHERE user_id = ? AND key = ? AND status = 0`, userID, key)
		return err
	})
}
