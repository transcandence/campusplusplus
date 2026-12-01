// Package config loads and validates the housing service's runtime
// configuration from the environment.
package config

import (
	"fmt"
	"os"
	"time"

	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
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
	if err := platformconfig.LoadDotenv(); err != nil {
		return nil, err
	}

	c := &Config{
		HTTPAddr:         platformconfig.Getenv("HTTP_ADDR", ":8080"),
		IdentityGRPCAddr: platformconfig.Getenv("IDENTITY_GRPC_ADDR", ":9090"),
		Env:              platformconfig.Getenv("ENV", "dev"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		DBMaxConns:       platformconfig.GetenvInt("DB_MAX_CONNS", 10),
		JWTPublicKeyPath: platformconfig.Getenv("JWT_PUBLIC_KEY_PATH", "public.pem"),
		LogLevel:         platformconfig.Getenv("LOG_LEVEL", "info"),
		MigrationsDir:    platformconfig.Getenv("MIGRATIONS_DIR", "migrations"),
	}

	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	var err error
	if c.IdentityTimeout, err = platformconfig.GetenvDuration("IDENTITY_GRPC_TIMEOUT", 200*time.Millisecond); err != nil {
		return nil, fmt.Errorf("IDENTITY_GRPC_TIMEOUT: %w", err)
	}
	if c.InternalToken, err = platformconfig.GetenvSecret("INTERNAL_TOKEN"); err != nil {
		return nil, err
	}
	return c, nil
}
