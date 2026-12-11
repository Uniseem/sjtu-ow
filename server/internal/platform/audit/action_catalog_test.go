package audit

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestActionDirectoryIsStableAndFilteringWorks(t *testing.T) {
	ctx := context.Background()
	d := newTestDB(t)
	empty, err := Query(ctx, d.ReadPool(), QueryInput{})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Total != 0 || len(empty.Actions) != len(ActionCatalog) {
		t.Fatalf("action directory incomplete on empty history: %+v", empty)
	}
	now := time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)
	if err := d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
		if err := Record(txCtx, tx, 0, "moderation.ask_author", "article", 8, nil, now); err != nil {
			return err
		}
		return Record(txCtx, tx, 0, "future.plugin.action", "article", 9, nil, now.Add(time.Second))
	}); err != nil {
		t.Fatal(err)
	}
	all, err := Query(ctx, d.ReadPool(), QueryInput{})
	if err != nil {
		t.Fatal(err)
	}
	n := len(ActionCatalog)
	if all.Total != 2 || len(all.Actions) != n+1 || !reflect.DeepEqual(all.Actions[:n], empty.Actions) || all.Actions[n] != "future.plugin.action" {
		t.Fatalf("unexpected actions/items: %+v", all)
	}
	filtered, err := Query(ctx, d.ReadPool(), QueryInput{Action: "moderation.ask_author"})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].Action != "moderation.ask_author" {
		t.Fatalf("action filter failed: %+v", filtered)
	}
}
