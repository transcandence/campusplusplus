package proxy

import (
	"net"
	"net/http"
	"time"
)

const (
	upstreamConnectionTimeout     = 3 * time.Second
	upstreamKeepAlive             = 30 * time.Second
	upstreamResponseHeaderTimeout = 5 * time.Second
	upstreamIdleConnTimeout       = 90 * time.Second
	upstreamExpectContinueTimeout = 1 * time.Second

	maxIdleConnections        = 100
	maxIdleConnectionsPerHost = 10
)

func NewUpstreamTransport() *http.Transport {
	dailer := &net.Dialer{
		Timeout:   upstreamConnectionTimeout,
		KeepAlive: upstreamKeepAlive,
	}

	return &http.Transport{
		DialContext:           dailer.DialContext,
		ResponseHeaderTimeout: upstreamResponseHeaderTimeout,
		IdleConnTimeout:       upstreamIdleConnTimeout,
		ExpectContinueTimeout: upstreamExpectContinueTimeout,
		MaxIdleConns:          maxIdleConnections,
		MaxIdleConnsPerHost:   maxIdleConnectionsPerHost,
	}
}
