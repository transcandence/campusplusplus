package main

import (
	"github.com/gin-gonic/gin"
	platformhealth "github.com/transcandence/campusplusplus/platform/go/health"
)

// registerHealthRoutes adds process liveness and database readiness probes.
// The legacy root /healthz endpoint remains an alias for /livez. The
// contract-defined /housing/healthz endpoint is registered separately by the
// generated housing handlers and is intentionally left unchanged.
func registerHealthRoutes(router gin.IRoutes, db platformhealth.Pinger) {
	livez := gin.WrapF(platformhealth.LivenessHandler())
	router.GET("/livez", livez)
	router.GET("/healthz", livez)
	router.GET("/readyz", gin.WrapF(platformhealth.ReadinessHandler(db)))
}
