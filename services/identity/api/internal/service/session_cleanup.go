package service

import (
	"context"
	"log"
	"time"
)

type SessionStaleDeleter interface {
	DeleteStale(ctx context.Context, cutoff time.Time, limit int) (int64, error)
}

const sessionCleanupBatch = 1000

func RunSessionCleanup(ctx context.Context, deleter SessionStaleDeleter, retention, interval time.Duration) {
	if deleter == nil || interval <= 0 || retention <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			var total int64
			for {
				n, err := deleter.DeleteStale(ctx, time.Now().Add(-retention), sessionCleanupBatch)
				if err != nil {
					log.Printf("session cleanup: %v", err)
					break
				}
				total += n
				if n < sessionCleanupBatch {
					break
				}
			}
			if total > 0 {
				log.Printf("session cleanup: deleted %d stale sessions", total)
			}
		}
	}
}
