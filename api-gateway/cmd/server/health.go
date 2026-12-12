package main

import "net/http"

// registerHealthRoutes installs gateway-local liveness endpoints outside the
// auth-wrapped proxy handler. /healthz remains an alias for /livez.
func registerHealthRoutes(mux *http.ServeMux) {
	livez := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.Handle("GET /livez", livez)
	mux.Handle("GET /healthz", livez)
}
