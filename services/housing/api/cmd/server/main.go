// Package main provides functionality for server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "time/tzdata"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/platform/go/httpmw"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/client"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/config"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/handler"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/partner"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/repository"
	schedulerjob "github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler-job"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/service"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	if cfg.BookingWindowWarning != "" {
		log.Printf("WARNING: %s", cfg.BookingWindowWarning)
	}
	log.Printf("housing booking window %02d:%02d-%02d:%02d (%s), scheduler enabled=%t",
		cfg.BookingStartMinutes/60, cfg.BookingStartMinutes%60,
		cfg.BookingEndMinutes/60, cfg.BookingEndMinutes%60,
		cfg.Timezone, cfg.SchedulerEnabled)

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("parsing database url: %w", err)
	}
	poolCfg.MaxConns = int32(cfg.DBMaxConns)
	dbPool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer dbPool.Close()
	if err := dbPool.Ping(ctx); err != nil {
		return fmt.Errorf("pinging database: %w", err)
	}

	publicKey, err := auth.LoadPublicKey(cfg.JWTPublicKeyPath)
	if err != nil {
		return fmt.Errorf("loading public key: %w", err)
	}

	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return fmt.Errorf("loading timezone %q: %w", cfg.Timezone, err)
	}

	stayRepo := repository.NewStayRepository(dbPool)
	inventoryRepo := repository.NewInventoryRepository(dbPool)
	cleaningRepo := repository.NewCleaningRepository(dbPool)

	identityClient, err := client.NewIdentity(cfg.IdentityGRPCAddr, cfg.InternalToken, cfg.IdentityTimeout)
	if err != nil {
		return fmt.Errorf("identity client: %w", err)
	}
	defer func() { _ = identityClient.Close() }()

	stayService := service.NewStays(stayRepo, inventoryRepo, identityClient, loc)
	inventoryService := service.NewInventory(inventoryRepo)
	cleaningService := service.NewCleaningService(cleaningRepo, identityClient, loc,
		service.WithBookingWindow(cfg.BookingStartMinutes, cfg.BookingEndMinutes))

	schedulerJob := schedulerjob.New(cleaningRepo, identityClient, loc, cfg.BookingStartMinutes)
	schedulerDone := make(chan struct{})
	if cfg.SchedulerEnabled {
		go func() {
			defer close(schedulerDone)
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("schedulerjob panicked: %v — scheduler loop stopped, API continues (restart server to resume planning)", rec)
				}
			}()
			if err := schedulerJob.Run(ctx); err != nil {
				log.Printf("schedulerjob stopped: %v", err)
			}
		}()
	} else {
		close(schedulerDone)
		log.Printf("schedulerjob disabled (SCHEDULER_ENABLED not true)")
	}

	h := handler.NewHousingHandler(cleaningService, stayService, inventoryService)

	if cfg.Env == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(
		httpmw.RecoveryMiddleware(),
		gin.Logger(),
		handler.RequestIDMiddleware(),
		handler.CORSMiddleware(),
	)
	router.Use(handler.Metrics())
	registerHealthRoutes(router, dbPool)
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))
	handler.RegisterHandlersWithOptions(router, h, handler.GinServerOptions{
		Middlewares: []handler.MiddlewareFunc{
			handler.BearerAuthMiddleware(publicKey),
			handler.UserStatusMiddleware(identityClient),
		},
		ErrorHandler: handler.CustomErrorHandler,
	})
	router.NoRoute(httpmw.NoRouteHandler())
	router.NoMethod(httpmw.NoMethodHandler(router))

	// Public partner surface: the gateway authenticates the partner key and
	// injects X-Partner-* headers, so no bearer middleware here.
	partner.RegisterHandlersWithOptions(router, handler.NewPartnerShiftsHandler(cleaningService), partner.GinServerOptions{
		BaseURL:      "",
		Middlewares:  nil,
		ErrorHandler: handler.CustomErrorHandler,
	})

	// Dev-only scheduler trigger: runs the daily plan on demand (same code
	// path as the 07:00 loop) so Postman flows can complete a booking without
	// waiting for the cutoff. Registered only in ENV=dev; 404 everywhere else.
	// The handler verifies the bearer token and supervisor/manager role itself.
	if cfg.Env == "dev" {
		router.POST("/housing/dev/run-scheduler", handler.DevRunSchedulerHandler(schedulerJob, publicKey, identityClient, loc))
		log.Printf("dev scheduler endpoint enabled: POST /housing/dev/run-scheduler")
	}

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: router, ReadHeaderTimeout: 5 * time.Second}
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("housing-service listening on %s (env=%s)", cfg.HTTPAddr, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := srv.Shutdown(shutdownCtx)
		<-schedulerDone
		return err
	case err := <-serverErr:
		stop()
		<-schedulerDone
		return fmt.Errorf("server listen: %w", err)
	}
}
