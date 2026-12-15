package handler

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	identityRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "campus",
			Subsystem: "identity",
			Name:      "http_requests_total",
			Help:      "Total number of HTTP requests handled by the Identity service.",
		},
		[]string{"method", "route", "status"},
	)

	identityRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "campus",
			Subsystem: "identity",
			Name:      "http_request_duration_seconds",
			Help:      "Duration of HTTP requests handled by the Identity service.",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"method", "route"},
	)

	identityRequestsInFlight = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "campus",
			Subsystem: "identity",
			Name:      "http_requests_in_flight",
			Help:      "Number of HTTP requests currently being handled by the Identity service.",
		},
	)
)

func Metrics() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.Request.URL.Path == "/metrics" {
			ctx.Next()
			return
		}

		start := time.Now()
		method := ctx.Request.Method

		route := ctx.FullPath()
		if route == "" {
			route = "unmatched"
		}

		identityRequestsInFlight.Inc()
		defer identityRequestsInFlight.Dec()

		ctx.Next()

		status := strconv.Itoa(ctx.Writer.Status())

		identityRequestsTotal.WithLabelValues(
			method,
			route,
			status,
		).Inc()

		identityRequestDuration.WithLabelValues(
			method,
			route,
		).Observe(time.Since(start).Seconds())
	}
}
