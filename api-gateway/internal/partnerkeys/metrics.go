package partnerkeys

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// The keyset metrics live here, next to the poller, rather than in the
// middleware package: middleware imports partnerkeys, so the dependency cannot
// point the other way.
var (
	keysetEntries = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "partner_keyset_entries",
			Help:      "Number of partner API keys in the current snapshot.",
		},
	)

	keysetAgeSeconds = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "partner_keyset_age_seconds",
			Help:      "Age of the partner key snapshot, i.e. how long ago Identity last confirmed it.",
		},
	)

	keysetRefreshTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "campus",
			Subsystem: "gateway",
			Name:      "partner_keyset_refresh_total",
			Help:      "Partner key snapshot refreshes by result.",
		},
		[]string{"result"},
	)
)
