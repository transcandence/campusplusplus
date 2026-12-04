// Package proxy provides functionality for proxy.
package proxy

import (
	"fmt"
	"net/http/httputil"
	"net/url"
)

func parsTarget(rawURL string) (*url.URL, error) {
	target, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return nil, fmt.Errorf("URL must contain a valid HTTP/HTTPS scheme and host")
	}
	return target, nil
}

func NewProxy(identityURL, housingURL string) (*httputil.ReverseProxy, error) {
	identityTarget, err := parsTarget(identityURL)
	if err != nil {
		return nil, fmt.Errorf("invalid IDENTITY_URL: %w", err)
	}
	housingTarget, err := parsTarget(housingURL)
	if err != nil {
		return nil, fmt.Errorf("invalid HOUSING_URL: %w", err)
	}
	routes := []route{
		{prefix: "/healthz", target: identityTarget, stripV1: true},
		{prefix: "/api/v1/identity", target: identityTarget, stripV1: true},
		{prefix: "/api/v1/housing", target: housingTarget, stripV1: true},
		// The partner contract paths include /api/v1 and the services
		// register them verbatim, so do not strip the prefix here.
		{prefix: "/api/v1/partner/shifts", target: housingTarget, stripV1: false},
		{prefix: "/api/v1/partner", target: identityTarget, stripV1: false},
	}
	proxy := &httputil.ReverseProxy{
		Director:     newDirector(routes),
		ErrorHandler: newErrorHandeler(),
	}
	return proxy, nil
}
