package mail

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestMailLetterBuildPeopleAndAllowlist(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	ps := People([]Person{{Address: "deleted@sjtu.invalid"}, {Address: "b@sjtu.edu.cn", Name: "B"}, {Address: "a@sjtu.edu.cn", Name: "A"}, {Address: "a@sjtu.edu.cn", Name: "Dup"}})
	if len(ps) != 2 || ps[0].Name != "A" {
		t.Fatalf("people=%+v", ps)
	}
	l := Letter{Subject: "验证码", Lead: "请验证", Code: "123456", Action: []string{"打开", "https://ow.sjtu.edu.cn/%E6%B5%8B%E8%AF%95"}, Unsubscribe: "https://ow.sjtu.edu.cn/unsub"}
	msg, err := Build(l, ps[0], "SJTU-OW <no-reply@sjtu.edu.cn>", "https://ow.sjtu.edu.cn", "", now)
	if err != nil || !strings.HasPrefix(msg.Subject, "[SJTU-OW]") || msg.Header.Get("List-Unsubscribe-Post") == "" {
		t.Fatalf("msg=%+v err=%v", msg.Subject, err)
	}
	if skipped, err := Deliver(context.Background(), SMTP{Allowlist: []string{"only@sjtu.edu.cn"}}, l, ps[0], "https://ow.sjtu.edu.cn", now); err != nil || !skipped {
		t.Fatalf("allowlist skipped=%v err=%v", skipped, err)
	}
	d, err := db.Open(filepath.Join(t.TempDir(), "ob.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	ts := db.FormatUTC(now)
	_ = d.ExecTx(context.Background(), `INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (1,'a@sjtu.edu.cn','a@sjtu.edu.cn','h','星野',1,?,?,?,1,?,?)`, ts, ts, ts, ts, ts)
	b := Open(1)
	var letters, people int
	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		if _, err := Send(ctx, tx, b, "https://ow.sjtu.edu.cn", Letter{Subject: "你好", Lead: "通知"}, []Person{{Address: "p1@sjtu.edu.cn", Name: "P1"}}, now); err != nil {
			return err
		}
		if _, err := Send(ctx, tx, b, "https://ow.sjtu.edu.cn", Letter{Subject: "你好", Lead: "通知"}, []Person{{Address: "p2@sjtu.edu.cn", Name: "P2"}}, now); err != nil {
			return err
		}
		var err error
		letters, people, err = SendAll(ctx, tx, b.Key, "https://ow.sjtu.edu.cn", now)
		return err
	}); err != nil || b.Held != 1 || letters != 1 || people != 2 {
		t.Fatalf("outbox err=%v held=%d letters=%d people=%d", err, b.Held, letters, people)
	}
}
