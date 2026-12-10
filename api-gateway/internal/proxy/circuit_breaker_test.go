package proxy

import (
	"sync"
	"testing"
	"time"
)

func newTestCircuitBreaker() (*CircuitBreaker, func(time.Duration)) {
	currentTime := time.Date(
		2026, time.December, 8,
		10, 0, 0, 0,
		time.UTC,
	)

	cb := newCircuitBreakerWithClock(func() time.Time {
		return currentTime
	})

	advanceTime := func(duration time.Duration) {
		currentTime = currentTime.Add(duration)
	}

	return cb, advanceTime
}

func TestNewCircuitBreaker(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	if got := cb.State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}

	if cb.failureCount != 0 {
		t.Fatalf("expected failure count 0, got %d", cb.failureCount)
	}
}

func TestCircuitBreakerAllowsRequestsWhenClosed(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	permit, allowed := cb.Allow()

	if !allowed {
		t.Fatal("expected request to be allowed")
	}

	if permit == nil {
		t.Fatal("expected a valid permit")
	}

	if permit.probe {
		t.Fatal("normal CLOSED request must not be a probe")
	}
}

func TestCircuitBreakerOpensAfterFailureThreshold(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	for i := 1; i <= failureThreshold; i++ {
		permit, allowed := cb.Allow()
		if !allowed {
			t.Fatalf("request %d should be allowed", i)
		}

		cb.RecordFailure(permit)

		if i < failureThreshold && cb.State() != Closed {
			t.Fatalf("circuit opened too early after failure %d", i)
		}
	}

	if got := cb.State(); got != Open {
		t.Fatalf("expected OPEN after %d failures, got %s", failureThreshold, got)
	}

	if cb.failureCount != failureThreshold {
		t.Fatalf(
			"expected failure count %d, got %d",
			failureThreshold,
			cb.failureCount,
		)
	}
}

func TestCircuitBreakerSuccessResetsConsecutiveFailures(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	for i := 0; i < failureThreshold-1; i++ {
		permit, allowed := cb.Allow()
		if !allowed {
			t.Fatal("request should be allowed")
		}

		cb.RecordFailure(permit)
	}

	successPermit, allowed := cb.Allow()
	if !allowed {
		t.Fatal("successful request should be allowed")
	}

	cb.RecordSuccess(successPermit)

	if cb.failureCount != 0 {
		t.Fatalf("expected failure count 0, got %d", cb.failureCount)
	}

	for i := 0; i < failureThreshold-1; i++ {
		permit, allowed := cb.Allow()
		if !allowed {
			t.Fatal("request should be allowed after reset")
		}

		cb.RecordFailure(permit)
	}

	if got := cb.State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}
}

func TestCircuitBreakerRejectsRequestsWhileOpen(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	for i := 0; i < failureThreshold; i++ {
		permit, _ := cb.Allow()
		cb.RecordFailure(permit)
	}

	permit, allowed := cb.Allow()

	if allowed {
		t.Fatal("request should be rejected while circuit is OPEN")
	}

	if permit != nil {
		t.Fatal("rejected request must not receive a permit")
	}
}

func TestCircuitBreakerRejectsRequestsBeforeRecoveryTimeout(t *testing.T) {
	cb, advanceTime := newTestCircuitBreaker()

	for i := 0; i < failureThreshold; i++ {
		permit, _ := cb.Allow()
		cb.RecordFailure(permit)
	}

	advanceTime(openStateTimeout - time.Nanosecond)

	permit, allowed := cb.Allow()

	if allowed {
		t.Fatal("request should be rejected before recovery timeout")
	}

	if permit != nil {
		t.Fatal("rejected request must not receive a permit")
	}

	if got := cb.State(); got != Open {
		t.Fatalf("expected OPEN, got %s", got)
	}
}

func TestCircuitBreakerAllowsOneProbeAfterRecoveryTimeout(t *testing.T) {
	cb, advanceTime := newTestCircuitBreaker()

	for i := 0; i < failureThreshold; i++ {
		permit, _ := cb.Allow()
		cb.RecordFailure(permit)
	}

	advanceTime(openStateTimeout)

	permit, allowed := cb.Allow()

	if !allowed {
		t.Fatal("expected recovery probe to be allowed")
	}

	if permit == nil || !permit.probe {
		t.Fatal("expected a recovery probe permit")
	}

	if got := cb.State(); got != HalfOpen {
		t.Fatalf("expected HALF-OPEN, got %s", got)
	}
}

