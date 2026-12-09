// Package health provides shared HTTP liveness and readiness handlers.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

const readinessTimeout = 1500 * time.Millisecond

// Pinger is implemented by database pools that can check connectivity.
type Pinger interface {
	Ping(context.Context) error
}

type response struct {
	Status   string `json:"status"`
	Database string `json:"database,omitempty"`
}

// LivenessHandler returns a process-only probe that does not contact
// dependencies. It can also be reused as a backward-compatible /healthz
// handler.
func LivenessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, response{Status: "ok"})
	}
}

// ReadinessHandler returns a probe that pings the database with a bounded
// request-scoped timeout. Database error details are intentionally omitted.
func ReadinessHandler(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, response{
				Status:   "degraded",
				Database: "unavailable",
			})
			return
		}

		writeJSON(w, http.StatusOK, response{
			Status:   "ok",
			Database: "ok",
		})
	}
}

func writeJSON(w http.ResponseWriter, statusCode int, body response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(body)
}
