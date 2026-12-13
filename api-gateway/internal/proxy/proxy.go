package proxy

import (
	"fmt"
	"net/http/httputil"
	"net/url"
	"sort"

	"github.com/transcandence/campusplusplus/api-gateway/internal/clientip"
	"github.com/transcandence/campusplusplus/api-gateway/internal/config"
)

type route struct {
	prefix      string
	stripPrefix string
	target      *url.URL
}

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

// NewProxy builds a proxy that trusts no upstream proxy for client IP
// resolution. Callers that need trusted proxy handling should use
// NewProxyWithResolver.
func NewProxy(routesConfig []config.RouteConfig) (*httputil.ReverseProxy, error) {
	resolver, err := clientip.New(nil)
	if err != nil {
		return nil, err
	}
	return NewProxyWithResolver(routesConfig, resolver)
}

// NewProxyWithResolver builds a proxy using resolver to determine the client
// IP written to X-Forwarded-For.
func NewProxyWithResolver(routesConfig []config.RouteConfig, resolver *clientip.Resolver) (*httputil.ReverseProxy, error) {
	if resolver == nil {
		var err error
		resolver, err = clientip.New(nil)
		if err != nil {
			return nil, err
		}
	}

	routes := make([]route, 0, len(routesConfig))

	for _, routeConfig := range routesConfig {
		target, err := parsTarget(routeConfig.Upstream)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid upstream for route %q: %w",
				routeConfig.ID,
				err,
			)
		}

		routes = append(routes, route{
			prefix:      routeConfig.Prefix,
			stripPrefix: routeConfig.StripPrefix,
			target:      target,
		})
	}

	sort.SliceStable(routes, func(i, j int) bool {
		return len(routes[i].prefix) > len(routes[j].prefix)
	})

	upstreamTransport := NewUpstreamTransport()
	circuitBreakerTransport := NewCircuitBreakerTransport(upstreamTransport, routes)

	return &httputil.ReverseProxy{
		Rewrite:      newRewrite(routes, resolver),
		Transport:    circuitBreakerTransport,
		ErrorHandler: newErrorHandeler(),
	}, nil
}
