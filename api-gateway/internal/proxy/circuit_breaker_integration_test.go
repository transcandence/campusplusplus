package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/transcandence/campusplusplus/api-gateway/internal/config"
	"github.com/transcandence/campusplusplus/api-gateway/internal/problem"
)

func TestCircuitBreakerIntegrationOpensAfterFiveFailures(t *testing.T) {
	var upstreamRequests atomic.Int32

	// Simulate the Identity service.
	identity := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			upstreamRequests.Add(1)

			w.WriteHeader(http.StatusInternalServerError)
			_, _ = fmt.Fprintln(w, "Identity service internal error")
		},
	))
	defer identity.Close()

	// Configure the gateway route to use our simulated Identity service.
	routesConfig := []config.RouteConfig{
		{
			ID:          "identity",
			Prefix:      "/api/v1/identity",
			Upstream:    identity.URL,
			StripPrefix: "/api/v1",
		},
	}

	// Create the actual ReverseProxy with its circuit breaker transport.
	gateway, err := NewProxy(routesConfig)
	if err != nil {
		t.Fatalf("failed to create gateway proxy: %v", err)
	}

	// Send five requests. Each should reach Identity and receive HTTP 500.
	for i := 1; i <= failureThreshold; i++ {
		request := httptest.NewRequest(
			http.MethodGet,
			"/api/v1/identity/health",
			nil,
		)

		recorder := httptest.NewRecorder()

		gateway.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf(
				"request %d: expected status %d, got %d",
				i,
				http.StatusInternalServerError,
				recorder.Code,
			)
		}
	}

	// All five requests must have reached Identity.
	if got := upstreamRequests.Load(); got != int32(failureThreshold) {
		t.Fatalf(
			"expected Identity to receive %d requests, got %d",
			failureThreshold,
			got,
		)
	}

	// Send a sixth request. The circuit should now be OPEN.
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/identity/health",
		nil,
	)

	recorder := httptest.NewRecorder()

	gateway.ServeHTTP(recorder, request)

	// The gateway should reject the request with HTTP 503.
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusServiceUnavailable,
			recorder.Code,
		)
	}

	// The sixth request must not reach Identity.
	if got := upstreamRequests.Load(); got != int32(failureThreshold) {
		t.Fatalf(
			"expected Identity to receive only %d requests, got %d",
			failureThreshold,
			got,
		)
	}

	// Retry-After must tell the client when it can retry.
	retryAfter := recorder.Header().Get("Retry-After")

	if retryAfter == "" {
		t.Fatal("expected Retry-After header, got none")
	}

	retrySeconds, err := strconv.Atoi(retryAfter)
	if err != nil {
		t.Fatalf("invalid Retry-After value %q: %v", retryAfter, err)
	}

	if retrySeconds < 1 {
		t.Fatalf("expected Retry-After to be at least 1 second, got %d", retrySeconds)
	}

	// Verify the Gateway's RFC 9457-style problem response.
	var prob problem.Details

	if err := json.Unmarshal(recorder.Body.Bytes(), &prob); err != nil {
		t.Fatalf("failed to decode problem response: %v", err)
	}

	if prob.Status != http.StatusServiceUnavailable {
		t.Errorf(
			"expected problem status %d, got %d",
			http.StatusServiceUnavailable,
			prob.Status,
		)
	}

	if prob.Code != "circuit_breaker_open" {
		t.Errorf(
			"expected error code %q, got %q",
			"circuit_breaker_open",
			prob.Code,
		)
	}

	if prob.RequestID == "" {
		t.Error("expected a request ID in the problem response")
	}

	if recorder.Header().Get("X-Request-Id") != prob.RequestID {
		t.Error("X-Request-Id header does not match problem requestId")
	}
}
