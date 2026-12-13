package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/transcandence/campusplusplus/api-gateway/internal/clientip"
	"github.com/transcandence/campusplusplus/api-gateway/internal/config"
)

func TestDirectorOverwritesSpoofedForwardedForFromUntrustedPeer(t *testing.T) {
	var gotForwardedFor string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotForwardedFor = r.Header.Get("X-Forwarded-For")
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	resolver, err := clientip.New(nil)
	if err != nil {
		t.Fatalf("clientip.New() error = %v", err)
	}

	gateway, err := NewProxyWithResolver([]config.RouteConfig{
		{
			ID:          "identity",
			Prefix:      "/api/v1/identity",
			Upstream:    upstream.URL,
			StripPrefix: "/api/v1",
		},
	}, resolver)
	if err != nil {
		t.Fatalf("NewProxyWithResolver() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/identity/health", nil)
	req.RemoteAddr = "203.0.113.10:4567"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")

	rec := httptest.NewRecorder()
	gateway.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotForwardedFor != "203.0.113.10" {
		t.Fatalf("upstream X-Forwarded-For = %q, want real peer %q", gotForwardedFor, "203.0.113.10")
	}
}
