// Package proxy provides functionality for proxy.
package proxy

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Creates a test Director with one route.
func newTestDirector(t *testing.T) func(*http.Request) {
	t.Helper()

	target, err := url.Parse("http://identity:8080")
	if err != nil {
		t.Fatal(err)
	}

	routes := []route{
		{
			prefix:      "/api/v1/auth",
			stripPrefix: "/api/v1",
			target:      target,
		},
	}

	return newDirector(routes)
}

// Test 1: Verify that the Director correctly rewrites the URL.
func TestDirectorRouteRewrite(t *testing.T) {
	director := newTestDirector(t)

	req := httptest.NewRequest(
		http.MethodPost,
		"http://localhost:8080/api/v1/auth/login",
		strings.NewReader(`{"email":"test@example.com"}`),
	)

	req.Header.Set("Content-Type", "application/json")

	director(req)

	if req.URL.Scheme != "http" {
		t.Errorf("URL scheme = %q, want http", req.URL.Scheme)
	}

	if req.URL.Host != "identity:8080" {
		t.Errorf("URL host = %q, want identity:8080", req.URL.Host)
	}

	if req.URL.Path != "/auth/login" {
		t.Errorf("URL path = %q, want /auth/login", req.URL.Path)
	}

	if req.Host != "identity:8080" {
		t.Errorf("request Host = %q, want identity:8080", req.Host)
	}

	if req.Header.Get("Content-Type") != "application/json" {
		t.Error("Content-Type should be preserved")
	}
}

// Test 2: Verify that unmatched routes are not rewritten.
func TestDirectorUnmatchedRoute(t *testing.T) {
	director := newTestDirector(t)

	req := httptest.NewRequest(
		http.MethodGet,
		"http://localhost:8080/api/v1/housing/rooms",
		nil,
	)

	originalPath := req.URL.Path
	originalHost := req.Host

	director(req)

	if req.URL.Scheme != "" {
		t.Errorf("expected empty scheme, got %q", req.URL.Scheme)
	}

	if req.URL.Host != "" {
		t.Errorf("expected empty URL host, got %q", req.URL.Host)
	}

	if req.URL.Path != originalPath {
		t.Errorf("path changed: got %q, want %q", req.URL.Path, originalPath)
	}

	if req.Host != originalHost {
		t.Errorf("request Host changed: got %q, want %q", req.Host, originalHost)
	}
}

// Test 3: Verify that route prefixes are matched on path boundaries.
func TestDirectorDoesNotMatchSimilarPrefix(t *testing.T) {
	director := newTestDirector(t)

	req := httptest.NewRequest(
		http.MethodGet,
		"http://localhost:8080/api/v1/authentication",
		nil,
	)

	director(req)

	if req.URL.Scheme != "" || req.URL.Host != "" {
		t.Error("route with a similar but different prefix should not match")
	}
}

// Test 4: Verify that all six protected headers survive.
func TestRemoveHopByHeadersPreservesProtectedHeaders(t *testing.T) {
	header := make(http.Header)

	protected := map[string]string{
		"Authorization": "Bearer test-token",
		"X-Request-Id":  "request-123",
		"X-User-Id":     "42",
		"X-User-Role":   "student",
		"X-Campus-Id":   "7",
		"X-Session-Id":  "9001",
	}

	for name, value := range protected {
		header.Set(name, value)
	}

	header.Set(
		"Connection",
		"Authorization, X-Request-Id, X-User-Id, X-User-Role, X-Campus-Id, X-Session-Id, X-Custom",
	)

	header.Set("X-Custom", "remove-me")

	removeHopByHeaders(header)

	for name, expected := range protected {
		if got := header.Get(name); got != expected {
			t.Errorf("header %s = %q, want %q", name, got, expected)
		}
	}

	if got := header.Get("X-Custom"); got != "" {
		t.Errorf("X-Custom should be deleted, got %q", got)
	}

	if got := header.Get("Connection"); got != "" {
		t.Errorf("Connection should be deleted, got %q", got)
	}
}

// Test 5: Verify that standard hop-by-hop headers are removed.
func TestRemoveHopByHeadersRemovesHopByHopHeaders(t *testing.T) {
	header := make(http.Header)

	for _, name := range hopbyHeaders {
		header.Set(name, "test-value")
	}

	removeHopByHeaders(header)

	for _, name := range hopbyHeaders {
		if got := header.Get(name); got != "" {
			t.Errorf("header %s should be removed, got %q", name, got)
		}
	}
}