func TestCircuitBreakerRejectsConcurrentHalfOpenProbes(t *testing.T) {
	cb, advanceTime := newTestCircuitBreaker()

	for i := 0; i < failureThreshold; i++ {
		permit, _ := cb.Allow()
		cb.RecordFailure(permit)
	}

	advanceTime(openStateTimeout)

	// First request becomes the recovery probe.
	firstPermit, allowed := cb.Allow()
	if !allowed {
		t.Fatal("first recovery probe should be allowed")
	}

	if firstPermit == nil || !firstPermit.probe {
		t.Fatal("expected first request to be a recovery probe")
	}

	const concurrentRequests = 100

	var wg sync.WaitGroup
	var allowedCount int
	var countMu sync.Mutex

	for i := 0; i < concurrentRequests; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			_, requestAllowed := cb.Allow()

			if requestAllowed {
				countMu.Lock()
				allowedCount++
				countMu.Unlock()
			}
		}()
	}

	wg.Wait()

	if allowedCount != 0 {
		t.Fatalf(
			"expected 0 additional probes, got %d",
			allowedCount,
		)
	}

	cb.RecordSuccess(firstPermit)

	if got := cb.State(); got != Closed {
		t.Fatalf("expected CLOSED after successful probe, got %s", got)
	}
}

func TestCircuitBreakerClosesAfterSuccessfulProbe(t *testing.T) {
	cb, advanceTime := newTestCircuitBreaker()

	for i := 0; i < failureThreshold; i++ {
		permit, _ := cb.Allow()
		cb.RecordFailure(permit)
	}

	advanceTime(openStateTimeout)

	permit, allowed := cb.Allow()
	if !allowed {
		t.Fatal("recovery probe should be allowed")
	}

	cb.RecordSuccess(permit)

	if got := cb.State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}

	if cb.failureCount != 0 {
		t.Fatalf("expected failure count 0, got %d", cb.failureCount)
	}

	if cb.halfOpenInFlight {
		t.Fatal("expected recovery probe slot to be released")
	}
}

func TestCircuitBreakerReopensAfterFailedProbe(t *testing.T) {
	cb, advanceTime := newTestCircuitBreaker()

	for i := 0; i < failureThreshold; i++ {
		permit, _ := cb.Allow()
		cb.RecordFailure(permit)
	}

	advanceTime(openStateTimeout)

	permit, allowed := cb.Allow()
	if !allowed {
		t.Fatal("recovery probe should be allowed")
	}

	cb.RecordFailure(permit)

	if got := cb.State(); got != Open {
		t.Fatalf("expected OPEN after failed probe, got %s", got)
	}

	if cb.halfOpenInFlight {
		t.Fatal("expected recovery probe slot to be released")
	}

	// The failed probe must restart the recovery timeout.
	advanceTime(openStateTimeout - time.Nanosecond)

	_, allowed = cb.Allow()
	if allowed {
		t.Fatal("request should be rejected before the restarted timeout")
	}

	advanceTime(time.Nanosecond)

	_, allowed = cb.Allow()
	if !allowed {
		t.Fatal("request should be allowed after the restarted timeout")
	}
}

func TestCircuitBreakerIgnoresOldSuccessAfterOpening(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	// This request starts while the circuit is CLOSED.
	oldPermit, allowed := cb.Allow()
	if !allowed {
		t.Fatal("old request should be allowed")
	}

	// Five other requests fail and open the circuit.
	for i := 0; i < failureThreshold; i++ {
		permit, _ := cb.Allow()
		cb.RecordFailure(permit)
	}

	// The old request succeeds after the circuit has opened.
	cb.RecordSuccess(oldPermit)

	if got := cb.State(); got != Open {
		t.Fatalf("old success must not close circuit, got %s", got)
	}
}

func TestCircuitBreakerIgnoresOldFailureAfterRecovery(t *testing.T) {
	cb, advanceTime := newTestCircuitBreaker()

	// Request belongs to the original CLOSED generation.
	oldPermit, allowed := cb.Allow()
	if !allowed {
		t.Fatal("old request should be allowed")
	}

	for i := 0; i < failureThreshold; i++ {
		permit, _ := cb.Allow()
		cb.RecordFailure(permit)
	}

	advanceTime(openStateTimeout)

	// A recovery probe succeeds and closes the circuit.
	probePermit, allowed := cb.Allow()
	if !allowed {
		t.Fatal("recovery probe should be allowed")
	}

	cb.RecordSuccess(probePermit)

	// The old request fails after recovery.
	cb.RecordFailure(oldPermit)

	if got := cb.State(); got != Closed {
		t.Fatalf("old failure must not reopen circuit, got %s", got)
	}

	if cb.failureCount != 0 {
		t.Fatalf("expected failure count 0, got %d", cb.failureCount)
	}
}

func TestCircuitBreakerIgnoresDuplicateResults(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	permit, allowed := cb.Allow()
	if !allowed {
		t.Fatal("request should be allowed")
	}

	cb.RecordFailure(permit)
	cb.RecordFailure(permit)

	if cb.failureCount != 1 {
		t.Fatalf("expected one recorded failure, got %d", cb.failureCount)
	}

	cb.RecordSuccess(permit)

	if cb.failureCount != 1 {
		t.Fatalf("duplicate success must be ignored, got %d", cb.failureCount)
	}
}

