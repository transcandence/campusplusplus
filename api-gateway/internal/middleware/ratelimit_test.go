package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestRateLimiterAllowsRequestsWithinCapacity(t *testing.T) {
	rl := NewRateLimiter(3, 1)
	now := time.Now()

	for i := 0; i < 3; i++ {
		allowed, retryAfter := rl.allow("campus-1", now)

		if !allowed {
			t.Fatalf("request %d: expected allowed, got rejected", i+1)
		}

		if retryAfter != 0 {
			t.Fatalf("request %d: expected zero retry duration, got %v", i+1, retryAfter)
		}
	}
}

func TestRateLimiterRejectsRequestsWhenTokensAreExhausted(t *testing.T) {
	rl := NewRateLimiter(2, 1)
	now := time.Now()

	rl.allow("campus-1", now)
	rl.allow("campus-1", now)

	allowed, retryAfter := rl.allow("campus-1", now)

	if allowed {
		t.Fatal("expected request to be rejected after exhausting tokens")
	}

	if retryAfter <= 0 {
		t.Fatalf("expected positive retry duration, got %v", retryAfter)
	}
}

func TestRateLimiterRefillsTokens(t *testing.T) {
	rl := NewRateLimiter(2, 1)
	now := time.Now()

	rl.allow("campus-1", now)
	rl.allow("campus-1", now)

	allowed, _ := rl.allow("campus-1", now)
	if allowed {
		t.Fatal("expected request to be rejected because bucket is empty")
	}

	allowed, _ = rl.allow("campus-1", now.Add(time.Second))

	if !allowed {
		t.Fatal("expected request to be allowed after token refill")
	}
}

func TestRateLimiterCampusIsolation(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	now := time.Now()

	allowed, _ := rl.allow("campus-1", now)
	if !allowed {
		t.Fatal("expected first campus request to be allowed")
	}

	allowed, _ = rl.allow("campus-1", now)
	if allowed {
		t.Fatal("expected second request from campus-1 to be rejected")
	}

	allowed, _ = rl.allow("campus-2", now)
	if !allowed {
		t.Fatal("expected campus-2 to have its own independent bucket")
	}
}

func TestRateLimiterCleanupInactiveBuckets(t *testing.T) {
	rl := NewRateLimiter(10, 1)
	now := time.Now()

	rl.allow("campus-1", now)
	rl.allow("campus-2", now)

	// Make campus-1 inactive for more than 10 minutes.
	rl.buckets["campus-1"].lastSeen = now.Add(-11 * time.Minute)

	// Trigger cleanup after the cleanup interval.
	rl.cleanupInactive(now.Add(2 * time.Minute))

	if _, exists := rl.buckets["campus-1"]; exists {
		t.Fatal("expected inactive campus-1 bucket to be deleted")
	}

	if _, exists := rl.buckets["campus-2"]; !exists {
		t.Fatal("expected active campus-2 bucket to remain")
	}
}

func TestRateLimiterConcurrentRequests(t *testing.T) {
	const capacity = 100
	const requests = 200

	rl := NewRateLimiter(capacity, 1)
	now := time.Now()

	var wg sync.WaitGroup
	var mu sync.Mutex
	allowedCount := 0

	for i := 0; i < requests; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			allowed, _ := rl.allow("campus-1", now)

			if allowed {
				mu.Lock()
				allowedCount++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	if allowedCount != capacity {
		t.Fatalf("expected exactly %d allowed requests, got %d", capacity, allowedCount)
	}
}

func TestRateLimiterPublicRouteBypass(t *testing.T) {
	rl := NewRateLimiter(1, 1)

	called := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	handler := rl.Middleware(next)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/identity/auth/login",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if !called {
		t.Fatal("expected public route to bypass rate limiter")
	}

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	if len(rl.buckets) != 0 {
		t.Fatal("expected public route not to create a campus bucket")
	}
}

func TestRateLimiterReturns429ProblemDetails(t *testing.T) {
	rl := NewRateLimiter(1, 1)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := rl.Middleware(next)

	// First request consumes the only token.
	firstReq := httptest.NewRequest(http.MethodGet, "/api/v1/housing/me", nil)
	firstReq.Header.Set("X-Campus-Id", "123")

	firstRec := httptest.NewRecorder()
	handler.ServeHTTP(firstRec, firstReq)

	if firstRec.Code != http.StatusOK {
		t.Fatalf("expected first request to return 200, got %d", firstRec.Code)
	}

	// Second request should be rejected.
	secondReq := httptest.NewRequest(http.MethodGet, "/api/v1/housing/me", nil)
	secondReq.Header.Set("X-Campus-Id", "123")
	secondReq.Header.Set("X-Request-Id", "test-request-123")

	secondRec := httptest.NewRecorder()
	handler.ServeHTTP(secondRec, secondReq)

	if secondRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", secondRec.Code)
	}

	if got := secondRec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("expected application/problem+json, got %q", got)
	}

	if got := secondRec.Header().Get("X-Request-Id"); got != "test-request-123" {
		t.Fatalf("expected request ID test-request-123, got %q", got)
	}

	retryAfter := secondRec.Header().Get("Retry-After")
	seconds, err := strconv.Atoi(retryAfter)

	if err != nil || seconds < 1 {
		t.Fatalf("expected positive Retry-After seconds, got %q", retryAfter)
	}
}

func TestRateLimiterRejectsMissingCampusID(t *testing.T) {
	rl := NewRateLimiter(10, 1)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler should not be called without campus identity")
	})

	handler := rl.Middleware(next)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/housing/me", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}
}

func TestRateLimiterRejectsInvalidCampusID(t *testing.T) {
	rl := NewRateLimiter(10, 1)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler should not be called with invalid campus identity")
	})

	handler := rl.Middleware(next)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/housing/me", nil)
	req.Header.Set("X-Campus-Id", "invalid")

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}
}
