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
