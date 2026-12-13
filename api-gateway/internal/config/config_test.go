package config

import (
	"strings"
	"testing"
	"time"
)

func setBaseEnv(t *testing.T) {
	t.Helper()

	routesFile := writeRoutesFile(t, `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://identity:8080
    strip_prefix: /api/v1
`)
	publicRoutesFile := writeRoutesFile(t, `
publicroute:
  - id: healthz
    method: GET
    path: /healthz
`)

	t.Setenv("IDENTITY_URL", "http://identity:8080")
	t.Setenv("HOUSING_URL", "http://housing:8080")
	t.Setenv("JWT_PUBLIC_KEY_PATH", "public.pem")
	t.Setenv("INTERNAL_API_TOKEN", strings.Repeat("x", 64))
	t.Setenv("ROUTES_CONFIG_PATH", routesFile)
	t.Setenv("PUBLIC_ROUTES_CONFIG_PATH", publicRoutesFile)
}

func TestLoadFromEnvDefaultPartnerCacheTTL(t *testing.T) {
	setBaseEnv(t)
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
	setBaseEnv(t)
	t.Setenv("PARTNER_CACHE_TTL", "30s")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	if cfg.PartnerCacheTTL != 30*time.Second {
		t.Fatalf("PartnerCacheTTL = %s, want 30s", cfg.PartnerCacheTTL)
	}
}

func TestLoadFromEnvTrustedProxyCIDRs(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("TRUSTED_PROXY_CIDRS", "172.30.250.2/32, 10.0.0.0/8")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	if len(cfg.TrustedProxyCIDRs) != 2 {
		t.Fatalf("TrustedProxyCIDRs = %v, want 2 entries", cfg.TrustedProxyCIDRs)
	}
}

func TestLoadFromEnvInvalidTrustedProxyCIDR(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("TRUSTED_PROXY_CIDRS", "not-a-cidr")

	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("LoadFromEnv() error = nil, want invalid CIDR error")
	} else if !strings.Contains(err.Error(), "TRUSTED_PROXY_CIDRS") {
		t.Fatalf("LoadFromEnv() error = %v, want TRUSTED_PROXY_CIDRS context", err)
	}
}
