package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// roundTripperFunc allows us to simulate an upstream service.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(
	req *http.Request,
) (*http.Response, error) {
	return f(req)
}

// Creates a fake HTTP response.
func fakeResponse(statusCode int) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("")),
	}
}

// Creates an HTTP request for a test upstream.
func newTransportTestRequest(
	t *testing.T,
	rawURL string,
) *http.Request {
	t.Helper()

	req, err := http.NewRequest(
		http.MethodGet,
		rawURL+"/test",
		nil,
	)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}

	return req
}

// Creates a CircuitBreakerTransport with one upstream.
func newTestTransport(
	t *testing.T,
	next http.RoundTripper,
	rawURL string,
) (*CircuitBreakerTransport, string) {
	t.Helper()

	target, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("failed to parse upstream URL: %v", err)
	}

	transport := NewCircuitBreakerTransport(
		next,
		[]route{
			{target: target},
		},
	)

	return transport, upstreamKey(target)
}

// Forces an OPEN breaker into its HALF-OPEN state by
// moving its last failure time into the past.
func forceHalfOpen(t *testing.T, breaker *CircuitBreaker) {
	t.Helper()

	breaker.mu.Lock()
	breaker.lastFailureTime = time.Now().Add(-openStateTimeout - time.Second)
	breaker.mu.Unlock()
}

// Opens a breaker by recording the required number of failures.
func openTestBreaker(t *testing.T, breaker *CircuitBreaker) {
	t.Helper()

	for i := 0; i < failureThreshold; i++ {
		permit, allowed := breaker.Allow()
		if !allowed {
			t.Fatal("expected request to be allowed")
		}

		breaker.RecordFailure(permit)
	}

	if breaker.State() != Open {
		t.Fatalf(
			"expected OPEN, got %s",
			breaker.State(),
		)
	}
}

// ---------------------------------------------------------
// 1. HTTP 500 opens the circuit.
// ---------------------------------------------------------

func TestTransportOpensAfterFiveHTTP500Responses(t *testing.T) {
	var requests atomic.Int32

	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		return fakeResponse(http.StatusInternalServerError), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	for i := 0; i < failureThreshold; i++ {
		response, err := transport.RoundTrip(
			newTransportTestRequest(t, "http://identity:8080"),
		)

		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}

		response.Body.Close()
	}

	if got := transport.breakers[key].State(); got != Open {
		t.Fatalf("expected OPEN, got %s", got)
	}

	if got := requests.Load(); got != int32(failureThreshold) {
		t.Fatalf("expected %d upstream requests, got %d", failureThreshold, got)
	}

	_, err := transport.RoundTrip(
		newTransportTestRequest(t, "http://identity:8080"),
	)

	var circuitErr *CircuitOpenError
	if !errors.As(err, &circuitErr) {
		t.Fatalf("expected CircuitOpenError, got %v", err)
	}

	if requests.Load() != int32(failureThreshold) {
		t.Fatal("upstream received a request while circuit was OPEN")
	}
}

// ---------------------------------------------------------
// 2. HTTP 503 opens the circuit.
// ---------------------------------------------------------

func TestTransportOpensAfterFiveHTTP503Responses(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return fakeResponse(http.StatusServiceUnavailable), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	for i := 0; i < failureThreshold; i++ {
		response, err := transport.RoundTrip(
			newTransportTestRequest(t, "http://identity:8080"),
		)

		if err != nil {
			t.Fatal(err)
		}

		response.Body.Close()
	}

	if got := transport.breakers[key].State(); got != Open {
		t.Fatalf("expected OPEN, got %s", got)
	}
}

// ---------------------------------------------------------
// 3. HTTP 502 does not count as a failure.
// ---------------------------------------------------------

