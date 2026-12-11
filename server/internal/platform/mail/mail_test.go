package mail

import (
	"context"
	"strings"
	"testing"
	"time"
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
}
