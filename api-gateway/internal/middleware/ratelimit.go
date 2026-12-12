package middleware

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	defaultCapacity   = 100
	defaultRefillRate = 10.0

	bucketIdTimeout = 10 * time.Minute
	cleanupInterval = 1 * time.Minute
)

type bucket struct {
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

type RateLimiter struct {
	mu          sync.Mutex
	buckets     map[string]*bucket
	capacity    float64
	refillRate  float64
	lastCleanup time.Time
}

func NewRateLimiter(capacity int, refillRate float64) *RateLimiter {
	if capacity <= 0 {
		capacity = defaultCapacity
	}

	if refillRate <= 0 {
		refillRate = defaultRefillRate
	}

	return &RateLimiter{
		buckets:    make(map[string]*bucket),
		capacity:   float64(capacity),
		refillRate: refillRate,
	}
}

func (rl *RateLimiter) cleanupInactive(now time.Time) {
	if now.Sub(rl.lastCleanup) < cleanupInterval {
		return
	}

	for campusID, b := range rl.buckets {
		if now.Sub(b.lastSeen) >= bucketIdTimeout {
			delete(rl.buckets, campusID)
		}
	}

	rl.lastCleanup = now
}

func (rl *RateLimiter) allow(campusID string, now time.Time) (bool, time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	rl.cleanupInactive(now)

	b, exists := rl.buckets[campusID]

	if !exists {
		b = &bucket{
			tokens:     rl.capacity,
			lastRefill: now,
			lastSeen:   now,
		}
		rl.buckets[campusID] = b
	}

	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * rl.refillRate

		if b.tokens > rl.capacity {
			b.tokens = rl.capacity
		}

		b.lastRefill = now
	}

	b.lastSeen = now

	if b.tokens < 1 {
		waitSeconds := (1 - b.tokens) / rl.refillRate
		retryAfter := time.Duration(math.Ceil(waitSeconds * float64(time.Second)))

		return false, retryAfter
	}

	b.tokens--
	return true, 0
}

func writeProblem429(w http.ResponseWriter, r *http.Request, retryAfter time.Duration) {
	requestID := r.Header.Get("X-Request-Id")

	if requestID == "" {
		requestID = "unknown"
	}

	retrySeconds := int(math.Ceil(retryAfter.Seconds()))
	if retrySeconds < 1 {
		retrySeconds = 1
	}

	problem := ProblemDetails{
		Type:      "https://api.campus.ma/errors/rate-limit-exceeded",
		Title:     "Too Many Requests",
		Status:    http.StatusTooManyRequests,
		Code:      "rate_limit_exceeded",
		Detail:    "Too many requests. Please try again later.",
		Instance:  r.URL.Path,
		RequestID: requestID,
	}

	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Request-Id", requestID)
	w.Header().Set("Retry-After", strconv.Itoa(retrySeconds))

	w.WriteHeader(http.StatusTooManyRequests)
	json.NewEncoder(w).Encode(problem)
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Partner traffic has its own per-key bucket in PartnerAuth and does
		// not carry X-Campus-Id, so it must not be limited by campus here.
		if isPublicRoute(r.Method, r.URL.Path) || isPartnerPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		campusID := r.Header.Get("X-Campus-Id")
		if campusID == "" {
			writeProblem401(w, r, "Missing authenticated campus identity.")
			return
		}

		if _, err := strconv.ParseInt(campusID, 10, 64); err != nil {
			writeProblem401(w, r, "Invalid authenticated campus identity.")
			return
		}

		allowed, retryAfter := rl.allow(campusID, time.Now())

		if !allowed {
			writeProblem429(w, r, retryAfter)
			return
		}

		next.ServeHTTP(w, r)
	})
}
