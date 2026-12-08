package proxy

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"log/slog"
	"errors"
)

var ErrCircuitOpen = errors.New("circuit breaker is open")

type CircuitOpenError struct {
	Upstream string
}

func (e *CircuitOpenError) Error() string {
	return fmt.Sprintf("circuit breaker is open for upstream: %s", e.Upstream)
}

func (e *CircuitOpenError) Unwrap() error {
	return ErrCircuitOpen
}

type CircuitBreakerTransport struct {
	next           http.RoundTripper
	breakers map[string]*CircuitBreaker
}

func NewCircuitBreakerTransport(next http.RoundTripper, routes []route) *CircuitBreakerTransport {
	if next == nil {
		next = http.DefaultTransport
	}

	breakers := make(map[string]*CircuitBreaker)
	for _, r := range routes {
		breakers[r.target] = NewCircuitBreaker()
		if  _, ok := breakers[r.target]; !ok {
			
	}
}