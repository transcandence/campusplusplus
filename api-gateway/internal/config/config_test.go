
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

	t.Setenv("JWT_PUBLIC_KEY_PATH", "public.pem")
	t.Setenv("INTERNAL_API_TOKEN", strings.Repeat("x", 64))
	t.Setenv("ROUTES_CONFIG_PATH", routesFile)
	t.Setenv("PUBLIC_ROUTES_CONFIG_PATH", publicRoutesFile)

	// Keep numeric configuration isolated from the developer's shell.
	for _, key := range []string{
		"PARTNER_CACHE_MAX_SIZE",
		"PARTNER_RATE_LIMIT_PER_MIN",
		"PARTNER_KEY_MAX_LEN",
		"PARTNER_PREAUTH_PER_MIN",
		"PARTNER_PREAUTH_BURST",
		"PARTNER_PREAUTH_MAX_KEYS",
		"PARTNER_INTROSPECT_MAX_INFLIGHT",
	} {
		t.Setenv(key, "")
	}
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

func TestLoadFromEnvIntegerDefaults(t *testing.T) {
	setBaseEnv(t)

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}

	if cfg.PartnerCacheMaxSize != defaultPartnerCacheMaxSize {
		t.Errorf("PartnerCacheMaxSize = %d, want %d", cfg.PartnerCacheMaxSize, defaultPartnerCacheMaxSize)
	}
	if cfg.PartnerRateLimitPerMin != defaultPartnerRatePerMin {
		t.Errorf("PartnerRateLimitPerMin = %d, want %d", cfg.PartnerRateLimitPerMin, defaultPartnerRatePerMin)
	}
	if cfg.PartnerKeyMaxLen != defaultPartnerKeyMaxLen {
		t.Errorf("PartnerKeyMaxLen = %d, want %d", cfg.PartnerKeyMaxLen, defaultPartnerKeyMaxLen)
	}
	if cfg.PartnerPreAuthPerMin != defaultPartnerPreAuthPerMin {
		t.Errorf("PartnerPreAuthPerMin = %d, want %d", cfg.PartnerPreAuthPerMin, defaultPartnerPreAuthPerMin)
	}
	if cfg.PartnerPreAuthBurst != defaultPartnerPreAuthBurst {
		t.Errorf("PartnerPreAuthBurst = %d, want %d", cfg.PartnerPreAuthBurst, defaultPartnerPreAuthBurst)
	}
	if cfg.PartnerPreAuthMaxKeys != defaultPartnerPreAuthMaxKeys {
		t.Errorf("PartnerPreAuthMaxKeys = %d, want %d", cfg.PartnerPreAuthMaxKeys, defaultPartnerPreAuthMaxKeys)
	}
	if cfg.PartnerIntrospectMaxInflight != defaultPartnerIntrospectMaxInflight {
		t.Errorf("PartnerIntrospectMaxInflight = %d, want %d", cfg.PartnerIntrospectMaxInflight, defaultPartnerIntrospectMaxInflight)
	}
}

func TestLoadFromEnvIntegerOverrides(t *testing.T) {
	setBaseEnv(t)

	values := map[string]string{
		"PARTNER_CACHE_MAX_SIZE":          "5000",
		"PARTNER_RATE_LIMIT_PER_MIN":      "90",
		"PARTNER_KEY_MAX_LEN":             "256",
		"PARTNER_PREAUTH_PER_MIN":         "120",
		"PARTNER_PREAUTH_BURST":           "30",
		"PARTNER_PREAUTH_MAX_KEYS":        "20000",
		"PARTNER_INTROSPECT_MAX_INFLIGHT": "64",
	}

	for key, value := range values {
		t.Setenv(key, value)
	}

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}

	if cfg.PartnerCacheMaxSize != 5000 {
		t.Errorf("PartnerCacheMaxSize = %d, want 5000", cfg.PartnerCacheMaxSize)
	}
	if cfg.PartnerRateLimitPerMin != 90 {
		t.Errorf("PartnerRateLimitPerMin = %d, want 90", cfg.PartnerRateLimitPerMin)
	}
	if cfg.PartnerKeyMaxLen != 256 {
		t.Errorf("PartnerKeyMaxLen = %d, want 256", cfg.PartnerKeyMaxLen)
	}
	if cfg.PartnerPreAuthPerMin != 120 {
		t.Errorf("PartnerPreAuthPerMin = %d, want 120", cfg.PartnerPreAuthPerMin)
	}
	if cfg.PartnerPreAuthBurst != 30 {
		t.Errorf("PartnerPreAuthBurst = %d, want 30", cfg.PartnerPreAuthBurst)
	}
	if cfg.PartnerPreAuthMaxKeys != 20000 {
		t.Errorf("PartnerPreAuthMaxKeys = %d, want 20000", cfg.PartnerPreAuthMaxKeys)
	}
	if cfg.PartnerIntrospectMaxInflight != 64 {
		t.Errorf("PartnerIntrospectMaxInflight = %d, want 64", cfg.PartnerIntrospectMaxInflight)
	}
}

func TestLoadFromEnvRejectsInvalidIntegerSettings(t *testing.T) {
	keys := []string{
		"PARTNER_CACHE_MAX_SIZE",
		"PARTNER_RATE_LIMIT_PER_MIN",
		"PARTNER_KEY_MAX_LEN",
		"PARTNER_PREAUTH_PER_MIN",
		"PARTNER_PREAUTH_BURST",
		"PARTNER_PREAUTH_MAX_KEYS",
		"PARTNER_INTROSPECT_MAX_INFLIGHT",
	}

	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv(key, "not-a-number")

			_, err := LoadFromEnv()
			if err == nil {
				t.Fatalf("LoadFromEnv() error = nil, want invalid %s error", key)
			}
			if !strings.Contains(err.Error(), key) {
				t.Errorf("LoadFromEnv() error = %v, want error mentioning %s", err, key)
			}
		})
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