func TestTransportHTTP502IsNeutral(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return fakeResponse(http.StatusBadGateway), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	for i := 0; i < failureThreshold+2; i++ {
		response, err := transport.RoundTrip(
			newTransportTestRequest(t, "http://identity:8080"),
		)

		if err != nil {
			t.Fatal(err)
		}

		response.Body.Close()
	}

	if got := transport.breakers[key].State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}
}

// ---------------------------------------------------------
// 4. HTTP 4xx does not count as a failure.
// ---------------------------------------------------------

func TestTransportHTTP4xxIsNeutral(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return fakeResponse(http.StatusNotFound), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	for i := 0; i < failureThreshold+2; i++ {
		response, err := transport.RoundTrip(
			newTransportTestRequest(t, "http://identity:8080"),
		)

		if err != nil {
			t.Fatal(err)
		}

		response.Body.Close()
	}

	if got := transport.breakers[key].State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}
}

// ---------------------------------------------------------
// 5. HTTP 2xx resets consecutive failures.
// ---------------------------------------------------------

func TestTransportHTTPSuccessResetsFailureCount(t *testing.T) {
	var requests atomic.Int32

	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		count := requests.Add(1)

		if count == 5 {
			return fakeResponse(http.StatusOK), nil
		}

		return fakeResponse(http.StatusInternalServerError), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	for i := 0; i < 8; i++ {
		response, err := transport.RoundTrip(
			newTransportTestRequest(t, "http://identity:8080"),
		)

		if err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}

		response.Body.Close()
	}

	breaker := transport.breakers[key]

	if got := breaker.State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}

	if breaker.failureCount != 3 {
		t.Fatalf("expected 3 consecutive failures, got %d", breaker.failureCount)
	}
}

// ---------------------------------------------------------
// 6. HTTP 3xx is considered successful.
// ---------------------------------------------------------

func TestTransportHTTP3xxResetsFailureCount(t *testing.T) {
	var requests atomic.Int32

	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		count := requests.Add(1)

		if count == 5 {
			return fakeResponse(http.StatusFound), nil
		}

		return fakeResponse(http.StatusInternalServerError), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	for i := 0; i < 8; i++ {
		response, err := transport.RoundTrip(
			newTransportTestRequest(t, "http://identity:8080"),
		)

		if err != nil {
			t.Fatal(err)
		}

		response.Body.Close()
	}

	if got := transport.breakers[key].failureCount; got != 3 {
		t.Fatalf("expected 3 failures, got %d", got)
	}
}

// ---------------------------------------------------------
// 7. Network errors count as failures.
// ---------------------------------------------------------

func TestTransportNetworkErrorsOpenCircuit(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	for i := 0; i < failureThreshold; i++ {
		_, err := transport.RoundTrip(
			newTransportTestRequest(t, "http://identity:8080"),
		)

		if err == nil {
			t.Fatal("expected transport error")
		}
	}

	if got := transport.breakers[key].State(); got != Open {
		t.Fatalf("expected OPEN, got %s", got)
	}
}

// ---------------------------------------------------------
// 8. Client cancellation is neutral.
// ---------------------------------------------------------

func TestTransportClientCancellationIsNeutral(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return nil, req.Context().Err()
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	req := newTransportTestRequest(t, "http://identity:8080").WithContext(ctx)

	_, err := transport.RoundTrip(req)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if got := transport.breakers[key].State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}

	if got := transport.breakers[key].failureCount; got != 0 {
		t.Fatalf("expected 0 failures, got %d", got)
	}
}

// ---------------------------------------------------------
// 9. OPEN circuit returns CircuitOpenError.
// ---------------------------------------------------------

func TestTransportRejectsRequestWhenOpen(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return fakeResponse(http.StatusOK), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	openTestBreaker(t, transport.breakers[key])

	_, err := transport.RoundTrip(
		newTransportTestRequest(t, "http://identity:8080"),
	)

	var circuitErr *CircuitOpenError

	if !errors.As(err, &circuitErr) {
		t.Fatalf("expected CircuitOpenError, got %v", err)
	}

	if circuitErr.Upstream != key {
		t.Fatalf("expected upstream %s, got %s", key, circuitErr.Upstream)
	}
}

