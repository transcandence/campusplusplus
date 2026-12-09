
package proxy

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"net/http/httputil"
	"testing"
	"time"

	"github.com/transcandence/campusplusplus/api-gateway/internal/config"
)

// testClock lets tests advance time without waiting for the real recovery timeout.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestClock() *testClock {
	return &testClock{
		now: time.Now(),
	}
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *testClock) Advance(duration time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(duration)
}

// newRecoveryTestGateway creates a real ReverseProxy and replaces its
// breaker with one that uses the test clock.
func newRecoveryTestGateway(
	t *testing.T,
	upstreamURL string,
	clock *testClock,
) (*httputil.ReverseProxy, *CircuitBreaker) {
	t.Helper()

	target, err := url.Parse(upstreamURL)
	if err != nil {
		t.Fatalf("failed to parse upstream URL: %v", err)
	}

	routes := []config.RouteConfig{
		{
			ID:          "identity",
			Prefix:      "/api/v1/identity",
			Upstream:    upstreamURL,
			StripPrefix: "/api/v1",
		},
	}

	gateway, err := NewProxy(routes)
	if err != nil {
		t.Fatalf("failed to create proxy: %v", err)
	}

	transport, ok := gateway.Transport.(*CircuitBreakerTransport)
	if !ok {
		t.Fatal("gateway transport is not CircuitBreakerTransport")
	}

	breaker := newCircuitBreakerWithClock(clock.Now)

	// Replace the default breaker before sending any requests.
	transport.breakers[upstreamKey(target)] = breaker

	return gateway, breaker
}

func sendRecoveryTestRequest(
	t *testing.T,
	gateway http.Handler,
	expectedStatus int,
) {
	t.Helper()

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/identity/health",
		nil,
	)

	recorder := httptest.NewRecorder()

	gateway.ServeHTTP(recorder, request)

	if recorder.Code != expectedStatus {
		t.Fatalf(
			"expected HTTP status %d, got %d; response: %s",
			expectedStatus,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

// TestCircuitBreakerRecoveryAfterSuccessfulProbe verifies that:
// 1. Five failures open the circuit.
// 2. Requests are blocked while the circuit is open.
// 3. After the recovery timeout, one probe is allowed.
// 4. A successful probe closes the circuit.
func TestCircuitBreakerRecoveryAfterSuccessfulProbe(t *testing.T) {
	var upstreamRequests atomic.Int32

	upstream := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			count := upstreamRequests.Add(1)

			if count <= int32(failureThreshold) {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}

			w.WriteHeader(http.StatusOK)
		},
	))
	defer upstream.Close()

	clock := newTestClock()

	gateway, breaker := newRecoveryTestGateway(
		t,
		upstream.URL,
		clock,
	)

	// Step 1: Five failures should open the circuit.
	for i := 0; i < failureThreshold; i++ {
		sendRecoveryTestRequest(
			t,
			gateway,
			http.StatusInternalServerError,
		)
	}

	if breaker.State() != Open {
		t.Fatalf(
			"expected circuit state OPEN after %d failures, got %s",
			failureThreshold,
			breaker.State(),
		)
	}

	// Step 2: The next request must be blocked.
	sendRecoveryTestRequest(t, gateway, http.StatusServiceUnavailable)

	if got := upstreamRequests.Load(); got != int32(failureThreshold) {
		t.Fatalf(
			"expected %d upstream requests while circuit is open, got %d",
			failureThreshold,
			got,
		)
	}

	// Step 3: Advance beyond the recovery timeout.
	clock.Advance(openStateTimeout + time.Second)

	// Step 4: The recovery probe should succeed and close the circuit.
	sendRecoveryTestRequest(t, gateway, http.StatusOK)

	if breaker.State() != Closed {
		t.Fatalf(
			"expected circuit state CLOSED after successful probe, got %s",
			breaker.State(),
		)
	}

	if got := upstreamRequests.Load(); got != int32(failureThreshold+1) {
		t.Fatalf(
			"expected %d upstream requests, got %d",
			failureThreshold+1,
			got,
		)
	}
}

// TestCircuitBreakerRecoveryAfterFailedProbe verifies that:
// 1. Five failures open the circuit.
// 2. After the recovery timeout, a probe is allowed.
// 3. If the probe fails, the circuit opens again.
// 4. Further requests are blocked.
func TestCircuitBreakerRecoveryAfterFailedProbe(t *testing.T) {
	var upstreamRequests atomic.Int32

	upstream := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			upstreamRequests.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		},
	))
	defer upstream.Close()

	clock := newTestClock()

	gateway, breaker := newRecoveryTestGateway(
		t,
		upstream.URL,
		clock,
	)

	// Step 1: Five failures should open the circuit.
	for i := 0; i < failureThreshold; i++ {
		sendRecoveryTestRequest(
			t,
			gateway,
			http.StatusInternalServerError,
		)
	}

	if breaker.State() != Open {
		t.Fatalf(
			"expected circuit state OPEN, got %s",
			breaker.State(),
		)
	}

	// Step 2: Advance beyond the recovery timeout.
	clock.Advance(openStateTimeout + time.Second)

	// Step 3: The recovery probe fails.
	sendRecoveryTestRequest(
		t,
		gateway,
		http.StatusInternalServerError,
	)

	if breaker.State() != Open {
		t.Fatalf(
			"expected circuit state OPEN after failed probe, got %s",
			breaker.State(),
		)
	}

	// Step 4: The next request must be blocked again.
	sendRecoveryTestRequest(
		t,
		gateway,
		http.StatusServiceUnavailable,
	)

	expectedRequests := int32(failureThreshold + 1)

	if got := upstreamRequests.Load(); got != expectedRequests {
		t.Fatalf(
			"expected %d upstream requests, got %d",
			expectedRequests,
			got,
		)
	}
}
