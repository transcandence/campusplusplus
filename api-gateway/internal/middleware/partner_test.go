package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/transcandence/campusplusplus/api-gateway/internal/partnerintrospect"
)

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) ProblemDetails {
	t.Helper()
	var problem ProblemDetails
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v; body=%s", err, rec.Body.String())
	}
	return problem
}

func TestPartnerAuthValidKeyInjectsTenantHeaders(t *testing.T) {
	client := &fakeIntrospector{key: partnerintrospect.Key{CompanyID: 7, CampusID: 3, KeyID: 9}}
	deps := newPartnerDeps(t, client)

	var got *http.Request
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusNoContent)
	})

	req := partnerRequest("campus_partner_valid")
	req.Header.Set("X-API-Key", "campus_partner_valid")
	req.Header.Set("X-Partner-Company-Id", "999")
	req.Header.Set("X-Partner-Campus-Id", "999")
	req.Header.Set("X-Partner-Key-Id", "999")
	req.Header.Set("X-Internal-Api-Token", "spoofed")
	req.Header.Set("X-Internal-Token", "spoofed")

	rec := serve(PartnerAuth(deps, next), req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if got == nil {
		t.Fatal("upstream was not reached")
	}
	if client.calls != 1 {
		t.Fatalf("introspection calls = %d, want 1", client.calls)
	}
	if got.Header.Get("X-API-Key") != "" {
		t.Error("X-API-Key reached upstream")
	}
	if got.Header.Get("X-Internal-Api-Token") != "" {
		t.Error("X-Internal-Api-Token reached upstream")
	}
	if got.Header.Get("X-Internal-Token") != "" {
		t.Error("X-Internal-Token reached upstream")
	}
	if got.Header.Get("X-Partner-Company-Id") != "7" {
		t.Errorf("X-Partner-Company-Id = %q, want 7", got.Header.Get("X-Partner-Company-Id"))
	}
	if got.Header.Get("X-Partner-Campus-Id") != "3" {
		t.Errorf("X-Partner-Campus-Id = %q, want 3", got.Header.Get("X-Partner-Campus-Id"))
	}
	if got.Header.Get("X-Partner-Key-Id") != "9" {
		t.Errorf("X-Partner-Key-Id = %q, want 9", got.Header.Get("X-Partner-Key-Id"))
	}
}

func TestPartnerAuthMissingKey(t *testing.T) {
	client := &fakeIntrospector{}
	deps := newPartnerDeps(t, client)

	rec := serve(PartnerAuth(deps, http.NotFoundHandler()), partnerRequest(""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	problem := decodeProblem(t, rec)
	if problem.Code != "missing_api_key" {
		t.Fatalf("code = %q, want missing_api_key", problem.Code)
	}
	if _, err := uuid.Parse(problem.RequestID); err != nil {
		t.Fatalf("requestId = %q, want a generated UUID", problem.RequestID)
	}
	if got := rec.Header().Get("X-Request-Id"); got != problem.RequestID {
		t.Fatalf("X-Request-Id = %q, want %q", got, problem.RequestID)
	}
	if client.calls != 0 {
		t.Fatalf("introspection calls = %d, want 0", client.calls)
	}
}

func TestPartnerAuthWrongKey(t *testing.T) {
	client := &fakeIntrospector{err: partnerintrospect.ErrKeyNotFound}
	deps := newPartnerDeps(t, client)

	rec := serve(PartnerAuth(deps, http.NotFoundHandler()), partnerRequest("wrong-key"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if problem := decodeProblem(t, rec); problem.Code != "invalid_api_key" {
		t.Fatalf("code = %q, want invalid_api_key", problem.Code)
	}
	if client.calls != 1 {
		t.Fatalf("introspection calls = %d, want 1", client.calls)
	}
}

func TestPartnerAuthIntrospectionError(t *testing.T) {
	client := &fakeIntrospector{err: partnerintrospect.ErrUnavailable}
	deps := newPartnerDeps(t, client)

	rec := serve(PartnerAuth(deps, http.NotFoundHandler()), partnerRequest("some-key"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if problem := decodeProblem(t, rec); problem.Code != "upstream_unavailable" {
		t.Fatalf("code = %q, want upstream_unavailable", problem.Code)
	}
	if client.calls != 1 {
		t.Fatalf("introspection calls = %d, want 1", client.calls)
	}
}

func TestPartnerAuthOversizedKeyIsRejectedBeforeIntrospection(t *testing.T) {
	client := &fakeIntrospector{key: partnerintrospect.Key{CompanyID: 1, CampusID: 1, KeyID: 1}}
	deps := newPartnerDeps(t, client)
	deps.KeyMaxLen = 8

	rec := serve(PartnerAuth(deps, http.NotFoundHandler()), partnerRequest(strings.Repeat("x", 9)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if problem := decodeProblem(t, rec); problem.Code != "invalid_api_key" {
		t.Fatalf("code = %q, want invalid_api_key", problem.Code)
	}
	if client.calls != 0 {
		t.Fatalf("introspection calls = %d, want 0", client.calls)
	}
}

func TestPartnerAuthFullChainReachesUpstream(t *testing.T) {
	client := &fakeIntrospector{key: partnerintrospect.Key{CompanyID: 7, CampusID: 3, KeyID: 9}}
	deps := newPartnerDeps(t, client)

	reached := false
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		if got := r.Header.Get("X-Partner-Company-Id"); got != "7" {
			t.Errorf("X-Partner-Company-Id = %q, want 7", got)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	genericLimiter := NewRateLimiter(100, 10)
	chain := PartnerAuth(deps, JwtAuth(nil, genericLimiter.Middleware(upstream, cfg.Proutes), cfg.Proutes))

	rec := serve(chain, partnerRequest("campus_partner_valid"))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if !reached {
		t.Fatal("upstream was not reached through the full chain")
	}
}
