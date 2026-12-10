
package proxy

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
)

type ProblemDetails struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	RequestID string `json:"requestId"`
}

func newErrorHandeler() func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		requestID := r.Header.Get("X-Request-Id")

		// Circuit breaker rejected the request.
		var circuitErr *CircuitOpenError
		if errors.As(err, &circuitErr) {
			retryAfter := int(math.Ceil(circuitErr.RetryAfter.Seconds()))

			if retryAfter < 1 {
				retryAfter = 1
			}

			problem := ProblemDetails{
				Type:      "about:blank",
				Title:     "Service Unavailable",
				Status:    http.StatusServiceUnavailable,
				Code:      "circuit_breaker_open",
				Detail:    "The upstream service is temporarily unavailable. Please retry later.",
				RequestID: requestID,
			}

			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))

			writeProblem(
				w,
				requestID,
				http.StatusServiceUnavailable,
				problem,
			)
			return
		}

		if r.URL.Host == "" {
			problem := ProblemDetails{
				Type:      "https://datatracker.ietf.org/doc/html/rfc9110#section-15.5.5",
				Title:     "Not Found",
				Status:    http.StatusNotFound,
				Code:      "not_found",
				Detail:    "No upstream route matches the requested path",
				RequestID: requestID,
			}

			writeProblem(w, requestID, http.StatusNotFound, problem)
			return
		}

		problem := ProblemDetails{
			Type:      "about:blank",
			Title:     "Bad Gateway",
			Status:    http.StatusBadGateway,
			Code:      "bad_gateway",
			Detail:    "Upstream service is unreachable",
			RequestID: requestID,
		}

		writeProblem(w, requestID, http.StatusBadGateway, problem)
	}
}

func writeProblem(
	w http.ResponseWriter,
	requestID string,
	status int,
	problem ProblemDetails,
) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Request-Id", requestID)

	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(problem)
}
