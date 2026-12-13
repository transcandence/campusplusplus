package middleware

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/transcandence/campusplusplus/api-gateway/internal/config"
)

var cfg *config.Config

func TestMain(m *testing.M) {
	os.Setenv("IDENTITY_URL", "http://identity:8080")
	os.Setenv("HOUSING_URL", "http://housing:8080")
	os.Setenv("JWT_PUBLIC_KEY_PATH", "unused.pem")
	os.Setenv("INTERNAL_API_TOKEN", strings.Repeat("x", 64))
	os.Setenv("ROUTES_CONFIG_PATH", "../../config/routes.yaml")
	os.Setenv("PUBLIC_ROUTES_CONFIG_PATH", "../../config/public_routes.yaml")

	var err error

	cfg, err = config.Load()
	if err != nil {
		panic(err)
	}

	os.Exit(m.Run())
}

func TestRateLimiterAllowsRequestsWithinCapacity(t *testing.T) {
	rl := NewRateLimiter(3, 1)
	now := time.Now()

	for i := 0; i < 3; i++ {
		allowed, _ := rl.allow("user-1", now)
		if !allowed {
			t.Fatalf("request %d should have been allowed", i+1)
		}
	}
}

func TestRateLimiterRejectsRequestsWhenBucketIsEmpty(t *testing.T) {
	rl := NewRateLimiter(2, 1)
	now := time.Now()

	allowed, _ := rl.allow("user-1", now)
	if !allowed {
		t.Fatal("first request should have been allowed")
	}

	allowed, _ = rl.allow("user-1", now)
	if !allowed {
		t.Fatal("second request should have been allowed")
	}

	allowed, retryAfter := rl.allow("user-1", now)
	if allowed {
		t.Fatal("third request should have been rejected")
	}

	if retryAfter <= 0 {
		t.Fatalf("expected positive retry duration, got %v", retryAfter)
	}
}

func TestRateLimiterRefillsTokens(t *testing.T) {
	rl := NewRateLimiter(2, 1)
	now := time.Now()

	// Consume the entire bucket.
	allowed, _ := rl.allow("user-1", now)
	if !allowed {
		t.Fatal("first request should have been allowed")
	}

	allowed, _ = rl.allow("user-1", now)
	if !allowed {
		t.Fatal("second request should have been allowed")
	}

	allowed, _ = rl.allow("user-1", now)
	if allowed {
		t.Fatal("bucket should be empty")
	}

	// One second should refill one token.
	later := now.Add(time.Second)

	allowed, _ = rl.allow("user-1", later)
	if !allowed {
		t.Fatal("request should have been allowed after token refill")
	}
}

func TestRateLimiterDoesNotExceedCapacityAfterRefill(t *testing.T) {
	rl := NewRateLimiter(2, 1)
	now := time.Now()

	// Consume all tokens.
	rl.allow("user-1", now)
	rl.allow("user-1", now)

	// Wait long enough to refill more than the bucket capacity.
	later := now.Add(10 * time.Second)

	allowed, _ := rl.allow("user-1", later)
	if !allowed {
		t.Fatal("first refilled request should have been allowed")
	}

	allowed, _ = rl.allow("user-1", later)
	if !allowed {
		t.Fatal("second refilled request should have been allowed")
	}

	allowed, _ = rl.allow("user-1", later)
	if allowed {
		t.Fatal("bucket must not contain more than its capacity")
	}
}

func TestRateLimiterIsolatesUsers(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	now := time.Now()

	allowed, _ := rl.allow("user-1", now)
	if !allowed {
		t.Fatal("user-1 first request should have been allowed")
	}

	allowed, _ = rl.allow("user-1", now)
	if allowed {
		t.Fatal("user-1 second request should have been rejected")
	}

	// user-2 must have an independent bucket.
	allowed, _ = rl.allow("user-2", now)
	if !allowed {
		t.Fatal("user-2 should have an independent bucket")
	}
}

