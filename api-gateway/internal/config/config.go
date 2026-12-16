package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
)

const (
	defaultPartnerRatePerMin  = 60
	defaultPartnerKeyMaxLen   = 128
	defaultKeysetRefresh      = 10 * time.Second
	defaultKeysetTimeout      = 2 * time.Second
	defaultKeysetMaxStaleness = 5 * time.Minute
)

type Config struct {
	Port                      string
	JWTPublicKeyPath          string
	Routes                    []RouteConfig
	Proutes                   []PublicRoute
	IdentityURL               string
	InternalApiToken          string
	DefaultCapacity           string
	DefaultRefillRate         string
	PartnerRateLimitPerMin    int
	PartnerKeyMaxLen          int
	PartnerKeysetRefresh      time.Duration
	PartnerKeysetTimeout      time.Duration
	PartnerKeysetMaxStaleness time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load("../../.env")
	return LoadFromEnv()
}

func LoadFromEnv() (*Config, error) {
	cfg := &Config{
		Port:              getEnv("PORT", ":8080"),
		IdentityURL:       os.Getenv("IDENTITY_URL"),
		JWTPublicKeyPath:  os.Getenv("JWT_PUBLIC_KEY_PATH"),
		DefaultCapacity:   os.Getenv("DEFAULT_CAPACITY"),
		DefaultRefillRate: os.Getenv("DEFAULT_REFILL_RATE"),
	}

	if !strings.HasPrefix(cfg.Port, ":") {
		cfg.Port = ":" + cfg.Port
	}
	if cfg.IdentityURL == "" {
		return nil, fmt.Errorf("missing required environment variable: IDENTITY_URL")
	}
	if cfg.JWTPublicKeyPath == "" {
		return nil, fmt.Errorf("JWT_PUBLIC_KEY_PATH is required")
	}
	if cfg.DefaultCapacity == "" {
		return nil, fmt.Errorf("DEFAULT_CAPACITY is required")
	}
	if cfg.DefaultRefillRate == "" {
		return nil, fmt.Errorf("DEFAULT_REFILL_RATE is required")
	}
	routesFile := getEnv("ROUTES_CONFIG_PATH", "/app/config/routes.yaml")
	routesConfig, err := LoadRoutes(routesFile)
	if err != nil {
		return nil, fmt.Errorf("loading routes config: %w", err)
	}
	cfg.Routes = routesConfig.Routes
	proutesFile := getEnv("PUBLIC_ROUTES_CONFIG_PATH", "/app/config/public_routes.yaml")
	proutesConfig, err := LoadPRoutes(proutesFile)
	if err != nil {
		return nil, fmt.Errorf("loading public routes config: %w", err)
	}
	cfg.Proutes = proutesConfig.PRoutes

	token, err := platformconfig.GetenvSecret("INTERNAL_API_TOKEN")
	if err != nil {
		return nil, fmt.Errorf("reading internal api token: %w", err)
	}
	if token == "" {
		return nil, fmt.Errorf("missing required internal api token: set INTERNAL_API_TOKEN_PATH (or INTERNAL_API_TOKEN)")
	}
	if len(token) < 32 {
		return nil, fmt.Errorf("internal api token must be at least 32 bytes (got %d)", len(token))
	}
	cfg.InternalApiToken = token

	cfg.PartnerRateLimitPerMin = platformconfig.GetenvInt("PARTNER_RATE_LIMIT_PER_MIN", defaultPartnerRatePerMin)
	cfg.PartnerKeyMaxLen = platformconfig.GetenvInt("PARTNER_KEY_MAX_LEN", defaultPartnerKeyMaxLen)
	if cfg.PartnerKeyMaxLen <= 0 {
		return nil, fmt.Errorf("PARTNER_KEY_MAX_LEN must be positive")
	}

	cfg.PartnerKeysetRefresh, err = platformconfig.GetenvDuration("PARTNER_KEYSET_REFRESH", defaultKeysetRefresh)
	if err != nil {
		return nil, fmt.Errorf("invalid PARTNER_KEYSET_REFRESH: %w", err)
	}
	if cfg.PartnerKeysetRefresh <= 0 {
		return nil, fmt.Errorf("PARTNER_KEYSET_REFRESH must be positive")
	}

	cfg.PartnerKeysetTimeout, err = platformconfig.GetenvDuration("PARTNER_KEYSET_TIMEOUT", defaultKeysetTimeout)
	if err != nil {
		return nil, fmt.Errorf("invalid PARTNER_KEYSET_TIMEOUT: %w", err)
	}

	cfg.PartnerKeysetMaxStaleness, err = platformconfig.GetenvDuration("PARTNER_KEYSET_MAX_STALENESS", defaultKeysetMaxStaleness)
	if err != nil {
		return nil, fmt.Errorf("invalid PARTNER_KEYSET_MAX_STALENESS: %w", err)
	}
	if cfg.PartnerKeysetMaxStaleness < cfg.PartnerKeysetRefresh {
		return nil, fmt.Errorf(
			"PARTNER_KEYSET_MAX_STALENESS (%s) must be at least PARTNER_KEYSET_REFRESH (%s)",
			cfg.PartnerKeysetMaxStaleness, cfg.PartnerKeysetRefresh,
		)
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
