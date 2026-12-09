package main

import (
	"github.com/gin-gonic/gin"
	platformhealth "github.com/transcandence/campusplusplus/platform/go/health"
)

// registerHealthRoutes adds process liveness and database readiness probes.
// The legacy /healthz endpoint remains an alias for /livez.
func registerHealthRoutes(router gin.IRoutes, db platformhealth.Pinger) {
	livez := gin.WrapF(platformhealth.LivenessHandler())
	router.GET("/livez", livez)
	router.GET("/healthz", livez)
	router.GET("/readyz", gin.WrapF(platformhealth.ReadinessHandler(db)))
}