func TestRateLimiterCleansInactiveBuckets(t *testing.T) {
	rl := NewRateLimiter(5, 1)
	now := time.Now()

	// Create a bucket for user-1.
	allowed, _ := rl.allow("user-1", now)
	if !allowed {
		t.Fatal("request should have been allowed")
	}

	// Simulate the passage of time beyond the inactivity timeout.
	rl.mu.Lock()
	rl.buckets["user-1"].lastSeen = now
	rl.lastCleanup = now
	rl.mu.Unlock()

	later := now.Add(bucketIdTimeout + cleanupInterval)

	// A request triggers cleanup.
	allowed, _ = rl.allow("user-2", later)
	if !allowed {
		t.Fatal("user-2 request should have been allowed")
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()

	if _, exists := rl.buckets["user-1"]; exists {
		t.Fatal("inactive user-1 bucket should have been removed")
	}

	if _, exists := rl.buckets["user-2"]; !exists {
		t.Fatal("user-2 bucket should exist")
	}
}

func TestRateLimiterConcurrentRequests(t *testing.T) {
	const (
		capacity = 50
		requests = 200
	)

	rl := NewRateLimiter(capacity, 1)
	now := time.Now()

	var (
		wg      sync.WaitGroup
		allowed atomic.Int32
	)

	for i := 0; i < requests; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			ok, _ := rl.allow("user-1", now)
			if ok {
				allowed.Add(1)
			}
		}()
	}

	wg.Wait()

	if got := allowed.Load(); got != capacity {
		t.Fatalf("expected %d allowed requests, got %d", capacity, got)
	}
}

func TestRateLimiterMiddlewareAllowsValidUser(t *testing.T) {
	rl := NewRateLimiter(5, 1)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := rl.Middleware(next, cfg.Proutes)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/housing", nil)
	req.Header.Set("X-User-Id", "123")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestRateLimiterMiddlewareRejectsMissingUserID(t *testing.T) {
	rl := NewRateLimiter(5, 1)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler should not be called")
	})

	handler := rl.Middleware(next, cfg.Proutes)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/housing", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}
}

func TestRateLimiterMiddlewareRejectsInvalidUserID(t *testing.T) {
	rl := NewRateLimiter(5, 1)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler should not be called")
	})

	handler := rl.Middleware(next, cfg.Proutes)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/housing", nil)
	req.Header.Set("X-User-Id", "not-a-number")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}
}

func TestRateLimiterMiddlewareReturns429(t *testing.T) {
	rl := NewRateLimiter(1, 1)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := rl.Middleware(next, cfg.Proutes)

	// First request consumes the only token.
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/housing", nil)
	req1.Header.Set("X-User-Id", "123")

	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("first request: expected 200, got %d", rec1.Code)
	}

	// Second request arrives immediately and should be rejected.
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/housing", nil)
	req2.Header.Set("X-User-Id", "123")

	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: expected 429, got %d", rec2.Code)
	}

	if rec2.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header")
	}

	if rec2.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf(
			"expected application/problem+json, got %s",
			rec2.Header().Get("Content-Type"),
		)
	}
}

func TestRateLimiterMiddlewareBypassesPublicRoute(t *testing.T) {
	rl := NewRateLimiter(1, 1)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	publicRoutes := []config.PublicRoute{
		{
			Id:     "health",
			Method: http.MethodGet,
			Path:   "/healthz",
		},
	}

	handler := rl.Middleware(next, publicRoutes)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected public route GET /healthz to bypass rate limiter, got %d", rec.Code)
	}
}

func TestRateLimiterConstructorUsesDefaults(t *testing.T) {
	rl := NewRateLimiter(0, 0)

	if rl.capacity != defaultCapacity {
		t.Errorf(
			"expected default capacity %d, got %v",
			defaultCapacity,
			rl.capacity,
		)
	}

	if rl.refillRate != defaultRefillRate {
		t.Errorf(
			"expected default refill rate %f, got %f",
			defaultRefillRate,
			rl.refillRate,
		)
	}
}
