package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/transcandence/campusplusplus/api-gateway/internal/partnercache"
	"github.com/transcandence/campusplusplus/api-gateway/internal/partnerintrospect"
	"github.com/transcandence/campusplusplus/api-gateway/internal/ratelimit"
)

type fakeIntrospector struct {
	key   partnerintrospect.Key
	err   error
	calls int
}

func (f *fakeIntrospector) Introspect(context.Context, string) (partnerintrospect.Key, error) {
	f.calls++
	if f.err != nil {
		return partnerintrospect.Key{}, f.err
	}
	return f.key, nil
}

func newPartnerDeps(t *testing.T, client Introspector) PartnerDeps {
	t.Helper()
	return PartnerDeps{
		Client:    client,
		Cache:     partnercache.New(time.Minute, 100, nil),
		Limiter:   ratelimit.New(60, 60, 0, nil),
		KeyMaxLen: 128,
	}
}

func partnerRequest(key string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/partner/operators", nil)
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	return req
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
