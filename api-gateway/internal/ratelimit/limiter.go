// Package ratelimit provides a simple in-memory token-bucket limiter. It is
// per gateway process (no shared store), which matches the current
// single-node deployment.
package ratelimit

import (
	"sync"
	"time"
)

// Result describes one allowance check.
type Result struct {
	Allowed    bool
	RetryAfter time.Duration
}

type bucket struct {
	tokens     float64
	lastRefill time.Time
}

// Limiter is a token bucket per string key. A key gets burst tokens and
// refills at perMinute/60 tokens per second.
type Limiter struct {
	mu        sync.Mutex
	buckets   map[string]*bucket
	perMinute float64
	burst     float64
	maxKeys   int
	now       func() time.Time
}

// New returns a limiter allowing perMinute requests per key with a burst up
// to burst (defaults to perMinute). maxKeys bounds memory; a nil clock uses
// time.Now.
func New(perMinute, burst, maxKeys int, clock func() time.Time) *Limiter {
	if burst <= 0 {
		burst = perMinute
	}
	if maxKeys <= 0 {
		maxKeys = 10_000
	}
	if clock == nil {
		clock = time.Now
	}
	return &Limiter{
		buckets:   make(map[string]*bucket),
		perMinute: float64(perMinute),
		burst:     float64(burst),
		maxKeys:   maxKeys,
		now:       clock,
	}
}

// Allow consumes one token for key and reports whether the request may
// proceed. When it may not, RetryAfter is the wait before one token refills.
func (l *Limiter) Allow(key string) Result {
	if l.perMinute <= 0 {
		return Result{Allowed: true}
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= l.maxKeys {
			l.evictStalest()
		}
		b = &bucket{tokens: l.burst, lastRefill: now}
		l.buckets[key] = b
	}

	// Refill based on elapsed time.
	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * (l.perMinute / 60)
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.lastRefill = now
	}

	if b.tokens >= 1 {
		b.tokens--
		return Result{Allowed: true}
	}

	needed := 1 - b.tokens
	wait := time.Duration(needed / (l.perMinute / 60) * float64(time.Second))
	if wait <= 0 {
		wait = time.Second
	}
	return Result{Allowed: false, RetryAfter: wait}
}

// evictStalest removes the bucket whose last refill is oldest. Called with
// the mutex held.
func (l *Limiter) evictStalest() {
	var victim string
	var oldest time.Time
	for k, b := range l.buckets {
		if victim == "" || b.lastRefill.Before(oldest) {
			victim = k
			oldest = b.lastRefill
		}
	}
	if victim != "" {
		delete(l.buckets, victim)
	}
}
