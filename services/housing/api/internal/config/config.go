// Package config loads and validates the housing service's runtime
// configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr         string
	Env              string
	DatabaseURL      string
	DBMaxConns       int
	JWTPublicKeyPath string
	LogLevel         string
	MigrationsDir    string
	IdentityGRPCAddr string
	InternalToken    string
	IdentityTimeout  time.Duration
}

func Load() (*Config, error) {
	if err := loadDotenv(); err != nil {
		return nil, err
	}

	c := &Config{
		HTTPAddr:         getenv("HTTP_ADDR", ":8080"),
		IdentityGRPCAddr: getenv("IDENTITY_GRPC_ADDR", ":9090"),
		Env:              getenv("ENV", "dev"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		DBMaxConns:       getenvInt("DB_MAX_CONNS", 10),
		JWTPublicKeyPath: getenv("JWT_PUBLIC_KEY_PATH", "public.pem"),
		LogLevel:         getenv("LOG_LEVEL", "info"),
		MigrationsDir:    getenv("MIGRATIONS_DIR", "migrations"),
	}

	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	var err error
	if c.IdentityTimeout, err = getenvDuration("IDENTITY_GRPC_TIMEOUT", 200*time.Millisecond); err != nil {
		return nil, fmt.Errorf("IDENTITY_GRPC_TIMEOUT: %w", err)
	}
	if c.InternalToken, err = getenvSecret("INTERNAL_TOKEN"); err != nil {
		return nil, err
	}
	return c, nil
}

func loadDotenv() error {
	err := godotenv.Load(".env")
	if err == nil || os.IsNotExist(err) {
		return nil
	}
	return fmt.Errorf("loading .env: %w", err)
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

func getenvSecret(key string) (string, error) {
	if v := os.Getenv(key); v != "" {
		return strings.TrimSpace(v), nil
	}
	path := os.Getenv(key + "_PATH")
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading %s_PATH: %w", key, err)
	}
	return strings.TrimSpace(string(data)), nil
}