// Test 6: Verify that a valid existing request ID is preserved.
func TestEnsureRequestIDPreservesValidID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	expected := uuid.NewString()
	req.Header.Set("X-Request-Id", expected)

	ensureRequestID(req)

	if got := req.Header.Get("X-Request-Id"); got != expected {
		t.Errorf("request ID = %q, want %q", got, expected)
	}
}

// Test 7: Verify that a missing or invalid request ID is replaced.
func TestEnsureRequestIDGeneratesValidID(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{name: "missing request ID", id: ""},
		{name: "invalid request ID", id: "not-a-uuid"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("X-Request-Id", tc.id)

			ensureRequestID(req)

			got := req.Header.Get("X-Request-Id")

			if _, err := uuid.Parse(got); err != nil {
				t.Fatalf("expected valid UUID, got %q", got)
			}

			if got == tc.id {
				t.Error("expected a new request ID")
			}
		})
	}
}

// Test 8: Verify that the client IP is forwarded.
func TestDirectorForwardedFor(t *testing.T) {
	director := newTestDirector(t)

	req := httptest.NewRequest(
		http.MethodGet,
		"http://localhost:8080/api/v1/auth/me",
		nil,
	)

	req.RemoteAddr = "192.168.1.10:54321"
	req.Header.Set("X-Forwarded-For", "203.0.113.5")

	director(req)

	expected := "203.0.113.5, 192.168.1.10"

	if got := req.Header.Get("X-Forwarded-For"); got != expected {
		t.Errorf("X-Forwarded-For = %q, want %q", got, expected)
	}
}

// Test 9: Verify that HTTP and HTTPS protocols are forwarded correctly.
func TestDirectorForwardedProto(t *testing.T) {
	tests := []struct {
		name     string
		useTLS   bool
		expected string
	}{
		{name: "HTTP request", useTLS: false, expected: "http"},
		{name: "HTTPS request", useTLS: true, expected: "https"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			director := newTestDirector(t)

			req := httptest.NewRequest(
				http.MethodGet,
				"http://localhost:8080/api/v1/auth/me",
				nil,
			)

			if tc.useTLS {
				req.TLS = &tls.ConnectionState{}
			}

			director(req)

			if got := req.Header.Get("X-Forwarded-Proto"); got != tc.expected {
				t.Errorf("X-Forwarded-Proto = %q, want %q", got, tc.expected)
			}
		})
	}
}

// Test 10: Verify that the original client-facing host is forwarded.
func TestDirectorForwardedHost(t *testing.T) {
	director := newTestDirector(t)

	req := httptest.NewRequest(
		http.MethodGet,
		"http://localhost:8080/api/v1/auth/me",
		nil,
	)

	director(req)

	if got := req.Header.Get("X-Forwarded-Host"); got != "localhost:8080" {
		t.Errorf("X-Forwarded-Host = %q, want localhost:8080", got)
	}

	if got := req.Host; got != "identity:8080" {
		t.Errorf("backend request Host = %q, want identity:8080", got)
	}
}

// Test 11: Verify that an existing forwarded host is not overwritten.
func TestDirectorPreservesExistingForwardedHost(t *testing.T) {
	director := newTestDirector(t)

	req := httptest.NewRequest(
		http.MethodGet,
		"http://localhost:8080/api/v1/auth/me",
		nil,
	)

	req.Header.Set("X-Forwarded-Host", "campus.example.com")

	director(req)

	if got := req.Header.Get("X-Forwarded-Host"); got != "campus.example.com" {
		t.Errorf("X-Forwarded-Host = %q, want campus.example.com", got)
	}
}

// Test 12: Verify that multiple Connection header values are processed.
func TestRemoveHopByHeadersMultipleConnectionValues(t *testing.T) {
	header := make(http.Header)

	header.Set("X-Custom-One", "remove-one")
	header.Set("X-Custom-Two", "remove-two")
	header.Set("X-User-Role", "student")

	header.Add("Connection", "X-Custom-One")
	header.Add("Connection", "X-Custom-Two, X-User-Role")

	removeHopByHeaders(header)

	if header.Get("X-Custom-One") != "" {
		t.Error("X-Custom-One should be removed")
	}

	if header.Get("X-Custom-Two") != "" {
		t.Error("X-Custom-Two should be removed")
	}

	if got := header.Get("X-User-Role"); got != "student" {
		t.Errorf("X-User-Role = %q, want student", got)
	}
}
