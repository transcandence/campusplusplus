package proxy

import (
	"net/http"
	"net/http/httputil"
	"strings"

	"github.com/google/uuid"
	"github.com/transcandence/campusplusplus/api-gateway/internal/clientip"
)


func ensureRequestID(req *http.Request) {
	id := req.Header.Get("X-Request-Id")
	if _, err := uuid.Parse(id); err == nil {
		return
	}
	req.Header.Set("X-Request-Id", uuid.NewString())
}

func newRewrite(routes []route, resolver *clientip.Resolver) func(*httputil.ProxyRequest) {
	return func(pr *httputil.ProxyRequest) {
		req := pr.Out
		ensureRequestID(req)
		originalHost := pr.In.Host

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

		if ip := resolver.IP(pr.In); ip != nil {
			req.Header.Set("X-Forwarded-For", ip.String())
		} else {
			req.Header.Del("X-Forwarded-For")
		}
		if req.Header.Get("X-Forwarded-Proto") == "" {
			if pr.In.TLS != nil {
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
