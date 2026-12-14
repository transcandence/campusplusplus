package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/transcandence/campusplusplus/api-gateway/internal/config"
)

// nginx is the gateway's only ingress and replaces X-Forwarded-For with the
// real client address. The director must forward that value; net/http then
// appends the immediate peer, which is the hop nginx's client travelled
// through.
func TestDirectorPreservesIngressForwardedFor(t *testing.T) {
	var gotForwardedFor string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotForwardedFor = r.Header.Get("X-Forwarded-For")
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	gateway, err := NewProxy([]config.RouteConfig{
		{
			ID:          "identity",
			Prefix:      "/api/v1/identity",
			Upstream:    upstream.URL,
			StripPrefix: "/api/v1",
		},
	})
	if err != nil {
		t.Fatalf("NewProxy() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/identity/health", nil)
	req.RemoteAddr = "172.30.250.2:4567"
	req.Header.Set("X-Forwarded-For", "203.0.113.10")

	rec := httptest.NewRecorder()
	gateway.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if want := "203.0.113.10, 172.30.250.2"; gotForwardedFor != want {
		t.Fatalf("upstream X-Forwarded-For = %q, want %q", gotForwardedFor, want)
	}
}

func TestDirectorRewritesMatchedRoute(t *testing.T) {
	var gotPath, gotQuery string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	gateway, err := NewProxy([]config.RouteConfig{
		{
			ID:          "identity",
			Prefix:      "/api/v1/identity",
			Upstream:    upstream.URL,
			StripPrefix: "/api/v1",
		},
	})
	if err != nil {
		t.Fatalf("NewProxy() error = %v", err)
	}

	rec := httptest.NewRecorder()
	gateway.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/identity/users?page=2", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotPath != "/identity/users" {
		t.Fatalf("upstream path = %q, want %q", gotPath, "/identity/users")
	}
	if gotQuery != "page=2" {
		t.Fatalf("upstream query = %q, want %q", gotQuery, "page=2")
	}
}

func TestDirectorSendsUnmatchedRequestToErrorHandler(t *testing.T) {
	gateway, err := NewProxy([]config.RouteConfig{
		{
			ID:          "identity",
			Prefix:      "/api/v1/identity",
			Upstream:    "http://127.0.0.1:1",
			StripPrefix: "/api/v1",
		},
	})
	if err != nil {
		t.Fatalf("NewProxy() error = %v", err)
	}

	rec := httptest.NewRecorder()
	gateway.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/nothing", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
