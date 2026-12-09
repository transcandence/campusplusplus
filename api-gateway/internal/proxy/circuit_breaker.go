package proxy

import (
	"sync"
	"sync/atomic"
	"time"
)

type CircuitState int

const (
	Closed CircuitState = iota
	Open
	HalfOpen
)

const (
	failureThreshold = 5
	openStateTimeout = 30 * time.Second
)

type CircuitPermit struct {
	generation uint64
	probe      bool
	completed  atomic.Bool
}

type CircuitBreaker struct {
	mu               sync.Mutex
	state            CircuitState
	failureCount     int
	lastFailureTime  time.Time
	failureThreshold int
	recoveryTimeout  time.Duration
	halfOpenInFlight bool
	generation       uint64
	now              func() time.Time
}

func NewCircuitBreaker() *CircuitBreaker {
	return newCircuitBreakerWithClock(time.Now)
}

func newCircuitBreakerWithClock(now func() time.Time) *CircuitBreaker {
	if now == nil {
		now = time.Now
	}
	return &CircuitBreaker{
		state:            Closed,
		failureThreshold: failureThreshold,
		recoveryTimeout:  openStateTimeout,
		now:              now,
	}
}

func (cb *CircuitBreaker) Allow() (*CircuitPermit, bool) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case Closed:
		return &CircuitPermit{generation: cb.generation}, true
	case Open:
		if cb.now().Sub(cb.lastFailureTime) < cb.recoveryTimeout {
			return nil, false
		}
		cb.state = HalfOpen
		cb.generation++
		cb.halfOpenInFlight = true
		return &CircuitPermit{generation: cb.generation, probe: true}, true
	case HalfOpen:
		if cb.halfOpenInFlight {
			return nil, false
		}
		cb.halfOpenInFlight = true
		return &CircuitPermit{generation: cb.generation, probe: true}, true
	default:
		return nil, false
	}
}

func (cb *CircuitBreaker) RecordSuccess(permit *CircuitPermit) {
	if permit == nil {
		return
	}
	if !permit.completed.CompareAndSwap(false, true) {
		return
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if permit.generation != cb.generation {
		return
	}
	if permit.probe {
		if cb.state != HalfOpen || !cb.halfOpenInFlight {
			return
		}
		cb.state = Closed
		cb.failureCount = 0
		cb.halfOpenInFlight = false
		cb.lastFailureTime = time.Time{}
		cb.generation++
		return
	}
	if cb.state == Closed {
		cb.failureCount = 0
		cb.lastFailureTime = time.Time{}
	}
}

func (cb *CircuitBreaker) RecordFailure(permit *CircuitPermit) {
	if permit == nil {
		return
	}
	if !permit.completed.CompareAndSwap(false, true) {
		return
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if permit.generation != cb.generation {
		return
	}
	if permit.probe {
		if cb.state != HalfOpen || !cb.halfOpenInFlight {
			return
		}
		cb.state = Open
		cb.failureCount = 0
		cb.lastFailureTime = cb.now()
		cb.halfOpenInFlight = false
		cb.generation++
		return
	}
	if cb.state == Closed {
		cb.failureCount++
		cb.lastFailureTime = cb.now()
		if cb.failureCount >= cb.failureThreshold {
			cb.state = Open
			cb.halfOpenInFlight = false
			cb.generation++
		}
	}
}

func (cb *CircuitBreaker) RecordNeutral(permit *CircuitPermit) {
	if permit == nil {
		return
	}
	if !permit.completed.CompareAndSwap(false, true) {
		return
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if permit.generation != cb.generation {
		return
	}
	if permit.probe && cb.state == HalfOpen && cb.halfOpenInFlight {
		cb.halfOpenInFlight = false
	}
}

func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

func (state CircuitState) String() string {
	switch state {
	case Closed:
		return "CLOSED"
	case Open:
		return "OPEN"
	case HalfOpen:
		return "HALF-OPEN"
	default:
		return "UNKNOWN"
	}
}

func (cb *CircuitBreaker) RetryAfter() time.Duration {
    cb.mu.Lock()
    defer cb.mu.Unlock()

    switch cb.state {
    case Open:
        remaining := cb.recoveryTimeout -
            cb.now().Sub(cb.lastFailureTime)

        if remaining < time.Second {
            return time.Second
        }

        return remaining

    case HalfOpen:
        return time.Second

    default:
        return 0
    }
}