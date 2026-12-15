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

// partnerUnauthorized writes the partner contract's 401 with its ApiKey challenge.
func partnerUnauthorized(w http.ResponseWriter, r *http.Request, code, detail string) {
	w.Header().Set("WWW-Authenticate", partnerAuthChallenge)
	problem.Respond(w, r, http.StatusUnauthorized, code, detail)
}

// PartnerDeps wires the state PartnerAuth needs. Each field is supplied once
// at startup and shared across requests.
type PartnerDeps struct {
	// Keys is the snapshot the poller keeps current. Partner requests are
	// resolved against it and never call Identity.
	Keys *partnerkeys.Snapshot
	// Limiter enforces the per-key request budget.
	Limiter *ratelimit.Limiter
	// KeyMaxLen rejects oversized keys before hashing. Zero disables the cap.
	KeyMaxLen int
	// MaxStaleness fails partner auth closed once the snapshot has not been
	// confirmed for this long. Zero disables the check.
	MaxStaleness time.Duration
	// Now is injectable for tests. Nil means time.Now.
	Now func() time.Time
}

// stripClientIdentityHeaders removes every header a client must not be able
// to spoof: the partner key itself, any X-Partner-* header, and the internal
// token header. The gateway re-injects X-Partner-* only after validation.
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

// PartnerAuth authenticates the partner surface. It runs before JwtAuth and
// passes every non-partner path straight through. For partner routes it:
//
//  1. strips client-supplied key/tenant headers,
//  2. resolves X-API-Key against the local key snapshot,
//  3. enforces a per-key rate limit,
//  4. injects X-Partner-Company-Id / Campus-Id / Key-Id for the upstream.
//
// The snapshot is filled by partnerkeys.Poller, so a request never reaches
// Identity. It fails closed: an unsynced or stale snapshot is a 503, and an
// unknown key is a 401.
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

		// Read the key first, then strip, so the resolved headers cannot
		// collide with a spoofed X-Partner-* value.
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
			// A cold start has no snapshot yet. Failing closed keeps the
			// partner contract honest rather than guessing.
			partnerAuthTotal.WithLabelValues("unsynced").Inc()
			problem.Respond(w, r, http.StatusServiceUnavailable, "upstream_unavailable", "Partner key validation is starting up.")
			return
		}

		if deps.MaxStaleness > 0 && deps.Keys.Age(now()) > deps.MaxStaleness {
			// The last successful poll is too old to be trusted, so revocation
			// can no longer be bounded. Fail closed until a poll succeeds.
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
