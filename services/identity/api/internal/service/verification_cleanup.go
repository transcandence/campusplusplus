package service

import (
	"context"
	"log"
	"time"
)

func RunEmailVerificationCleanup(ctx context.Context, auth *AuthService, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := auth.CleanupExpiredPendingVerifications(ctx)
			if err != nil {
				log.Printf("email verification cleanup: %v", err)
				continue
			}
			if n > 0 {
				log.Printf("email verification cleanup: deleted %d expired pending students", n)
			}
		}
	}
}
