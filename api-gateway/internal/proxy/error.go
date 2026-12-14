package proxy

import (
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/transcandence/campusplusplus/api-gateway/internal/problem"
)

func newErrorHandeler() func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		var circuitErr *CircuitOpenError
		if errors.As(err, &circuitErr) {
			retryAfter := int(math.Ceil(circuitErr.RetryAfter.Seconds()))
			if retryAfter < 1 {
				retryAfter = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))

			problem.Write(w, r, problem.Details{
				Status: http.StatusServiceUnavailable,
				Code:   "circuit_breaker_open",
				Detail: "The upstream service is temporarily unavailable. Please retry later.",
			})
			return
		}

		if r.URL.Host == "" {
			problem.Write(w, r, problem.Details{
				Type:   "https://datatracker.ietf.org/doc/html/rfc9110#section-15.5.5",
				Status: http.StatusNotFound,
				Code:   "not_found",
				Detail: "No upstream route matches the requested path",
			})
			return
		}

		problem.Write(w, r, problem.Details{
			Status: http.StatusBadGateway,
			Code:   "bad_gateway",
			Detail: "Upstream service is unreachable",
		})
	}
}
