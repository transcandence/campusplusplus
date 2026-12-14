package proxy

import (
	"fmt"
	"net/http/httputil"
	"net/url"
	"sort"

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

// NewProxy builds the gateway's reverse proxy from the route table.
func NewProxy(routesConfig []config.RouteConfig) (*httputil.ReverseProxy, error) {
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
		Director:     newDirector(routes),
		Transport:    circuitBreakerTransport,
		ErrorHandler: newErrorHandeler(),
	}, nil
}
