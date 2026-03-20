package signals

import (
	"context"
	"os"
	"testing"
	"time"
)

func contract(t *testing.T, s Signals) {
	ctx := context.Background()
	_ = s.PushRecent(ctx, "u", "i1", "view")
	_ = s.PushRecent(ctx, "u", "i2", "purchase")
	r, err := s.Recent(ctx, "u", 10)
	if err != nil || len(r) != 2 || r[0].Item != "i2" {
		t.Fatalf("recent newest-first: %v %v", r, err)
	}
	if p, _ := s.SessionPush(ctx, "s", "a"); len(p) != 0 {
		t.Fatal(p)
	}
	if p, _ := s.SessionPush(ctx, "s", "b"); len(p) != 1 || p[0] != "a" {
		t.Fatal(p)
	}
	if err := s.SaveSnapshot(ctx, "snap", []byte("x"), time.Minute); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.LoadSnapshot(ctx, "snap"); string(d) != "x" {
		t.Fatalf("snapshot: %q", d)
	}
	if d, _ := s.LoadSnapshot(ctx, "missing"); d != nil {
		t.Fatal("missing snapshot must be nil")
	}
}

func TestMemoryContract(t *testing.T) { contract(t, NewMemory()) }

func TestRedisContract(t *testing.T) {
	url := os.Getenv("FINDIT_TEST_REDIS_URL")
	if url == "" {
		t.Skip("FINDIT_TEST_REDIS_URL not set")
	}
	r, err := NewRedis(url)
	if err != nil {
		t.Fatal(err)
	}
	contract(t, r)
}
