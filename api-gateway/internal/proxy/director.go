package proxy

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
)


func ensureRequestID(req *http.Request) {
	id := req.Header.Get("X-Request-Id")
	if _, err := uuid.Parse(id); err == nil {
		return
	}
	req.Header.Set("X-Request-Id", uuid.NewString())
}

// newDirector rewrites the outbound request for the matched route. It leaves
// X-Forwarded-For alone: net/http/httputil appends the immediate peer after
// Director returns, and nginx (the gateway's only ingress) has already
// replaced any client-supplied value with the real client address.
func newDirector(routes []route) func(*http.Request) {
	return func(req *http.Request) {
		removeHopByHeaders(req.Header)
		ensureRequestID(req)
		originalHost := req.Host

		matched := false
		for _, rt := range routes {
			if req.URL.Path != rt.prefix && !strings.HasPrefix(req.URL.Path, rt.prefix+"/") {
				continue
			}
			req.URL.Scheme = rt.target.Scheme
			req.URL.Host = rt.target.Host
			req.Host = rt.target.Host
			trimmed := strings.TrimPrefix(req.URL.Path, rt.stripPrefix)
			basePath := strings.TrimSuffix(rt.target.Path, "/")
			req.URL.Path = basePath + trimmed
			req.URL.RawPath = ""
			matched = true
			break
		}
		if !matched {
			req.URL.Scheme = ""
			req.URL.Host = ""
			return
		}

		if req.Header.Get("X-Forwarded-Proto") == "" {
			if req.TLS != nil {
				req.Header.Set("X-Forwarded-Proto", "https")
			} else {
				req.Header.Set("X-Forwarded-Proto", "http")
			}
		}
		if req.Header.Get("X-Forwarded-Host") == "" {
			req.Header.Set("X-Forwarded-Host", originalHost)
		}
	}
}
