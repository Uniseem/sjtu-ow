package outbox

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/jobs"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
)

const (
	KindLetter = "mail.letter"
	Wait       = 7 * 24 * time.Hour
)

type (
	ConfigReader func(context.Context) (mail.SMTP, error)
	payload      struct {
		Letter  mail.Letter `json:"letter"`
		To      mail.Person `json:"to"`
		SiteURL string      `json:"site_url"`
	}
)

func Open(actorID int64) *app.LetterBatch {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return &app.LetterBatch{Key: hex.EncodeToString(b[:]), ActorID: actorID}
}

func canon(l mail.Letter) mail.Letter {
	if l.Paragraphs == nil {
		l.Paragraphs = []string{}
	}
	if l.Facts == nil {
		l.Facts = [][2]string{}
	}
	if l.Items == nil {
		l.Items = [][2]string{}
	}
	if len(l.Action) == 0 {
		l.Action = nil
	}
	if l.ItemLink == "" {
		l.ItemLink = "打开"
	}
	return l
}

func recipientsJSON(ps []mail.Person) string {
	pairs := make([][2]string, len(ps))
	for i, p := range ps {
		pairs[i] = [2]string{p.Address, p.Name}
	}
	b, _ := json.Marshal(pairs)
	return string(b)
}

func parseRecipients(raw string) []mail.Person {
	var pairs [][2]string
	if json.Unmarshal([]byte(raw), &pairs) != nil {
		return nil
	}
	out := make([]mail.Person, len(pairs))
	for i, p := range pairs {
		out[i] = mail.Person{Address: p[0], Name: p[1]}
	}
	return out
}

func enqueue(ctx context.Context, tx *db.Tx, siteURL string, letter mail.Letter, people []mail.Person, now time.Time) (int, error) {
	for i, p := range people {
		raw, err := json.Marshal(payload{Letter: letter, To: p, SiteURL: siteURL})
		if err != nil {
			return i, err
		}
		if _, err := jobs.Enqueue(ctx, tx, jobs.Job{Kind: KindLetter, Lane: jobs.LaneMail, Args: string(raw)}, now); err != nil {
			return i, err
		}
	}
	return len(people), nil
}

func Send(ctx context.Context, tx *db.Tx, batch *app.LetterBatch, siteURL string, letter mail.Letter, recipients []mail.Person, now time.Time) (int, error) {
	people := mail.People(recipients)
	if len(people) == 0 {
		return 0, nil
	}
	letter = canon(letter)
	if batch == nil || batch.ActorID == 0 {
		return enqueue(ctx, tx, siteURL, letter, people, now)
	}
	body, err := json.Marshal(letter)
	if err != nil {
		return 0, err
	}
	var existingID int64
	var existingRecs string
	err = tx.QueryRowContext(ctx, `SELECT id, recipients FROM held_letters WHERE batch = ? AND state = 'waiting' AND letter = ?`, batch.Key, string(body)).Scan(&existingID, &existingRecs)
	if err == nil {
		have := parseRecipients(existingRecs)
		seen := map[string]bool{}
		for _, p := range have {
			seen[p.Address] = true
		}
		for _, p := range people {
			if !seen[p.Address] {
				have, seen[p.Address] = append(have, p), true
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE held_letters SET recipients = ? WHERE id = ?`, recipientsJSON(have), existingID)
		return 0, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO held_letters (batch, actor_id, letter, recipients, state, created_at) VALUES (?, ?, ?, ?, 'waiting', ?)`,
		batch.Key, batch.ActorID, string(body), recipientsJSON(people), db.FormatUTC(now)); err != nil {
		return 0, err
	}
	batch.Held++
	return 0, nil
}

func Decide(ctx context.Context, tx *db.Tx, actorID int64, batchKey string, keep []int64, anyone bool, siteURL string, now time.Time) (int, int, error) {
	keepSet := map[int64]bool{}
	for _, id := range keep {
		keepSet[id] = true
	}
	q, args := `SELECT id, letter, recipients FROM held_letters WHERE batch = ?`, []any{batchKey}
	if !anyone {
		q += ` AND actor_id = ? AND created_at >= ?`
		args = append(args, actorID, db.FormatUTC(now.Add(-Wait)))
	}
	type row struct {
		id           int64
		letter, recs string
	}
	list, err := db.QueryAll(ctx, tx, func(sc db.Scanner) (row, error) {
		var r row
		return r, sc.Scan(&r.id, &r.letter, &r.recs)
	}, q, args...)
	if err != nil {
		return 0, 0, err
	}
	letters, people := 0, 0
	for _, r := range list {
		state := "skipped"
		if keepSet[r.id] {
			state = "sent"
		}
		n, err := db.ExecRows(ctx, tx, `UPDATE held_letters SET state = ?, decided_at = ? WHERE id = ? AND state = 'waiting'`, state, db.FormatUTC(now), r.id)
		if err != nil {
			return letters, people, err
		}
		if n == 0 || state != "sent" {
			continue
		}
		var letter mail.Letter
		if err := json.Unmarshal([]byte(r.letter), &letter); err != nil {
			return letters, people, err
		}
		queued, err := enqueue(ctx, tx, siteURL, letter, parseRecipients(r.recs), now)
		if err != nil {
			return letters, people, err
		}
		letters++
		people += queued
	}
	return letters, people, nil
}

func SendAll(ctx context.Context, tx *db.Tx, batchKey, siteURL string, now time.Time) (int, int, error) {
	ids, err := db.QueryAll(ctx, tx, func(sc db.Scanner) (int64, error) {
		var id int64
		return id, sc.Scan(&id)
	}, `SELECT id FROM held_letters WHERE batch = ? AND state = 'waiting'`, batchKey)
	if err != nil {
		return 0, 0, err
	}
	return Decide(ctx, tx, 0, batchKey, ids, true, siteURL, now)
}

func MarkBack(ctx context.Context, tx *db.Tx, batchKey, back string, inBackOffice bool) error {
	if len(back) > 500 {
		back = back[:500]
	}
	_, err := tx.ExecContext(ctx, `UPDATE held_letters SET back = ?, in_back_office = ? WHERE batch = ? AND state = 'waiting'`, back, db.BoolInt(inBackOffice), batchKey)
	return err
}

func Handler(cfg mail.SMTP) jobs.Handler {
	return func(ctx context.Context, _ *db.DB, j jobs.Job) error {
		var p payload
		if err := json.Unmarshal([]byte(j.Args), &p); err != nil {
			return err
		}
		_, err := mail.Deliver(ctx, cfg, p.Letter, p.To, p.SiteURL, time.Now())
		return err
	}
}

func DynamicHandler(reader ConfigReader) jobs.Handler {
	return func(ctx context.Context, d *db.DB, j jobs.Job) error {
		cfg, err := reader(ctx)
		if err != nil {
			return err
		}
		return Handler(cfg)(ctx, d, j)
	}
}
