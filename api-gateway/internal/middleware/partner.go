// Package middleware provides functionality for middleware.
package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/transcandence/campusplusplus/api-gateway/internal/clientip"
	"github.com/transcandence/campusplusplus/api-gateway/internal/partnercache"
	"github.com/transcandence/campusplusplus/api-gateway/internal/partnerintrospect"
	"github.com/transcandence/campusplusplus/api-gateway/internal/ratelimit"
	"golang.org/x/sync/singleflight"
)

var errBulkheadFull = errors.New("partner introspection bulkhead full")

const (
	HeaderAPIKey        = "X-API-Key"
	HeaderPartnerPrefix = "X-Partner-"

	headerPartnerCompany = "X-Partner-Company-Id"
	headerPartnerCampus  = "X-Partner-Campus-Id"
	headerPartnerKey     = "X-Partner-Key-Id"
)

// Introspector resolves a hex SHA-256 key hash to a company/campus/key.
// *partnerintrospect.Client implements it.
type Introspector interface {
	Introspect(ctx context.Context, keyHash string) (partnerintrospect.Key, error)
}

// PartnerDeps wires the state PartnerAuth needs. Each field is supplied once
// at startup and shared across requests.
type PartnerDeps struct {
	Client            Introspector
	Cache             *partnercache.Cache
	Limiter           *ratelimit.Limiter
	KeyMaxLen         int
	Resolver          *clientip.Resolver
	PreAuth           *ratelimit.Limiter
	Flight            *singleflight.Group
	Inflight          chan struct{}
	IntrospectTimeout time.Duration
}

// isPartnerRoute reports whether path belongs to the partner surface.
func isPartnerRoute(path string) bool {
	return isPartnerPath(path)
}

