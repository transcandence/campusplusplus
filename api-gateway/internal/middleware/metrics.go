package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "http_requests_total",
			Help:      "Total number of HTTP requests received by the API Gateway.",
		},
		[]string{"method", "route", "status"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "http_request_duration_seconds",
			Help:      "Duration of HTTP requests handled by the API Gateway.",
		},
		[]string{"method", "route"},
	)

	httpRequestsInFlight = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "http_requests_in_flight",
			Help:      "Number of HTTP requests currently being handled by the API Gateway.",
		},
	)

	partnerAuthTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "partner_auth_total",
			Help:      "Partner authentication results.",
		},
		[]string{"result"},
	)

	partnerIntrospectionDuration = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "partner_introspection_duration_seconds",
			Help:      "Time spent calling Identity for partner key introspection.",
		},
	)

	partnerLimiterRejectionsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "partner_limiter_rejections_total",
			Help:      "Partner rate limiter rejections by scope.",
		},
		[]string{"scope"},
	)

	partnerIntrospectionInflight = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "partner_introspection_inflight",
			Help:      "Partner key introspections currently in flight.",
		},
	)
)

func Metrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		method := r.Method
		route := normalizeRoute(r.URL.Path)

		httpRequestsInFlight.Inc()
		defer httpRequestsInFlight.Dec()

		recorder := &statusRecorder{
			ResponseWriter: w,
		}
		next.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}

		httpRequestsTotal.WithLabelValues(
			method,
			route,
			strconv.Itoa(status),
		).Inc()

		httpRequestDuration.WithLabelValues(
			method,
			route,
		).Observe(time.Since(start).Seconds())

	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status != 0 {
		return
	}
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}

	return r.ResponseWriter.Write(data)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func normalizeRoute(path string) string {
	routes := []string{
		"/api/v1/identity",
		"/api/v1/housing",
		"/api/v1/partner",
		"/api/v1/transport",
	}

	for _, route := range routes {
		if path == route || strings.HasPrefix(path, route+"/") {
			return route
		}
	}
	if path == "/healthz" {
		return "/healthz"
	}
	return "other"
}
