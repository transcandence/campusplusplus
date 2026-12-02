// Package config loads and validates the identity service's runtime
// configuration from the environment.
//
// It is the single place .env is loaded: cmd/server, cmd/migrate, and tests
// all go through Load(), so the behavior is identical in every entry point.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
)

const minInternalApiTokenBytes = 32

type Config struct {
	HTTPAddr               string
	Env                    string
	DatabaseURL            string
	DBMaxConns             int
	JWTPrivateKeyPath      string
	JWTPublicKeyPath       string
	JWTAccessTTL           time.Duration
	JWTRefreshTTL          time.Duration
	CookieSecure           bool
	JWTIssuer              string
	JWTAudience            string
	InternalApiToken       string
	RateLimitLoginPerMin   int
	MaxActiveSessions      int
	GRPCAddr               string
	InternalToken          string
	SessionRetention       time.Duration
	SessionCleanupInterval time.Duration
	LogLevel               string
}

func getenvBool(key string, fallback bool) bool {
	value := platformconfig.Getenv(key, "")

	if value == "" {
		return fallback
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}

	return parsed
}

func Load() (*Config, error) {
	if err := platformconfig.LoadDotenv(); err != nil {
		return nil, err
	}

	c := &Config{
		HTTPAddr:          platformconfig.Getenv("HTTP_ADDR", ":8080"),
		Env:               platformconfig.Getenv("ENV", "dev"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		DBMaxConns:        platformconfig.GetenvInt("DB_MAX_CONNS", 10),
		JWTPrivateKeyPath: platformconfig.Getenv("JWT_PRIVATE_KEY_PATH", "private.pem"),
		JWTPublicKeyPath:  platformconfig.Getenv("JWT_PUBLIC_KEY_PATH", "public.pem"),
		JWTIssuer:         platformconfig.Getenv("JWT_ISSUER", "campus-identity"),
		GRPCAddr:          platformconfig.Getenv("GRPC_ADDR", ":9090"),
		JWTAudience:       platformconfig.Getenv("JWT_AUDIENCE", "campus-api"),
		LogLevel:          platformconfig.Getenv("LOG_LEVEL", "info"),
		CookieSecure:      getenvBool("COOKIE_SECURE", true),
	}

	var err error
	if c.JWTAccessTTL, err = platformconfig.GetenvDuration("JWT_ACCESS_TTL", 10*time.Minute); err != nil {
		return nil, fmt.Errorf("JWT_ACCESS_TTL: %w", err)
	}
	if c.JWTRefreshTTL, err = platformconfig.GetenvDuration("JWT_REFRESH_TTL", 30*24*time.Hour); err != nil {
		return nil, fmt.Errorf("JWT_REFRESH_TTL: %w", err)
	}
	c.RateLimitLoginPerMin = platformconfig.GetenvInt("RATE_LIMIT_LOGIN_PER_MIN", 10)
	c.MaxActiveSessions = platformconfig.GetenvInt("MAX_ACTIVE_SESSIONS", 10)
	if c.SessionRetention, err = platformconfig.GetenvDuration("SESSION_RETENTION", 30*24*time.Hour); err != nil {
		return nil, fmt.Errorf("SESSION_RETENTION: %w", err)
	}
	if c.SessionCleanupInterval, err = platformconfig.GetenvDuration("SESSION_CLEANUP_INTERVAL", time.Hour); err != nil {
		return nil, fmt.Errorf("SESSION_CLEANUP_INTERVAL: %w", err)
	}

	if c.InternalApiToken, err = platformconfig.GetenvSecret("INTERNAL_API_TOKEN"); err != nil {
		return nil, err
	}

	// Required fields.
	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if c.InternalApiToken == "" {
		return nil, fmt.Errorf("INTERNAL_API_TOKEN_PATH (or INTERNAL_API_TOKEN) is required")
	}
	if len(c.InternalApiToken) < minInternalApiTokenBytes {
		return nil, fmt.Errorf("internal API token must be at least %d bytes (got %d)", minInternalApiTokenBytes, len(c.InternalApiToken))
	}
	if c.MaxActiveSessions < 1 {
		return nil, fmt.Errorf("MAX_ACTIVE_SESSIONS must be at least 1")
	}
	if c.SessionRetention <= 0 {
		return nil, fmt.Errorf("SESSION_RETENTION must be positive")
	}
	if c.SessionCleanupInterval <= 0 {
		return nil, fmt.Errorf("SESSION_CLEANUP_INTERVAL must be positive")
	}
	if c.InternalToken, err = platformconfig.GetenvSecret("INTERNAL_TOKEN"); err != nil {
		return nil, err
	}
	return c, nil
}
