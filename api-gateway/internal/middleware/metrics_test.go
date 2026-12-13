package middleware

import (
	"net/http"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/transcandence/campusplusplus/api-gateway/internal/partnerintrospect"
	"github.com/transcandence/campusplusplus/api-gateway/internal/ratelimit"
)

func TestPartnerAuthMetrics(t *testing.T) {
	beforeMissing := testutil.ToFloat64(partnerAuthTotal.WithLabelValues("missing"))
	beforeInvalid := testutil.ToFloat64(partnerAuthTotal.WithLabelValues("invalid"))
	beforeUnavailable := testutil.ToFloat64(partnerAuthTotal.WithLabelValues("unavailable"))
	beforeOK := testutil.ToFloat64(partnerAuthTotal.WithLabelValues("ok"))
	beforeLimited := testutil.ToFloat64(partnerAuthTotal.WithLabelValues("limited"))
	beforeLimiterKey := testutil.ToFloat64(partnerLimiterRejectionsTotal.WithLabelValues("key"))

	// missing
	serve(PartnerAuth(newPartnerDeps(t, &fakeIntrospector{}), http.NotFoundHandler()), partnerRequest(""))

	// invalid: wrong key
	wrong := newPartnerDeps(t, &fakeIntrospector{err: partnerintrospect.ErrKeyNotFound})
	serve(PartnerAuth(wrong, http.NotFoundHandler()), partnerRequest("wrong-key"))

	// invalid: oversized
	oversized := newPartnerDeps(t, &fakeIntrospector{})
	oversized.KeyMaxLen = 4
	serve(PartnerAuth(oversized, http.NotFoundHandler()), partnerRequest("12345"))

	// unavailable
	unavailable := newPartnerDeps(t, &fakeIntrospector{err: partnerintrospect.ErrUnavailable})
	serve(PartnerAuth(unavailable, http.NotFoundHandler()), partnerRequest("unavailable-key"))

	// valid
	valid := newPartnerDeps(t, &fakeIntrospector{key: partnerintrospect.Key{CompanyID: 1, CampusID: 1, KeyID: 1}})
	serve(PartnerAuth(valid, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})), partnerRequest("valid-key"))

	// limited: first request allowed, second rejected
	limited := newPartnerDeps(t, &fakeIntrospector{key: partnerintrospect.Key{CompanyID: 1, CampusID: 1, KeyID: 2}})
	limited.Limiter = ratelimit.New(1, 1, 0, nil)
	limitedHandler := PartnerAuth(limited, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	serve(limitedHandler, partnerRequest("limited-key"))
	serve(limitedHandler, partnerRequest("limited-key"))

	tests := []struct {
		name   string
		got    float64
		before float64
		want   float64
	}{
		{name: "missing", got: testutil.ToFloat64(partnerAuthTotal.WithLabelValues("missing")), before: beforeMissing, want: 1},
		{name: "invalid", got: testutil.ToFloat64(partnerAuthTotal.WithLabelValues("invalid")), before: beforeInvalid, want: 2},
		{name: "unavailable", got: testutil.ToFloat64(partnerAuthTotal.WithLabelValues("unavailable")), before: beforeUnavailable, want: 1},
		{name: "ok", got: testutil.ToFloat64(partnerAuthTotal.WithLabelValues("ok")), before: beforeOK, want: 2},
		{name: "limited", got: testutil.ToFloat64(partnerAuthTotal.WithLabelValues("limited")), before: beforeLimited, want: 1},
		{name: "limiter key", got: testutil.ToFloat64(partnerLimiterRejectionsTotal.WithLabelValues("key")), before: beforeLimiterKey, want: 1},
	}
	for _, tt := range tests {
		if got := tt.got - tt.before; got != tt.want {
			t.Errorf("%s delta = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestNormalizeRoutePartner(t *testing.T) {
	if got := normalizeRoute("/api/v1/partner/operators"); got != "/api/v1/partner" {
		t.Fatalf("normalizeRoute() = %q, want /api/v1/partner", got)
	}
}

func TestPartnerPreAuthMetrics(t *testing.T) {
	beforeLimited := testutil.ToFloat64(partnerAuthTotal.WithLabelValues("limited"))
	beforePreAuth := testutil.ToFloat64(partnerLimiterRejectionsTotal.WithLabelValues("preauth"))

	client := &mapIntrospector{keys: map[string]partnerintrospect.Key{}}
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(1, 1, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	serve(handler, preauthRequest("wrong-1", "203.0.113.1:1234"))
	serve(handler, preauthRequest("wrong-2", "203.0.113.1:1234"))

	if got := testutil.ToFloat64(partnerAuthTotal.WithLabelValues("limited")) - beforeLimited; got != 1 {
		t.Errorf("limited delta = %v, want 1", got)
	}
	if got := testutil.ToFloat64(partnerLimiterRejectionsTotal.WithLabelValues("preauth")) - beforePreAuth; got != 1 {
		t.Errorf("preauth rejection delta = %v, want 1", got)
	}
}