// ---------------------------------------------------------
// 10. OPEN circuit reports RetryAfter.
// ---------------------------------------------------------

func TestTransportOpenCircuitReportsRetryAfter(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return fakeResponse(http.StatusOK), nil
	})

	transport, _ := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	breaker := transport.breakers["http://identity:8080"]
	openTestBreaker(t, breaker)

	_, err := transport.RoundTrip(
		newTransportTestRequest(t, "http://identity:8080"),
	)

	var circuitErr *CircuitOpenError
	if !errors.As(err, &circuitErr) {
		t.Fatalf("expected CircuitOpenError, got %v", err)
	}

	if circuitErr.RetryAfter <= 0 {
		t.Fatalf("expected positive RetryAfter, got %v", circuitErr.RetryAfter)
	}

	if circuitErr.RetryAfter > openStateTimeout {
		t.Fatalf(
			"RetryAfter should not exceed %v, got %v",
			openStateTimeout,
			circuitErr.RetryAfter,
		)
	}
}

// ---------------------------------------------------------
// 11. Recovery timeout allows a HALF-OPEN probe.
// ---------------------------------------------------------

func TestTransportAllowsProbeAfterRecoveryTimeout(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return fakeResponse(http.StatusOK), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	breaker := transport.breakers[key]
	openTestBreaker(t, breaker)
	forceHalfOpen(t, breaker)

	response, err := transport.RoundTrip(
		newTransportTestRequest(t, "http://identity:8080"),
	)

	if err != nil {
		t.Fatalf("expected recovery probe to succeed, got %v", err)
	}

	response.Body.Close()

	if got := breaker.State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}
}

// ---------------------------------------------------------
// 12. Successful HALF-OPEN probe closes the circuit.
// ---------------------------------------------------------

func TestTransportSuccessfulProbeClosesCircuit(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return fakeResponse(http.StatusOK), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	breaker := transport.breakers[key]
	openTestBreaker(t, breaker)
	forceHalfOpen(t, breaker)

	response, err := transport.RoundTrip(
		newTransportTestRequest(t, "http://identity:8080"),
	)

	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()

	if got := breaker.State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}
}

// ---------------------------------------------------------
// 13. Failed HALF-OPEN probe reopens the circuit.
// ---------------------------------------------------------

func TestTransportFailedProbeReopensCircuit(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return fakeResponse(http.StatusInternalServerError), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	breaker := transport.breakers[key]
	openTestBreaker(t, breaker)
	forceHalfOpen(t, breaker)

	response, err := transport.RoundTrip(
		newTransportTestRequest(t, "http://identity:8080"),
	)

	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()

	if got := breaker.State(); got != Open {
		t.Fatalf("expected OPEN, got %s", got)
	}
}

// ---------------------------------------------------------
// 14. Neutral HALF-OPEN probe releases the probe.
// ---------------------------------------------------------

func TestTransportNeutralProbeReleasesProbe(t *testing.T) {
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return fakeResponse(http.StatusBadGateway), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	breaker := transport.breakers[key]
	openTestBreaker(t, breaker)
	forceHalfOpen(t, breaker)

	response, err := transport.RoundTrip(
		newTransportTestRequest(t, "http://identity:8080"),
	)

	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()

	if got := breaker.State(); got != HalfOpen {
		t.Fatalf("expected HALF-OPEN, got %s", got)
	}

	// The next recovery probe should be allowed.
	permit, allowed := breaker.Allow()
	if !allowed {
		t.Fatal("expected next recovery probe to be allowed")
	}

	breaker.RecordSuccess(permit)

	if got := breaker.State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}
}

// ---------------------------------------------------------
// 15. Only one concurrent HALF-OPEN probe is allowed.
// ---------------------------------------------------------

