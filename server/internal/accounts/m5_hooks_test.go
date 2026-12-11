package accounts

import (
	"context"
	"strconv"
	"testing"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func execAll(t *testing.T, d *db.DB, stmts ...string) {
	t.Helper()
	if err := d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		for _, s := range stmts {
			if _, err := tx.ExecContext(ctx, s); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func countOf(t *testing.T, d *db.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := d.ReadPool().QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestDeleteAccountLeavesGroupsAndTournaments(t *testing.T) {
	d := newTestDB(t)
	ctx := context.Background()
	sess := auth.NewStore(d, nil)
	svc := NewService(d, nil, "https://sjtu.ow-shanghaiuniversity.com", sess, nil)
	u := newVerifiedUser(t, d, "leaver@sjtu.edu.cn", "离开的人", "Password123!@#", true)
	tok, _ := sess.Create(ctx, u.ID)
	execAll(t, d,
		`INSERT INTO member_groups (id, name, created_at, updated_at) VALUES (1, '干部', 'x', 'x')`,
		`INSERT INTO member_group_memberships (group_id, user_id, title) VALUES (1, `+itoa(u.ID)+`, '社长')`,
		`INSERT INTO tournaments (id, title, status, registration_mode, created_at, updated_at) VALUES (1, '活动', 'published', 'individual', 'x', 'x')`,
		`INSERT INTO individual_signups (tournament_id, user_id, role_tank, created_at, updated_at) VALUES (1, `+itoa(u.ID)+`, 1, 'x', 'x')`,
	)
	out, err := svc.ExportAccount(newTestCtx(ctx, u, tok, false))
	if err != nil || len(out.MemberGroups) != 1 || out.MemberGroups[0].Title != "社长" {
		t.Fatalf("导出成员分组失败: %+v err=%v", out, err)
	}
	if _, err := svc.DeleteAccount(newTestCtx(ctx, u, tok, false), DeleteAccountInput{Password: "Password123!@#"}); err != nil {
		t.Fatalf("注销失败: %v", err)
	}
	if countOf(t, d, `SELECT COUNT(*) FROM member_group_memberships WHERE user_id = ?`, u.ID) != 0 ||
		countOf(t, d, `SELECT COUNT(*) FROM individual_signups WHERE user_id = ?`, u.ID) != 0 {
		t.Fatal("注销后成员分组或活动个人报名未清理")
	}
}

type recordSink struct{ got []string }

func (r *recordSink) Submit(_ context.Context, targetType string, _ int64, _, text, _ string, _ int64) error {
	r.got = append(r.got, targetType+":"+text)
	return nil
}

func TestProfileChangesAreSubmittedForReview(t *testing.T) {
	d := newTestDB(t)
	ctx := context.Background()
	sess := auth.NewStore(d, nil)
	svc := NewService(d, nil, "https://sjtu.ow-shanghaiuniversity.com", sess, nil)
	sink := &recordSink{}
	svc.SetModeration(sink)
	u := newVerifiedUser(t, d, "mod@sjtu.edu.cn", "旧昵称", "Password123!@#", true)
	tok, _ := sess.Create(ctx, u.ID)
	uc := newTestCtx(ctx, u, tok, false)

	if _, err := svc.UpdateProfile(uc, UpdateProfileInput{Nickname: "新昵称", Motto: "来打活动"}); err != nil {
		t.Fatal(err)
	}
	if len(sink.got) != 2 || sink.got[0] != "nickname:新昵称" || sink.got[1] != "motto:来打活动" {
		t.Fatalf("昵称和宣言都送审：%v", sink.got)
	}
	sink.got = nil
	if _, err := svc.UpdateProfile(uc, UpdateProfileInput{Nickname: "新昵称", Motto: "来打活动"}); err != nil || len(sink.got) != 0 {
		t.Fatalf("没变的不送：%v err=%v", sink.got, err)
	}
	if _, err := svc.UpdateProfile(uc, UpdateProfileInput{Nickname: "新昵称", Motto: ""}); err != nil || len(sink.got) != 0 {
		t.Fatalf("清空宣言不送：%v err=%v", sink.got, err)
	}
}
