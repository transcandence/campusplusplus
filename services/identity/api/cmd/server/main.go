// Package main provides functionality for server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/transcandence/campusplusplus/platform/go/auth"
	identityv1 "github.com/transcandence/campusplusplus/platform/go/gen/identity/v1"
	"github.com/transcandence/campusplusplus/platform/go/grpcx"
	"github.com/transcandence/campusplusplus/platform/go/httpmw"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/config"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/grpcserver"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/handler"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/mailer"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/partner"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/repository"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/service"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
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

	cfg, err := config.LoadServer()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("parsing database url: %w", err)
	}
	poolConfig.MaxConns = int32(cfg.DBMaxConns)
	dbPool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer dbPool.Close()
	if err := dbPool.Ping(ctx); err != nil {
		return fmt.Errorf("pinging database: %w", err)
	}

	privKeyPath := cfg.JWTPrivateKeyPath
	pubKeyPath := cfg.JWTPublicKeyPath
	if _, err := os.Stat(privKeyPath); os.IsNotExist(err) {
		if cfg.Env == "prod" {
			return fmt.Errorf("private key not found at %s in production: provision keys before starting", privKeyPath)
		}
		fmt.Fprintf(os.Stderr, "WARNING: RSA keys not found at %s. Generating local development keys...\n", privKeyPath)
		if err := auth.GenerateKeys(); err != nil {
			return fmt.Errorf("generating dev rsa keys: %w", err)
		}
	}
	privateKey, err := auth.LoadPrivateKey(privKeyPath)
	if err != nil {
		return fmt.Errorf("loading private key from %s: %w", privKeyPath, err)
	}
	publicKey, err := auth.LoadPublicKey(pubKeyPath)
	if err != nil {
		return fmt.Errorf("loading public key from %s: %w", pubKeyPath, err)
	}

	userRepo := repository.NewUserRepository(dbPool)
	sessionRepo := repository.NewSessionRepository(dbPool)
	partnerOperatorRepo := repository.NewPartnerOperatorRepository(dbPool)
	partnerKeyRepo := repository.NewPartnerKeyRepository(dbPool)
	emailVerificationRepo := repository.NewEmailVerificationRepository(dbPool)

	mailSender := mailer.NewSMTPSender(mailer.SMTPConfig{
		Host:        cfg.SMTPHost,
		Port:        cfg.SMTPPort,
		Username:    cfg.SMTPUsername,
		Password:    cfg.SMTPPassword,
		From:        cfg.SMTPFrom,
		DisableTLS:  !cfg.SMTPUseTLS,
		SendTimeout: 10 * time.Second,
	})

	partnerService := service.NewPartnerService(partnerOperatorRepo)
	emailDispatcher := service.NewEmailDispatcher(mailSender, 10*time.Second)
	authService := service.NewAuthService(
		userRepo,
		sessionRepo,
		emailVerificationRepo,
		privateKey,
		cfg.JWTAccessTTL,
		cfg.JWTRefreshTTL,
		cfg.MaxActiveSessions,
		emailDispatcher,
		cfg.EmailVerificationTTL,
		cfg.EmailVerificationResendCooldown,
		cfg.EmailVerificationDailyCap,
		cfg.AppVerifyEmailURL,
	)

	cleanupCtx, cleanupCancel := context.WithCancel(context.Background())
	defer cleanupCancel()
	go service.RunEmailVerificationCleanup(cleanupCtx, authService, cfg.EmailVerificationCleanupInterval)
	go service.RunSessionCleanup(cleanupCtx, sessionRepo, cfg.SessionRetention, cfg.SessionCleanupInterval)

	partnerHandler := handler.NewPartnerHandler(partnerService)
	authHandler := handler.NewAuthHandler(
		authService,
		partnerKeyRepo,
		publicKey,
		cfg.CookieSecure,
		cfg.JWTRefreshTTL,
	)
	registerLimiter := handler.NewIPRateLimiter(cfg.RateLimitRegisterPerMin, time.Minute)
	verifyLimiter := handler.NewIPRateLimiter(cfg.RateLimitVerifyPerMin, time.Minute)
	resendLimiter := handler.NewIPRateLimiter(cfg.RateLimitResendPerMin, time.Minute)
	loginLimiter := handler.NewIPRateLimiter(cfg.RateLimitLoginPerMin, time.Minute)
	refreshLimiter := handler.NewIPRateLimiter(cfg.RateLimitRefreshPerMin, time.Minute)

	if cfg.Env == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.New()
	if err := router.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return fmt.Errorf("setting trusted proxies: %w", err)
	}
	router.HandleMethodNotAllowed = true
	router.Use(httpmw.RecoveryMiddleware())
	router.Use(gin.Logger())
	router.Use(handler.RequestIDMiddleware())
	router.Use(handler.CORSMiddleware(cfg.CORSAllowedOrigins...))
	router.Use(httpmw.MaxBodyMiddleware(1048576))
	router.Use(handler.Metrics())
	router.Use(handler.NewAuthRateLimitMiddleware(handler.AuthLimiters{
		Login:    loginLimiter,
		Refresh:  refreshLimiter,
		Register: registerLimiter,
		Verify:   verifyLimiter,
		Resend:   resendLimiter,
	}))

	registerHealthRoutes(router, dbPool)
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))

	handler.RegisterHandlersWithOptions(router, authHandler, handler.GinServerOptions{
		BaseURL: "",
		Middlewares: []handler.MiddlewareFunc{
			handler.BearerAuthMiddleware(publicKey),
			handler.UserStatusMiddleware(authService),
			handler.InternalApiTokenMiddleware(cfg.InternalAPIToken),
		},
		ErrorHandler: handler.CustomErrorHandler,
	})

	partner.RegisterHandlersWithOptions(router, partnerHandler, partner.GinServerOptions{
		BaseURL:      "",
		Middlewares:  nil,
		ErrorHandler: handler.CustomErrorHandler,
	})

	router.NoRoute(httpmw.NoRouteHandler())
	router.NoMethod(httpmw.NoMethodHandler(router))

	httpLis, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", cfg.HTTPAddr, err)
	}
	grpcLis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		_ = httpLis.Close()
		return fmt.Errorf("listening on %s: %w", cfg.GRPCAddr, err)
	}

	srv := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	grpcSrv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			grpcx.ServerRecover(logger),
			grpcx.ServerRequestID(),
			grpcx.ServerAuth(cfg.InternalToken),
		),
		// TODO: grpc.ChainStreamInterceptor(...) before adding any streaming RPC
	)
	identityv1.RegisterInternalIdentityServiceServer(grpcSrv, grpcserver.New(userRepo, logger))

	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		logger.Info("http listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		if err := srv.Serve(httpLis); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http serve: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		logger.Info("grpc listening", "addr", cfg.GRPCAddr)
		if err := grpcSrv.Serve(grpcLis); err != nil {
			return fmt.Errorf("grpc serve: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		<-gctx.Done()
		logger.Info("shutting down identity-service")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := srv.Shutdown(shutdownCtx); err != nil {
				_ = srv.Close()
			}
		}()
		go func() {
			defer wg.Done()
			done := make(chan struct{})
			go func() { grpcSrv.GracefulStop(); close(done) }()
			select {
			case <-done:
			case <-shutdownCtx.Done():
				grpcSrv.Stop()
			}
		}()
		wg.Wait()
		emailDispatcher.Wait()
		cleanupCancel()
		return nil
	})
	if err := g.Wait(); err != nil {
		return err
	}
	logger.Info("identity-service stopped")
	return nil
}
