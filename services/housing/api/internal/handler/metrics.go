package handler

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	housingRequestTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "campus",
			Subsystem: "housing",
			Name:      "http_requests_total",
			Help:      "Total number of HTTP requests handled by the Housing service.",
		},
		[]string{"method", "route", "status"},
	)
	housingRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "campus",
			Subsystem: "housing",
			Name:      "http_request_duration_seconds",
			Help:      "Duration of HTTP requests handled by the Housing service.",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"method", "route"},
	)
	housingRequestsInFlight = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "campus",
			Subsystem: "housing",
			Name:      "http_requests_in_flight",
			Help:      "Number of HTTP requests currently being handled by the Housing service.",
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

		housingRequestsInFlight.Inc()
		defer housingRequestsInFlight.Dec()

		ctx.Next()
		status := strconv.Itoa(ctx.Writer.Status())

		housingRequestTotal.WithLabelValues(
			method,
			route,
			status,
		).Inc()

		housingRequestDuration.WithLabelValues(
			method,
			route,
		).Observe(time.Since(start).Seconds())
	}
}
