package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/transcandence/campusplusplus/api-gateway/internal/config"
	"github.com/transcandence/campusplusplus/api-gateway/internal/middleware"
	"github.com/transcandence/campusplusplus/api-gateway/internal/partnerkeys"
	"github.com/transcandence/campusplusplus/api-gateway/internal/proxy"
	"github.com/transcandence/campusplusplus/api-gateway/internal/ratelimit"
	"github.com/transcandence/campusplusplus/platform/go/auth"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	publicKey, err := auth.LoadPublicKey(cfg.JWTPublicKeyPath)
	if err != nil {
		log.Fatalf("failed to load public key: %v", err)
	}

	gatewayProxy, err := proxy.NewProxy(cfg.Routes)
	if err != nil {
		log.Fatalf("failed to create proxy: %v", err)
	}

	// The gateway validates partner keys against a local snapshot, so no
	// partner request reaches Identity. The poller is the only caller of the
	// keyset endpoint.
	appCtx, appCancel := context.WithCancel(context.Background())
	defer appCancel()

	keyset := partnerkeys.NewSnapshot()
	keysetPoller := partnerkeys.NewPoller(
		partnerkeys.NewClient(cfg.IdentityURL, cfg.InternalApiToken, cfg.PartnerKeysetTimeout),
		keyset,
		cfg.PartnerKeysetRefresh,
		slog.New(slog.NewJSONHandler(os.Stdout, nil)),
	)
	go keysetPoller.Run(appCtx)

	partnerDeps := middleware.PartnerDeps{
		Keys:         keyset,
		Limiter:      ratelimit.New(cfg.PartnerRateLimitPerMin, cfg.PartnerRateLimitPerMin, 0, nil),
		KeyMaxLen:    cfg.PartnerKeyMaxLen,
		MaxStaleness: cfg.PartnerKeysetMaxStaleness,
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

	// Stop the keyset poller before draining requests.
	appCancel()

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
