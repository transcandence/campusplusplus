package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/transcandence/campusplusplus/api-gateway/internal/clientip"
	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
)

const (
	defaultPartnerCacheTTL      = 10 * time.Second
	defaultPartnerCacheMaxSize  = 10_000
	defaultPartnerRatePerMin    = 60
	defaultIntrospectionTimeout = 2 * time.Second
	defaultPartnerKeyMaxLen     = 128

	defaultPartnerPreAuthPerMin         = 60
	defaultPartnerPreAuthBurst          = 20
	defaultPartnerPreAuthMaxKeys        = 10_000
	defaultPartnerIntrospectMaxInflight = 32
)

type Config struct {
	Port             string
	JWTPublicKeyPath string
	Routes           []RouteConfig
	Proutes          []PublicRoute
	IdentityURL      string
	HousingURL       string
	InternalApiToken string

	// TrustedProxyCIDRs lists upstream proxies allowed to set
	// X-Forwarded-For. Empty means no proxy is trusted.
	TrustedProxyCIDRs []string

	// Partner surface tuning.
	PartnerCacheTTL              time.Duration
	PartnerCacheMaxSize          int
	PartnerRateLimitPerMin       int
	PartnerKeyMaxLen             int
	PartnerPreAuthPerMin         int
	PartnerPreAuthBurst          int
	PartnerPreAuthMaxKeys        int
	PartnerIntrospectMaxInflight int
	IntrospectionTimeout         time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load("../../.env")
	return LoadFromEnv()
}

func LoadFromEnv() (*Config, error) {
	cfg := &Config{
		Port:             getEnv("PORT", ":8080"),
		IdentityURL:      os.Getenv("IDENTITY_URL"),
		HousingURL:       os.Getenv("HOUSING_URL"),
		JWTPublicKeyPath: os.Getenv("JWT_PUBLIC_KEY_PATH"),
	}

	if !strings.HasPrefix(cfg.Port, ":") {
		cfg.Port = ":" + cfg.Port
	}
	if cfg.IdentityURL == "" {
		return nil, fmt.Errorf("missing required environment variable: IDENTITY_URL")
	}
	if cfg.HousingURL == "" {
		return nil, fmt.Errorf("missing required environment variable: HOUSING_URL")
	}
	if cfg.JWTPublicKeyPath == "" {
		return nil, fmt.Errorf("JWT_PUBLIC_KEY_PATH is required")
	}

	routesFile := getEnv("ROUTES_CONFIG_PATH", "/config/routes.yaml")
	routesConfig, err := LoadRoutes(routesFile)
	if err != nil {
		return nil, fmt.Errorf("loading routes config: %w", err)
	}
	cfg.Routes = routesConfig.Routes
	proutesFile := getEnv("PUBLIC_ROUTES_CONFIG_PATH", "/config/public_routes.yaml")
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

	cfg.TrustedProxyCIDRs = splitCSV(os.Getenv("TRUSTED_PROXY_CIDRS"))
	if _, err := clientip.New(cfg.TrustedProxyCIDRs); err != nil {
		return nil, fmt.Errorf("invalid TRUSTED_PROXY_CIDRS: %w", err)
	}

	cfg.PartnerCacheTTL, err = platformconfig.GetenvDuration("PARTNER_CACHE_TTL", defaultPartnerCacheTTL)
	if err != nil {
		return nil, fmt.Errorf("invalid PARTNER_CACHE_TTL: %w", err)
	}
	cfg.PartnerCacheMaxSize = platformconfig.GetenvInt("PARTNER_CACHE_MAX_SIZE", defaultPartnerCacheMaxSize)
	cfg.PartnerRateLimitPerMin = platformconfig.GetenvInt("PARTNER_RATE_LIMIT_PER_MIN", defaultPartnerRatePerMin)
	cfg.PartnerKeyMaxLen = platformconfig.GetenvInt("PARTNER_KEY_MAX_LEN", defaultPartnerKeyMaxLen)
	if cfg.PartnerKeyMaxLen <= 0 {
		return nil, fmt.Errorf("PARTNER_KEY_MAX_LEN must be positive")
	}
	cfg.PartnerPreAuthPerMin = platformconfig.GetenvInt("PARTNER_PREAUTH_PER_MIN", defaultPartnerPreAuthPerMin)
	cfg.PartnerPreAuthBurst = platformconfig.GetenvInt("PARTNER_PREAUTH_BURST", defaultPartnerPreAuthBurst)
	cfg.PartnerPreAuthMaxKeys = platformconfig.GetenvInt("PARTNER_PREAUTH_MAX_KEYS", defaultPartnerPreAuthMaxKeys)
	cfg.PartnerIntrospectMaxInflight = platformconfig.GetenvInt("PARTNER_INTROSPECT_MAX_INFLIGHT", defaultPartnerIntrospectMaxInflight)
	if cfg.PartnerPreAuthPerMin > 0 && cfg.PartnerPreAuthBurst < 1 {
		return nil, fmt.Errorf("PARTNER_PREAUTH_BURST must be at least 1 when the pre-auth budget is enabled")
	}
	cfg.IntrospectionTimeout, err = platformconfig.GetenvDuration("PARTNER_INTROSPECTION_TIMEOUT", defaultIntrospectionTimeout)
	if err != nil {
		return nil, fmt.Errorf("invalid PARTNER_INTROSPECTION_TIMEOUT: %w", err)
	}

	return cfg, nil
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
