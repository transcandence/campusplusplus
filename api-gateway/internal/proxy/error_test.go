package proxy

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// testRequestID is a valid UUID: the shared problem writer echoes only
// well-formed request ids and generates a new one otherwise.
const testRequestID = "0192f5b1-2c3d-7e4f-9a0b-1c2d3e4f5a6b"

func TestErrorHandlerCircuitOpen(t *testing.T) {
	handler := newErrorHandeler()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/identity/users", nil)
	req.Header.Set("X-Request-Id", testRequestID)

	recorder := httptest.NewRecorder()

	circuitErr := &CircuitOpenError{
		Upstream:   "http://identity:8080",
		RetryAfter: 25 * time.Second,
	}

	handler(recorder, req, circuitErr)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusServiceUnavailable,
			recorder.Code,
		)
	}

	if got := recorder.Header().Get("Retry-After"); got != strconv.Itoa(25) {
		t.Fatalf("expected Retry-After 25, got %q", got)
	}

	if got := recorder.Header().Get("X-Request-Id"); got != testRequestID {
		t.Fatalf("expected request ID %q, got %q", testRequestID, got)
	}

	if got := recorder.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("expected application/problem+json, got %q", got)
	}

	_ = errors.Is(circuitErr, ErrCircuitOpen)
}

func TestErrorHandlerBadGateway(t *testing.T) {
	handler := newErrorHandeler()

	req := httptest.NewRequest(
		http.MethodGet,
		"http://gateway/api/v1/identity/users",
		nil,
	)
	req.Header.Set("X-Request-Id", testRequestID)

	recorder := httptest.NewRecorder()

	handler(recorder, req, errors.New("connection refused"))

	if recorder.Code != http.StatusBadGateway {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadGateway,
			recorder.Code,
		)
	}

	if got := recorder.Header().Get("X-Request-Id"); got != testRequestID {
		t.Fatalf("expected request ID %q, got %q", testRequestID, got)
	}

	if got := recorder.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("expected application/problem+json, got %q", got)
	}
}

func TestErrorHandlerNotFound(t *testing.T) {
	handler := newErrorHandeler()

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/unknown/resource",
		nil,
	)
	req.Header.Set("X-Request-Id", testRequestID)

	recorder := httptest.NewRecorder()

	handler(recorder, req, errors.New("no matching route"))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusNotFound,
			recorder.Code,
		)
	}

	if got := recorder.Header().Get("X-Request-Id"); got != testRequestID {
		t.Fatalf("expected request ID %q, got %q", testRequestID, got)
	}

	if got := recorder.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("expected application/problem+json, got %q", got)
	}
}
