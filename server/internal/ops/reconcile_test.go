package ops

import (
	"context"
	"strings"
	"testing"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestReconcileDetailed(t *testing.T) {
	ctx := context.Background()
	d, _ := setupTestDB(t)

	if err := CreateSuperuser(ctx, d, SuperuserOptions{
		Email: "reconcile_admin@sjtu.edu.cn", Nickname: "对账测试员", Password: "Password-For-Reconcile-2026!", IsSJTU: true,
	}); err != nil {
		t.Fatalf("CreateSuperuser 失败: %v", err)
	}
	if err := d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO pages(id,kind,slug,title,live,created_at,updated_at) VALUES(7,'article','counted','Counted',1,'2026-10-12T00:00:00Z','2026-10-12T00:00:00Z')`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO articles(page_id) VALUES(7)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	res, err := Reconcile(ctx, d)
	if err != nil {
		t.Fatalf("Reconcile 失败: %v", err)
	}
	if !res.IntegrityOK || !res.FKCheckOK || !res.OverallOK {
		t.Fatalf("自检状态异常: %+v", res)
	}
	if res.UserStats["total_users"] < 1 || res.UserStats["superusers"] < 1 || res.DomainStats["articles_published"] != 1 {
		t.Fatalf("统计指标异常: users=%+v domain=%+v", res.UserStats, res.DomainStats)
	}
	if report := res.FormatReport(); !strings.Contains(report, "PRAGMA integrity_check: [PASS]") {
		t.Fatalf("报告缺少 PASS:\n%s", report)
	}
}
