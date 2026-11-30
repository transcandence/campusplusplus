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
			Name: "http_requests_total",
			Help: "Total number of HTTP requests received by the API Gateway.",
		},
		[]string{"method", "route", "status"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name: "http_requests_durtion_seconds",
			Help: "Duration of HTTP requests handled by the API Gateway.",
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

)

func Metrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request){
		start := time.Now()

		method := r.Method
		route := normalizeRoute(r.URL.Path)

		httpRequestsInFlight.Inc()
		defer httpRequestsInFlight.Dec()

		recorder := &statusRecorder{
			http.ResponseWriter: w,
		}
		next.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.statusOK
		}

		httpRequestsTotal.WithLabelValues(
			method,
			route,
			strconv.Itoa(status)
		).Inc()

		httpRequestDuration.WithLabelValues(
			method,
			route,
		).Observe(time.Since(start).Seconds())

	})
}

type statusRecorder struct{
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader