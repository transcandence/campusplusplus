// Package middleware provides functionality for middleware.
package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/transcandence/campusplusplus/api-gateway/internal/partnerkeys"
	"github.com/transcandence/campusplusplus/api-gateway/internal/problem"
	"github.com/transcandence/campusplusplus/api-gateway/internal/ratelimit"
)

const (
	HeaderAPIKey        = "X-API-Key"
	HeaderPartnerPrefix = "X-Partner-"

	headerPartnerCompany = "X-Partner-Company-Id"
	headerPartnerCampus  = "X-Partner-Campus-Id"
	headerPartnerKey     = "X-Partner-Key-Id"

	partnerAuthChallenge = `ApiKey realm="campus-partner"`
)

func partnerUnauthorized(w http.ResponseWriter, r *http.Request, code, detail string) {
	w.Header().Set("WWW-Authenticate", partnerAuthChallenge)
	problem.Respond(w, r, http.StatusUnauthorized, code, detail)
}

type PartnerDeps struct {
	Keys         *partnerkeys.Snapshot
	Limiter      *ratelimit.Limiter
	KeyMaxLen    int
	MaxStaleness time.Duration
	Now          func() time.Time
}

func stripClientIdentityHeaders(h http.Header) {
	h.Del(HeaderAPIKey)
	h.Del("X-Internal-Api-Token")
	h.Del("X-Internal-Token")
	for name := range h {
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(HeaderPartnerPrefix)) {
			h.Del(name)
		}
	}
}

func PartnerAuth(deps PartnerDeps, next http.Handler) http.Handler {
	now := deps.Now
	if now == nil {
		now = time.Now
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isPartnerPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		rawKey := r.Header.Get(HeaderAPIKey)
		stripClientIdentityHeaders(r.Header)

		if rawKey == "" {
			partnerAuthTotal.WithLabelValues("missing").Inc()
			partnerUnauthorized(w, r, "missing_api_key", "Missing X-API-Key header.")
			return
		}

		if deps.KeyMaxLen > 0 && len(rawKey) > deps.KeyMaxLen {
			partnerAuthTotal.WithLabelValues("invalid").Inc()
			partnerUnauthorized(w, r, "invalid_api_key", "The partner API key is invalid or has been revoked.")
			return
		}

		if deps.Keys == nil || !deps.Keys.Synced() {
			partnerAuthTotal.WithLabelValues("unsynced").Inc()
			problem.Respond(w, r, http.StatusServiceUnavailable, "upstream_unavailable", "Partner key validation is starting up.")
			return
		}

		if deps.MaxStaleness > 0 && deps.Keys.Age(now()) > deps.MaxStaleness {
			partnerAuthTotal.WithLabelValues("stale").Inc()
			w.Header().Set("Retry-After", "5")
			problem.Respond(w, r, http.StatusServiceUnavailable, "upstream_unavailable", "Partner key validation is temporarily unavailable.")
			return
		}

		info, ok := deps.Keys.Lookup(partnerkeys.HashKey(rawKey))
		if !ok {
			partnerAuthTotal.WithLabelValues("invalid").Inc()
			partnerUnauthorized(w, r, "invalid_api_key", "The partner API key is invalid or has been revoked.")
			return
		}

		if res := deps.Limiter.Allow(strconv.FormatInt(info.KeyID, 10)); !res.Allowed {
			partnerAuthTotal.WithLabelValues("limited").Inc()
			partnerLimiterRejectionsTotal.WithLabelValues("key").Inc()
			w.Header().Set("Retry-After", strconv.Itoa(int(res.RetryAfter.Seconds()+0.999)))
			problem.Respond(w, r, http.StatusTooManyRequests, "rate_limited", "Too many requests for this partner API key.")
			return
		}

		r.Header.Set(headerPartnerCompany, strconv.FormatInt(info.CompanyID, 10))
		r.Header.Set(headerPartnerCampus, strconv.FormatInt(info.CampusID, 10))
		r.Header.Set(headerPartnerKey, strconv.FormatInt(info.KeyID, 10))

		partnerAuthTotal.WithLabelValues("ok").Inc()
		next.ServeHTTP(w, r)
	})
}
