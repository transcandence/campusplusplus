
package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

var ErrCircuitOpen = errors.New("circuit breaker is open")

type CircuitOpenError struct {
	Upstream   string
	RetryAfter time.Duration
}

func (e *CircuitOpenError) Error() string {
	return fmt.Sprintf(
		"circuit breaker is open for upstream: %s",
		e.Upstream,
	)
}

func (e *CircuitOpenError) Unwrap() error {
	return ErrCircuitOpen
}

type CircuitBreakerTransport struct {
	next     http.RoundTripper
	breakers map[string]*CircuitBreaker
}

func upstreamKey(target *url.URL) string {
	return target.Scheme + "://" + target.Host
}

func NewCircuitBreakerTransport(next http.RoundTripper, routes []route,) *CircuitBreakerTransport {
	if next == nil {
		next = http.DefaultTransport
	}

	breakers := make(map[string]*CircuitBreaker)

	for _, r := range routes {
		key := upstreamKey(r.target)

		if _, exists := breakers[key]; !exists {
			breakers[key] = NewCircuitBreaker()

			slog.Info(
				"Circuit breaker created for upstream",
				"upstream", key,
				"state", Closed.String(),
			)
		}
	}

	return &CircuitBreakerTransport{
		next:     next,
		breakers: breakers,
	}
}

func isUpstreamFailure(statusCode int) bool {
	return statusCode == http.StatusInternalServerError ||
		statusCode == http.StatusServiceUnavailable
}

func (cbt *CircuitBreakerTransport) RoundTrip(
	req *http.Request,
) (*http.Response, error) {
	key := upstreamKey(req.URL)

	breaker, exists := cbt.breakers[key]
	if !exists {
		slog.Error(
			"No circuit breaker found for upstream",
			"upstream", key,
		)

		return nil, fmt.Errorf(
			"no circuit breaker found for upstream: %s",
			key,
		)
	}

	requestID := req.Header.Get("X-Request-Id")

	permit, allowed := breaker.Allow()

	if !allowed {
		retryAfter := breaker.RetryAfter()

		slog.Warn(
			"Circuit breaker is open, request blocked",
			"upstream", key,
			"request_id", requestID,
			"method", req.Method,
			"path", req.URL.Path,
			"circuit_state", breaker.State().String(),
			"retry_after", retryAfter,
		)

		return nil, &CircuitOpenError{
			Upstream:   key,
			RetryAfter: retryAfter,
		}
	}

	response, err := cbt.next.RoundTrip(req)
	if err != nil {
		if errors.Is(req.Context().Err(), context.Canceled) ||
			errors.Is(req.Context().Err(), context.DeadlineExceeded) {
			breaker.RecordNeutral(permit)
			slog.Debug(
				"Request canceled or timed out, not recorded as failure",
				"upstream", key,
				"request_id", requestID,
				"error", err,
			)
		} else {
			previousState := breaker.State()
			breaker.RecordFailure(permit)
			slog.Warn(
				"Upstream transport failure, recorded as failure",
				"upstream", key,
				"request_id", requestID,
				"error", err,
			)
			currentState := breaker.State()
			if previousState != currentState {
				slog.Error(
					"Circuit breaker state changed",
					"upstream", key,
					"previous_state", previousState.String(),
					"new_state", currentState.String(),
				)
			}
		}
		return nil, err
	}
	switch {
	case isUpstreamFailure(response.StatusCode):
		previousState := breaker.State()
		breaker.RecordFailure(permit)
		slog.Warn(
			"Upstream returned failure status code",
			"upstream", key,
			"request_id", requestID,
			"status_code", response.StatusCode,
		)
		currentState := breaker.State()
		if previousState != currentState {
			slog.Error(
				"Circuit breaker state changed",
				"upstream", key,
				"previous_state", previousState.String(),
				"new_state", currentState.String(),
			)
		}
	case response.StatusCode >= 200 && response.StatusCode < 400:
		previousState := breaker.State()
		breaker.RecordSuccess(permit)
		currentState := breaker.State()
		if previousState != currentState {
			slog.Info(
				"Circuit breaker state changed",
				"upstream", key,
				"request_id", requestID,
				"previous_state", previousState.String(),
				"new_state", currentState.String(),
			)
		}
	default:
		breaker.RecordNeutral(permit)
		slog.Debug(
			"Upstream returned neutral status code",
			"upstream", key,
			"request_id", requestID,
			"status_code", response.StatusCode,
		)
	}

	return response, nil
}
