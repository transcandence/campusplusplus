package middleware

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLogThrottleSuppressesAndReportsCount(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	throttle := newLogThrottle(5*time.Second, func() time.Time { return now })

	throttle.warn(logger, "first")
	now = now.Add(time.Second)
	throttle.warn(logger, "suppressed-1")
	now = now.Add(time.Second)
	throttle.warn(logger, "suppressed-2")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("log lines = %d, want 1; output=%s", len(lines), buf.String())
	}

	now = now.Add(6 * time.Second)
	throttle.warn(logger, "second")

	lines = strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("log lines = %d, want 2; output=%s", len(lines), buf.String())
	}
	if !strings.Contains(lines[1], `"suppressed_count":2`) {
		t.Fatalf("second log line missing suppressed_count=2: %s", lines[1])
	}
}
