package handler

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
)

type rateWindow struct {
	count     int
	windowEnd time.Time
}

type IPRateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	items  map[string]rateWindow
}

func NewIPRateLimiter(limit int, window time.Duration) *IPRateLimiter {
	return &IPRateLimiter{
		limit:  limit,
		window: window,
		items:  make(map[string]rateWindow),
	}
}

func (l *IPRateLimiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	if len(l.items) > 10000 {
		for k, w := range l.items {
			if now.After(w.windowEnd) {
				delete(l.items, k)
			}
		}
	}
	w, ok := l.items[key]
	if !ok || now.After(w.windowEnd) {
		l.items[key] = rateWindow{count: 1, windowEnd: now.Add(l.window)}
		return true, 0
	}
	if w.count >= l.limit {
		return false, time.Until(w.windowEnd)
	}
	w.count++
	l.items[key] = w
	return true, 0
}

type AuthLimiters struct {
	Login    *IPRateLimiter
	Refresh  *IPRateLimiter
	Register *IPRateLimiter
	Verify   *IPRateLimiter
	Resend   *IPRateLimiter
}

func NewAuthRateLimitMiddleware(l AuthLimiters) gin.HandlerFunc {
	routes := map[string]*IPRateLimiter{
		"/identity/auth/login":               l.Login,
		"/identity/auth/refresh":             l.Refresh,
		"/identity/auth/register":            l.Register,
		"/identity/auth/verify-email":        l.Verify,
		"/identity/auth/resend-verification": l.Resend,
	}
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodPost {
			c.Next()
			return
		}
		limiter, ok := routes[c.Request.URL.Path]
		if !ok || limiter == nil {
			c.Next()
			return
		}
		RateLimitMiddleware(limiter)(c)
	}
}

func RateLimitMiddleware(l *IPRateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		ok, retryAfter := l.Allow(ip)
		if !ok {
			secs := int(retryAfter.Seconds())
			if secs < 1 {
				secs = 1
			}
			c.Header("Retry-After", strconv.Itoa(secs))
			respondProblem(c, http.StatusTooManyRequests, model.ErrCodeRateLimited, "Too many requests. Please try again later.")
			c.Abort()
			return
		}
		c.Next()
	}
}

type FailureLimiter struct {
	mu          sync.Mutex
	maxFailures int
	window      time.Duration
	items       map[string]rateWindow
	now         func() time.Time
}

func NewFailureLimiter(maxFailures int, window time.Duration) *FailureLimiter {
	return &FailureLimiter{
		maxFailures: maxFailures,
		window:      window,
		items:       make(map[string]rateWindow),
		now:         time.Now,
	}
}

func (l *FailureLimiter) Locked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w, ok := l.items[key]
	if !ok {
		return false, 0
	}
	if now.After(w.windowEnd) {
		delete(l.items, key)
		return false, 0
	}
	if w.count >= l.maxFailures {
		return true, w.windowEnd.Sub(now)
	}
	return false, 0
}

func (l *FailureLimiter) RecordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w, ok := l.items[key]
	if !ok || now.After(w.windowEnd) {
		l.items[key] = rateWindow{count: 1, windowEnd: now.Add(l.window)}
		return
	}
	w.count++
	l.items[key] = w
}

func (l *FailureLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.items, key)
}
