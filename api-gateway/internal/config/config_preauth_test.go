package config

import "testing"

func TestLoadFromEnvPartnerPreAuthDefaults(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("PARTNER_PREAUTH_PER_MIN", "")
	t.Setenv("PARTNER_PREAUTH_BURST", "")
	t.Setenv("PARTNER_PREAUTH_MAX_KEYS", "")
	t.Setenv("PARTNER_INTROSPECT_MAX_INFLIGHT", "")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	if cfg.PartnerPreAuthPerMin != 60 {
		t.Errorf("PartnerPreAuthPerMin = %d, want 60", cfg.PartnerPreAuthPerMin)
	}
	if cfg.PartnerPreAuthBurst != 20 {
		t.Errorf("PartnerPreAuthBurst = %d, want 20", cfg.PartnerPreAuthBurst)
	}
	if cfg.PartnerPreAuthMaxKeys != 10_000 {
		t.Errorf("PartnerPreAuthMaxKeys = %d, want 10000", cfg.PartnerPreAuthMaxKeys)
	}
	if cfg.PartnerIntrospectMaxInflight != 32 {
		t.Errorf("PartnerIntrospectMaxInflight = %d, want 32", cfg.PartnerIntrospectMaxInflight)
	}
}

func TestLoadFromEnvPartnerPreAuthDisabled(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("PARTNER_PREAUTH_PER_MIN", "0")
	t.Setenv("PARTNER_PREAUTH_BURST", "0")
	t.Setenv("PARTNER_INTROSPECT_MAX_INFLIGHT", "0")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	if cfg.PartnerPreAuthPerMin != 0 {
		t.Errorf("PartnerPreAuthPerMin = %d, want 0", cfg.PartnerPreAuthPerMin)
	}
	if cfg.PartnerIntrospectMaxInflight != 0 {
		t.Errorf("PartnerIntrospectMaxInflight = %d, want 0", cfg.PartnerIntrospectMaxInflight)
	}
}

func TestLoadFromEnvInvalidPartnerPreAuthBurst(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("PARTNER_PREAUTH_PER_MIN", "60")
	t.Setenv("PARTNER_PREAUTH_BURST", "0")

	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("LoadFromEnv() error = nil, want invalid burst error")
	}
}
