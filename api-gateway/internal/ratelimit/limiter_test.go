package ratelimit

import (
	"testing"
	"time"
)

func TestAllowConsumesBurstThenRefills(t *testing.T) {
	now := time.Unix(0, 0)
	clock := func() time.Time { return now }
	l := New(60, 2, 100, clock)

	if !l.Allow("k").Allowed {
		t.Fatal("first request should pass")
	}
	if !l.Allow("k").Allowed {
		t.Fatal("second request should pass (burst)")
	}
	res := l.Allow("k")
	if res.Allowed {
		t.Fatal("third request should be limited")
	}
	if res.RetryAfter <= 0 {
		t.Fatalf("expected positive RetryAfter, got %v", res.RetryAfter)
	}

	// One second at 60/min = 1 token.
	now = now.Add(time.Second)
	if !l.Allow("k").Allowed {
		t.Fatal("request should pass after refill")
	}
}

func TestAllowIsPerKey(t *testing.T) {
	l := New(60, 1, 100, nil)
	if !l.Allow("a").Allowed {
		t.Fatal("key a should have its own bucket")
	}
	if l.Allow("a").Allowed {
		t.Fatal("key a should be limited")
	}
	if !l.Allow("b").Allowed {
		t.Fatal("key b must not be affected by key a")
	}
}
