package ratelimit

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func TestEnforcerAllowCountAndIPv6Folding(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "rl.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	enf := NewEnforcer(d, clock.Fixed(time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)))
	if _, ok, err := enf.Allow(context.Background(), "k", AuthResendEmailCodeKey); err != nil || !ok {
		t.Fatalf("first allow ok=%v err=%v", ok, err)
	}
	if _, ok, _ := enf.Allow(context.Background(), "k", AuthResendEmailCodeKey); ok {
		t.Fatal("expected second allow rate-limited")
	}
	r1 := httptest.NewRequest("GET", "/", nil)
	r1.RemoteAddr = "[2001:db8::1]:1234"
	r2 := httptest.NewRequest("GET", "/", nil)
	r2.RemoteAddr = "[2001:db8::2]:5678"
	if ClientKey(r1, nil, 0, PerIP) != ClientKey(r2, nil, 0, PerIP) {
		t.Fatal("expected /64 IPv6 folding")
	}
}
