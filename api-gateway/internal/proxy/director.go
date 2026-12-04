// Package proxy provides functionality for proxy.
package proxy

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

type route struct {
	prefix  string
	target  *url.URL
	stripV1 bool
}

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
			trimmed := req.URL.Path
			if rt.stripV1 {
				trimmed = strings.TrimPrefix(req.URL.Path, "/api/v1")
				if !strings.HasPrefix(trimmed, "/") {
					trimmed = "/" + trimmed
				}
			}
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
		if clientIP, _, err := net.SplitHostPort(req.RemoteAddr); err == nil {
			if prior, ok := req.Header["X-Forwarded-For"]; ok {
				clientIP = strings.Join(prior, ", ") + ", " + clientIP
			}
			req.Header.Set("X-Forwarded-For", clientIP)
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