// isInternalRoute reports whether path targets a service's internal surface,
// which must never be reachable from outside.
func isInternalRoute(path string) bool {
	return isInternalPath(path)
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

// PartnerAuth authenticates the partner surface. It runs after JwtAuth, so
// the caller has already been checked for non-partner routes. For partner
// routes it:
//
//  1. strips client-supplied key/tenant headers,
//  2. resolves X-API-Key (cache, then Identity introspection),
//  3. enforces a per-key rate limit,
//  4. injects X-Partner-Company-Id / Campus-Id / Key-Id for the upstream.
//
// It fails closed: if introspection is unreachable the request becomes a 503
// rather than being allowed through.
func PartnerAuth(deps PartnerDeps, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isPartnerRoute(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		// Read the key first, then strip, so the resolved headers cannot
		// collide with a spoofed X-Partner-* value.
		rawKey := r.Header.Get(HeaderAPIKey)
		stripClientIdentityHeaders(r.Header)

		if isInternalRoute(r.URL.Path) {
			writeProblem(w, r, http.StatusNotFound, "not_found", "No upstream route matches the requested path")
			return
		}

		if rawKey == "" {
			partnerAuthTotal.WithLabelValues("missing").Inc()
			writeProblem(w, r, http.StatusUnauthorized, "missing_api_key", "Missing X-API-Key header.")
			return
		}

		if deps.KeyMaxLen > 0 && len(rawKey) > deps.KeyMaxLen {
			partnerAuthTotal.WithLabelValues("invalid").Inc()
			writeProblem(w, r, http.StatusUnauthorized, "invalid_api_key", "The partner API key is invalid or has been revoked.")
			return
		}

		hash := partnerintrospect.HashKey(rawKey)

		info, ok := deps.Cache.Get(hash)
		if !ok {
			var ipKey string
			if deps.Resolver != nil {
				if ip := deps.Resolver.IP(r); ip != nil {
					ipKey = deps.Resolver.Key(ip)
				}
			}

			if deps.PreAuth != nil && ipKey != "" {
				res := deps.PreAuth.Allow(ipKey)
				if !res.Allowed {
					partnerAuthTotal.WithLabelValues("limited").Inc()
					partnerLimiterRejectionsTotal.WithLabelValues("preauth").Inc()
					w.Header().Set("Retry-After", strconv.Itoa(int(res.RetryAfter.Seconds()+0.999)))
					writeProblem(w, r, http.StatusTooManyRequests, "rate_limited", "Too many partner requests.")
					return
				}
			}

			flight := deps.Flight
			if flight == nil {
				flight = &singleflight.Group{}
			}

			value, err, _ := flight.Do(hash, func() (any, error) {
				if cached, ok := deps.Cache.Get(hash); ok {
					return cached, nil
				}

				if deps.Inflight != nil {
					select {
					case deps.Inflight <- struct{}{}:
						partnerIntrospectionInflight.Inc()
					default:
						return nil, errBulkheadFull
					}
				}

				timeout := deps.IntrospectTimeout
				if timeout <= 0 {
					timeout = 2 * time.Second
				}
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), timeout)
				defer cancel()

				start := time.Now()
				key, err := deps.Client.Introspect(ctx, hash)
				partnerIntrospectionDuration.Observe(time.Since(start).Seconds())

				if deps.Inflight != nil {
				    select {
				    case deps.Inflight <- struct{}{}:
				        defer func() {
				            <-deps.Inflight
				            partnerIntrospectionInflight.Dec()
				        }()
						
				        partnerIntrospectionInflight.Inc()
						
				    default:
				        return nil, errBulkheadFull
				    }
				}

				if err != nil {
					return nil, err
				}

				info := partnercache.KeyInfo{CompanyID: key.CompanyID, CampusID: key.CampusID, KeyID: key.KeyID}
				deps.Cache.Set(hash, info)
				return info, nil
			})

			if err != nil {
				if errors.Is(err, partnerintrospect.ErrKeyNotFound) {
					partnerAuthTotal.WithLabelValues("invalid").Inc()
					writeProblem(w, r, http.StatusUnauthorized, "invalid_api_key", "The partner API key is invalid or has been revoked.")
					return
				}

				if deps.PreAuth != nil && ipKey != "" {
					deps.PreAuth.Refund(ipKey, 1)
				}

				partnerAuthTotal.WithLabelValues("unavailable").Inc()
				if errors.Is(err, errBulkheadFull) {
					partnerLimiterRejectionsTotal.WithLabelValues("bulkhead").Inc()
					w.Header().Set("Retry-After", "1")
				} else {
					introspectionFailureLog.warn(logger, "partner key introspection failed",
						"path", r.URL.Path,
						"error", err.Error(),
					)
				}
				writeProblem(w, r, http.StatusServiceUnavailable, "upstream_unavailable", "Partner key validation is temporarily unavailable.")
				return
			}

			info = value.(partnercache.KeyInfo)
		}

		if res := deps.Limiter.Allow(strconv.FormatInt(info.KeyID, 10)); !res.Allowed {
			partnerAuthTotal.WithLabelValues("limited").Inc()
			partnerLimiterRejectionsTotal.WithLabelValues("key").Inc()
			w.Header().Set("Retry-After", strconv.Itoa(int(res.RetryAfter.Seconds()+0.999)))
			writeProblem(w, r, http.StatusTooManyRequests, "rate_limited", "Too many requests for this partner API key.")
			return
		}

		r.Header.Set(headerPartnerCompany, strconv.FormatInt(info.CompanyID, 10))
		r.Header.Set(headerPartnerCampus, strconv.FormatInt(info.CampusID, 10))
		r.Header.Set(headerPartnerKey, strconv.FormatInt(info.KeyID, 10))

		partnerAuthTotal.WithLabelValues("ok").Inc()
		next.ServeHTTP(w, r)
	})
}

// writeProblem emits an RFC 9457 problem+json response with the request id
// header, matching the shape the rest of the gateway uses.
func writeProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	id := requestID(r)
	problem := ProblemDetails{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Code:      code,
		Detail:    detail,
		Instance:  r.URL.Path,
		RequestID: id,
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Request-Id", id)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem)
}
