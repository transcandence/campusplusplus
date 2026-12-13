package ratelimit

import (
	"testing"
	"time"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time {
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.now = c.now.Add(d)
}

func TestSweepRemovesOnlyRefilledBuckets(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)}
	limiter := New(60, 10, 2, clock.Now)

	limiter.Allow("hot")
	limiter.Allow("stale")

	clock.Advance(time.Second)
	limiter.Allow("hot") // refill, then consume; stays below burst
	limiter.Allow("new") // triggers sweep; stale is fully refilled

	if _, ok := limiter.buckets["stale"]; ok {
		t.Fatal("stale bucket was not swept")
	}
	if _, ok := limiter.buckets["hot"]; !ok {
		t.Fatal("hot bucket was swept")
	}
	if _, ok := limiter.buckets["new"]; !ok {
		t.Fatal("new bucket was not inserted")
	}
}

func TestSweepIsLimitedToOnePerSecond(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)}
	limiter := New(60, 10, 1, clock.Now)

	limiter.Allow("a")
	limiter.Allow("b") // first cap event: sweep, then arbitrary eviction
	firstSweep := limiter.lastSweep

	limiter.Allow("c") // same second: no sweep
	if !limiter.lastSweep.Equal(firstSweep) {
		t.Fatal("sweep ran more than once in the same second")
	}

	clock.Advance(time.Second)
	limiter.Allow("d") // next second: sweep allowed
	if !limiter.lastSweep.Equal(clock.Now()) {
		t.Fatal("sweep did not run after one second")
	}
}

func TestCapIsNeverExceeded(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)}
	limiter := New(60, 10, 5, clock.Now)

	for i := 0; i < 100; i++ {
		limiter.Allow(string(rune('a' + i%26)))
		if len(limiter.buckets) > limiter.maxKeys {
			t.Fatalf("bucket count = %d, max = %d", len(limiter.buckets), limiter.maxKeys)
		}
	}
}
