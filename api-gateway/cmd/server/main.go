package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/transcandence/campusplusplus/api-gateway/internal/clientip"
	"github.com/transcandence/campusplusplus/api-gateway/internal/config"
	"github.com/transcandence/campusplusplus/api-gateway/internal/middleware"
	"github.com/transcandence/campusplusplus/api-gateway/internal/partnercache"
	"github.com/transcandence/campusplusplus/api-gateway/internal/partnerintrospect"
	"github.com/transcandence/campusplusplus/api-gateway/internal/proxy"
	"github.com/transcandence/campusplusplus/api-gateway/internal/ratelimit"
	"github.com/transcandence/campusplusplus/platform/go/auth"
	"golang.org/x/sync/singleflight"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	if cfg.PartnerPreAuthPerMin <= 0 {
		log.Printf("WARNING: PARTNER_PREAUTH_PER_MIN <= 0; partner pre-auth IP budget is disabled")
	}
	if cfg.PartnerIntrospectMaxInflight <= 0 {
		log.Printf("WARNING: PARTNER_INTROSPECT_MAX_INFLIGHT <= 0; partner introspection bulkhead is disabled")
	}

	publicKey, err := auth.LoadPublicKey(cfg.JWTPublicKeyPath)
	if err != nil {
		log.Fatalf("failed to load public key: %v", err)
	}

	ipResolver, err := clientip.New(cfg.TrustedProxyCIDRs)
	if err != nil {
		log.Fatalf("failed to create client IP resolver: %v", err)
	}
	gatewayProxy, err := proxy.NewProxyWithResolver(cfg.Routes, ipResolver)
	if err != nil {
		log.Fatalf("failed to create proxy: %v", err)
	}
	var inflight chan struct{}
	if cfg.PartnerIntrospectMaxInflight > 0 {
		inflight = make(chan struct{}, cfg.PartnerIntrospectMaxInflight)
	}
	partnerDeps := middleware.PartnerDeps{
		Client:            partnerintrospect.New(cfg.IdentityURL, cfg.InternalApiToken, cfg.IntrospectionTimeout),
		Cache:             partnercache.New(cfg.PartnerCacheTTL, cfg.PartnerCacheMaxSize, nil),
		Limiter:           ratelimit.New(cfg.PartnerRateLimitPerMin, cfg.PartnerRateLimitPerMin, 0, nil),
		KeyMaxLen:         cfg.PartnerKeyMaxLen,
		Resolver:          ipResolver,
		PreAuth:           ratelimit.New(cfg.PartnerPreAuthPerMin, cfg.PartnerPreAuthBurst, cfg.PartnerPreAuthMaxKeys, nil),
		Flight:            &singleflight.Group{},
		Inflight:          inflight,
		IntrospectTimeout: cfg.IntrospectionTimeout,
	}
	rateLimiter := middleware.NewRateLimiter(100, 10)
	rateLimitedProxy := rateLimiter.Middleware(gatewayProxy, cfg.Proutes)
	protectedProxy := middleware.JwtAuth(publicKey, rateLimitedProxy, cfg.Proutes)
	partnerProxy := middleware.PartnerAuth(partnerDeps, protectedProxy)
	metricsProxy := middleware.Metrics(partnerProxy)
	mux := http.NewServeMux()
	registerHealthRoutes(mux)
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.Handle("/", metricsProxy)

	server := &http.Server{
		Addr:              cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)

	go func() {
		log.Printf("Starting API Gateway on port %s", cfg.Port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("failed to start server: %v", err)
		}
	}()

	<-stop
	log.Println("Shutting down API Gateway...")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Printf("failed to gracefully shutdown server: %v", err)

		if closeErr := server.Close(); closeErr != nil {
			log.Printf("Force close failed: %v", closeErr)
		}
	}

	log.Println("API Gateway stopped")
}
