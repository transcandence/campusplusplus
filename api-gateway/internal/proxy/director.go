package proxy

import (
	"net/http"
	"net/http/httputil"
	"strings"

	"github.com/google/uuid"
	"github.com/transcandence/campusplusplus/api-gateway/internal/clientip"
)

var hopbyHeaders = []string{
	"Connection",
	"Proxy-Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"TE",
	"Trailer",
	"Transfer-Encoding",
	"Upgrade",
}

var headersnotToRemove = []string{
	"X-Request-Id",
	"Authorization",
	"x-user-id",
	"x-user-role",
	"x-campus-id",
	"x-session-id",
}

func removeHopByHeaders(header http.Header) {
	for _, h := range header.Values("Connection") {
		for _, token := range strings.Split(h, ",") {
			token = strings.TrimSpace(token)

			if token == "" {
				continue
			}

			shouldRemove := true

			for _, h2 := range headersnotToRemove {
				if strings.EqualFold(token, h2) {
					shouldRemove = false
					break
				}
			}

			if shouldRemove {
				header.Del(token)
			}
		}
	}

	for _, h := range hopbyHeaders {
		header.Del(h)
	}
}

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
		removeHopByHeaders(req.Header)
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

		// Rewrite mode does not append the peer automatically, so this is the
		// only X-Forwarded-For value the upstream can see.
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
