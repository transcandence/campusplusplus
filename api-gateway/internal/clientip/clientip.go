// Package clientip resolves the client address for a request, optionally
// trusting a bounded set of upstream proxies.
package clientip

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// Resolver resolves client IPs against a fixed set of trusted proxy CIDRs.
type Resolver struct {
	trusted []*net.IPNet
}

// New builds a resolver. An empty list means no proxy is trusted, so
// X-Forwarded-For is ignored entirely.
func New(trustedCIDRs []string) (*Resolver, error) {
	resolver := &Resolver{}
	for _, raw := range trustedCIDRs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}

		_, network, err := net.ParseCIDR(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", raw, err)
		}
		resolver.trusted = append(resolver.trusted, network)
	}

	return resolver, nil
}

// IP returns the client IP for req. It uses RemoteAddr unless the peer is a
// trusted proxy, in which case it walks X-Forwarded-For from right to left and
// returns the first non-trusted entry. Malformed or unusable chains fall back
// to the peer address. X-Forwarded-For is never used when the peer is not
// trusted.
func (r *Resolver) IP(req *http.Request) net.IP {
	peer := remoteIP(req.RemoteAddr)
	if peer == nil {
		return nil
	}
	if !r.isTrusted(peer) {
		return peer
	}

	values := req.Header.Values("X-Forwarded-For")
	if len(values) == 0 {
		return peer
	}

	chain := strings.Split(strings.Join(values, ","), ",")
	for i := len(chain) - 1; i >= 0; i-- {
		token := strings.TrimSpace(chain[i])
		if token == "" {
			return peer
		}

		ip := net.ParseIP(token)
		if ip == nil {
			return peer
		}
		ip = normalize(ip)
		if r.isTrusted(ip) {
			continue
		}
		return ip
	}

	return peer
}

// Key returns a stable limiter key for ip: IPv4 addresses are used as-is and
// IPv6 addresses are collapsed to their /64 network.
func (r *Resolver) Key(ip net.IP) string {
	ip = normalize(ip)
	if ip == nil {
		return ""
	}
	if ip.To4() != nil {
		return ip.String()
	}
	return ip.Mask(net.CIDRMask(64, 128)).String()
}

func (r *Resolver) isTrusted(ip net.IP) bool {
	for _, network := range r.trusted {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func remoteIP(remoteAddr string) net.IP {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}

	// Strip a zone identifier such as fe80::1%eth0; it is not part of the IP.
	if zone := strings.LastIndex(host, "%"); zone >= 0 {
		host = host[:zone]
	}

	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return nil
	}
	return normalize(ip)
}

func normalize(ip net.IP) net.IP {
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	return ip
}
