package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadFromEnvDefaultPartnerCacheTTL(t *testing.T) {
	routesFile := writeRoutesFile(t, `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://identity:8080
    strip_prefix: /api/v1
`)

	t.Setenv("IDENTITY_URL", "http://identity:8080")
	t.Setenv("HOUSING_URL", "http://housing:8080")
	t.Setenv("JWT_PUBLIC_KEY_PATH", "public.pem")
	t.Setenv("INTERNAL_API_TOKEN", strings.Repeat("x", 64))
	t.Setenv("ROUTES_CONFIG_PATH", routesFile)
	t.Setenv("PARTNER_CACHE_TTL", "")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	if cfg.PartnerCacheTTL != 10*time.Second {
		t.Fatalf("PartnerCacheTTL = %s, want 10s", cfg.PartnerCacheTTL)
	}
}

func TestLoadFromEnvPartnerCacheTTLOverride(t *testing.T) {
	routesFile := writeRoutesFile(t, `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://identity:8080
    strip_prefix: /api/v1
`)

	t.Setenv("IDENTITY_URL", "http://identity:8080")
	t.Setenv("HOUSING_URL", "http://housing:8080")
	t.Setenv("JWT_PUBLIC_KEY_PATH", "public.pem")
	t.Setenv("INTERNAL_API_TOKEN", strings.Repeat("x", 64))
	t.Setenv("ROUTES_CONFIG_PATH", routesFile)
	t.Setenv("PARTNER_CACHE_TTL", "30s")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	if cfg.PartnerCacheTTL != 30*time.Second {
		t.Fatalf("PartnerCacheTTL = %s, want 30s", cfg.PartnerCacheTTL)
	}
}
