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
	lastSweep time.Time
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
			l.makeRoom(now)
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

// makeRoom frees at least one bucket when the map is at capacity. A full
// sweep runs at most once per second; after that, eviction is O(1).
func (l *Limiter) makeRoom(now time.Time) {
	if l.lastSweep.IsZero() || now.Sub(l.lastSweep) >= time.Second {
		l.sweep(now)
		l.lastSweep = now
	}

	if len(l.buckets) >= l.maxKeys {
		for key := range l.buckets {
			delete(l.buckets, key)
			break
		}
	}
}

// sweep removes buckets that have refilled to burst. Such a bucket is
// indistinguishable from an absent one, so deleting it is lossless. Called
// with the mutex held.
func (l *Limiter) sweep(now time.Time) {
	rate := l.perMinute / 60
	for key, b := range l.buckets {
		elapsed := now.Sub(b.lastRefill).Seconds()
		if elapsed < 0 {
			elapsed = 0
		}
		if b.tokens+elapsed*rate >= l.burst {
			delete(l.buckets, key)
		}
	}
}

// Refund adds n tokens back to key, capped at burst. It is a no-op for an
// unknown key or a disabled limiter.
func (l *Limiter) Refund(key string, n float64) {
	if l.perMinute <= 0 || n <= 0 {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		return
	}
	b.tokens += n
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
}
