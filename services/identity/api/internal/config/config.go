// Package config loads and validates the identity service's runtime
// configuration from the environment.
//
// It is the single place .env is loaded: cmd/server, cmd/migrate, and tests
// all go through Load(), so the behavior is identical in every entry point.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"strings"

	"github.com/joho/godotenv"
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
	JWTIssuer              string
	JWTAudience            string
	InternalApiTokenAPIPath string
	InternalApiToken        string
	RateLimitLoginPerMin   int
	MaxActiveSessions      int
	SessionRetention       time.Duration
	SessionCleanupInterval time.Duration
	LogLevel               string
}

func Load() (*Config, error) {
	if err := loadDotenv(); err != nil {
		return nil, err
	}

	c := &Config{
		HTTPAddr:          getenv("HTTP_ADDR", ":8080"),
		Env:               getenv("ENV", "dev"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		DBMaxConns:        getenvInt("DB_MAX_CONNS", 10),
		JWTPrivateKeyPath: getenv("JWT_PRIVATE_KEY_PATH", "private.pem"),
		JWTPublicKeyPath:  getenv("JWT_PUBLIC_KEY_PATH", "public.pem"),
		JWTIssuer:         getenv("JWT_ISSUER", "campus-identity"),
		JWTAudience:       getenv("JWT_AUDIENCE", "campus-api"),
		InternalApiTokenAPIPath: getenv("INTERNAL_API_TOKEN_PATH", "internal_api_token"),
		LogLevel:          getenv("LOG_LEVEL", "info"),
	}

	var err error
	if c.JWTAccessTTL, err = getenvDuration("JWT_ACCESS_TTL", 10*time.Minute); err != nil {
		return nil, fmt.Errorf("JWT_ACCESS_TTL: %w", err)
	}
	if c.JWTRefreshTTL, err = getenvDuration("JWT_REFRESH_TTL", 30*24*time.Hour); err != nil {
		return nil, fmt.Errorf("JWT_REFRESH_TTL: %w", err)
	}
	c.RateLimitLoginPerMin = getenvInt("RATE_LIMIT_LOGIN_PER_MIN", 10)
	c.MaxActiveSessions = getenvInt("MAX_ACTIVE_SESSIONS", 10)
	if c.SessionRetention, err = getenvDuration("SESSION_RETENTION", 30*24*time.Hour); err != nil {
		return nil, fmt.Errorf("SESSION_RETENTION: %w", err)
	}
	if c.SessionCleanupInterval, err = getenvDuration("SESSION_CLEANUP_INTERVAL", time.Hour); err != nil {
		return nil, fmt.Errorf("SESSION_CLEANUP_INTERVAL: %w", err)
	}

	token, err := loadSecretValue(c.InternalApiTokenAPIPath, "INTERNAL_API_TOKEN")
	if err != nil {
		return nil, err
	}
	c.InternalApiToken = token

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

	return c, nil
}

func loadSecretValue(path, fallbackEnv string) (string, error) {
	if path != "" {
		data, err := os.ReadFile(path)
		if err == nil {
			return strings.TrimRight(string(data), "\r\n"), nil
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("reading secret from %s: %w", path, err)
		}
	}
	if fallbackEnv != "" {
		if v := strings.TrimRight(os.Getenv(fallbackEnv), "\r\n"); v != "" {
			return v, nil
		}
	}
	return "", nil
}

func loadDotenv() error {
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}

	for {
		candidate := filepath.Join(dir, ".env")
		err := godotenv.Load(candidate)
		if err == nil {
			return nil
		}
		if !os.IsNotExist(err) {
			return fmt.Errorf("loading %s: %w", candidate, err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getenvDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q: %w", v, err)
	}
	return d, nil
}
