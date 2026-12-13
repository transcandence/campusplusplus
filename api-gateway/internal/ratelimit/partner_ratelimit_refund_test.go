package ratelimit

import (
	"testing"
	"time"
)

func TestRefundCapsAtBurst(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)}
	limiter := New(60, 10, 0, clock.Now)

	limiter.Allow("key")
	limiter.Refund("key", 100)

	if got := limiter.buckets["key"].tokens; got != 10 {
		t.Fatalf("tokens = %v, want 10", got)
	}
}

func TestRefundUnknownKeyIsNoOp(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)}
	limiter := New(60, 10, 0, clock.Now)

	limiter.Refund("missing", 1)
	if len(limiter.buckets) != 0 {
		t.Fatalf("bucket count = %d, want 0", len(limiter.buckets))
	}
}

func TestRefundDisabledLimiterIsNoOp(t *testing.T) {
	limiter := New(0, 10, 0, nil)
	limiter.Refund("key", 1)
	if len(limiter.buckets) != 0 {
		t.Fatalf("bucket count = %d, want 0", len(limiter.buckets))
	}
}

func TestRefundConcurrent(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)}
	limiter := New(60, 10, 0, clock.Now)
	limiter.Allow("key")

	done := make(chan struct{})
	for i := 0; i < 100; i++ {
		go func() {
			limiter.Refund("key", 1)
			done <- struct{}{}
		}()
	}
	for i := 0; i < 100; i++ {
		<-done
	}

	if got := limiter.buckets["key"].tokens; got > 10 {
		t.Fatalf("tokens = %v, want <= 10", got)
	}
}