func TestCircuitBreakerHandlesNilPermits(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	cb.RecordSuccess(nil)
	cb.RecordFailure(nil)

	if got := cb.State(); got != Closed {
		t.Fatalf("expected CLOSED, got %s", got)
	}

	if cb.failureCount != 0 {
		t.Fatalf("expected failure count 0, got %d", cb.failureCount)
	}
}

func TestCircuitBreakerRejectsUnknownState(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	cb.mu.Lock()
	cb.state = CircuitState(99)
	cb.mu.Unlock()

	permit, allowed := cb.Allow()

	if allowed {
		t.Fatal("request must be rejected for unknown circuit state")
	}

	if permit != nil {
		t.Fatal("unknown state must not return a permit")
	}

	if got := cb.State(); got != CircuitState(99) {
		t.Fatalf("unexpected state change: %d", got)
	}
}

func TestCircuitStateString(t *testing.T) {
	tests := []struct {
		state CircuitState
		want  string
	}{
		{Closed, "CLOSED"},
		{Open, "OPEN"},
		{HalfOpen, "HALF-OPEN"},
		{CircuitState(99), "UNKNOWN"},
	}

	for _, test := range tests {
		if got := test.state.String(); got != test.want {
			t.Errorf("String() = %q, want %q", got, test.want)
		}
	}
}

func TestCircuitBreakerConcurrentFailures(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	const requestCount = 100

	permits := make([]*CircuitPermit, 0, requestCount)

	// Acquire permits while the circuit is still CLOSED.
	for i := 0; i < requestCount; i++ {
		permit, allowed := cb.Allow()
		if !allowed {
			t.Fatalf("request %d should initially be allowed", i)
		}

		permits = append(permits, permit)
	}

	var wg sync.WaitGroup

	for _, permit := range permits {
		wg.Add(1)

		go func(p *CircuitPermit) {
			defer wg.Done()
			cb.RecordFailure(p)
		}(permit)
	}

	wg.Wait()

	if got := cb.State(); got != Open {
		t.Fatalf("expected OPEN after concurrent failures, got %s", got)
	}

	if cb.failureCount < failureThreshold {
		t.Fatalf(
			"expected at least %d failures, got %d",
			failureThreshold,
			cb.failureCount,
		)
	}

	if cb.failureCount > requestCount {
		t.Fatalf(
			"failure count cannot exceed request count: %d",
			cb.failureCount,
		)
	}
}

func TestCircuitBreakerConcurrentDuplicateCompletion(t *testing.T) {
	cb, _ := newTestCircuitBreaker()

	permit, allowed := cb.Allow()
	if !allowed {
		t.Fatal("request should be allowed")
	}

	const goroutines = 100

	var wg sync.WaitGroup

	for i := 0; i < goroutines; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			cb.RecordFailure(permit)
		}()
	}

	wg.Wait()

	if cb.failureCount != 1 {
		t.Fatalf(
			"expected exactly one recorded failure, got %d",
			cb.failureCount,
		)
	}
}
func TestNewCircuitBreakerUsesDefaultConfiguration(t *testing.T) {
	cb := NewCircuitBreaker()

	if cb.State() != Closed {
		t.Fatalf("expected CLOSED, got %s", cb.State())
	}

	if cb.failureThreshold != 5 {
		t.Fatalf("expected threshold 5, got %d", cb.failureThreshold)
	}

	if cb.recoveryTimeout != 30*time.Second {
		t.Fatalf(
			"expected recovery timeout 30s, got %s",
			cb.recoveryTimeout,
		)
	}

	if cb.now == nil {
		t.Fatal("expected clock function to be initialized")
	}
}

func TestRecordNeutralReleasesHalfOpenProbe(t *testing.T) {
	cb, advanceTime := newTestCircuitBreaker()

	// Open the circuit.
	for i := 0; i < failureThreshold; i++ {
		permit, allowed := cb.Allow()
		if !allowed {
			t.Fatal("expected request to be allowed")
		}
		cb.RecordFailure(permit)
	}

	// Wait for recovery timeout.
	advanceTime(openStateTimeout)

	// Obtain the HALF-OPEN probe.
	probe, allowed := cb.Allow()
	if !allowed {
		t.Fatal("expected recovery probe to be allowed")
	}

	// Record a neutral result, such as client cancellation.
	cb.RecordNeutral(probe)

	if cb.State() != HalfOpen {
		t.Fatalf("expected HALF-OPEN, got %s", cb.State())
	}

	// Another request should now be allowed as a recovery probe.
	nextProbe, allowed := cb.Allow()
	if !allowed {
		t.Fatal("expected another recovery probe to be allowed")
	}

	cb.RecordSuccess(nextProbe)

	if cb.State() != Closed {
		t.Fatalf("expected CLOSED, got %s", cb.State())
	}
}