func TestTransportAllowsOnlyOneConcurrentProbe(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		close(entered)
		<-release
		return fakeResponse(http.StatusOK), nil
	})

	transport, key := newTestTransport(
		t,
		next,
		"http://identity:8080",
	)

	breaker := transport.breakers[key]
	openTestBreaker(t, breaker)
	forceHalfOpen(t, breaker)

	var wg sync.WaitGroup
	wg.Add(1)

	go func() {
		defer wg.Done()

		response, err := transport.RoundTrip(
			newTransportTestRequest(t, "http://identity:8080"),
		)

		if err != nil {
			t.Errorf("probe failed: %v", err)
			return
		}

		response.Body.Close()
	}()

	<-entered

	// While the first probe is running, another request must be rejected.
	_, err := transport.RoundTrip(
		newTransportTestRequest(t, "http://identity:8080"),
	)

	var circuitErr *CircuitOpenError
	if !errors.As(err, &circuitErr) {
		t.Fatalf("expected CircuitOpenError, got %v", err)
	}

	close(release)
	wg.Wait()

	if got := breaker.State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}
}

// ---------------------------------------------------------
// 16. Routes with the same upstream share one breaker.
// ---------------------------------------------------------

func TestTransportRoutesWithSameUpstreamShareBreaker(t *testing.T) {
	identity, _ := url.Parse("http://identity:8080")
	health, _ := url.Parse("http://identity:8080")

	transport := NewCircuitBreakerTransport(
		http.DefaultTransport,
		[]route{
			{prefix: "/api/v1/identity", target: identity},
			{prefix: "/healthz", target: health},
		},
	)

	if len(transport.breakers) != 1 {
		t.Fatalf("expected one breaker, got %d", len(transport.breakers))
	}

	if transport.breakers[upstreamKey(identity)] !=
		transport.breakers[upstreamKey(health)] {
		t.Fatal("routes with the same upstream must share a breaker")
	}
}

// ---------------------------------------------------------
// 17. Different upstreams have independent breakers.
// ---------------------------------------------------------

func TestTransportDifferentUpstreamsHaveIndependentBreakers(t *testing.T) {
	identity, _ := url.Parse("http://identity:8080")
	housing, _ := url.Parse("http://housing:8080")

	transport := NewCircuitBreakerTransport(
		http.DefaultTransport,
		[]route{
			{prefix: "/api/v1/identity", target: identity},
			{prefix: "/api/v1/housing", target: housing},
		},
	)

	identityBreaker := transport.breakers[upstreamKey(identity)]
	housingBreaker := transport.breakers[upstreamKey(housing)]

	if identityBreaker == housingBreaker {
		t.Fatal("Identity and Housing must have independent breakers")
	}

	openTestBreaker(t, identityBreaker)

	if got := housingBreaker.State(); got != Closed {
		t.Fatalf("expected Housing breaker CLOSED, got %s", got)
	}
}

// ---------------------------------------------------------
// 18. Unknown upstream returns an error.
// ---------------------------------------------------------

func TestTransportUnknownUpstreamReturnsError(t *testing.T) {
	transport, _ := newTestTransport(
		t,
		http.DefaultTransport,
		"http://identity:8080",
	)

	_, err := transport.RoundTrip(
		newTransportTestRequest(t, "http://unknown:8080"),
	)

	if err == nil {
		t.Fatal("expected error for unknown upstream")
	}

	if errors.Is(err, ErrCircuitOpen) {
		t.Fatal("unknown upstream must not return ErrCircuitOpen")
	}
}

// ---------------------------------------------------------
// 19. Nil underlying transport uses DefaultTransport.
// ---------------------------------------------------------

func TestTransportNilNextUsesDefaultTransport(t *testing.T) {
	transport, _ := newTestTransport(
		t,
		nil,
		"http://identity:8080",
	)

	if transport.next != http.DefaultTransport {
		t.Fatal("expected http.DefaultTransport")
	}
}
