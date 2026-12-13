package middleware

import (
	"log/slog"
	"sync"
	"time"
)

const introspectionWarnInterval = 5 * time.Second

type logThrottle struct {
	mu         sync.Mutex
	interval   time.Duration
	now        func() time.Time
	last       time.Time
	suppressed int
}

func newLogThrottle(interval time.Duration, now func() time.Time) *logThrottle {
	if now == nil {
		now = time.Now
	}
	return &logThrottle{interval: interval, now: now}
}

// warn emits at most one record per interval. The next emitted record includes
// the number of suppressed warnings since the previous one.
func (t *logThrottle) warn(logger *slog.Logger, msg string, args ...any) {
	t.mu.Lock()
	now := t.now()
	if !t.last.IsZero() && now.Sub(t.last) < t.interval {
		t.suppressed++
		t.mu.Unlock()
		return
	}
	suppressed := t.suppressed
	t.suppressed = 0
	t.last = now
	t.mu.Unlock()

	args = append(args, "suppressed_count", suppressed)
	logger.Warn(msg, args...)
}

var introspectionFailureLog = newLogThrottle(introspectionWarnInterval, time.Now)
