package middleware

import (
	"net/http"

	"github.com/google/uuid"
)

// requestID returns the incoming request id when it is a valid UUID, or a new
// one for Gateway-generated problem responses.
func requestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-Id"); id != "" {
		if _, err := uuid.Parse(id); err == nil {
			return id
		}
	}
	return uuid.NewString()
}
