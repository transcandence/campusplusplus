package config

import "testing"

func TestLoadFromEnvDefaultPartnerKeyMaxLen(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("PARTNER_KEY_MAX_LEN", "")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	if cfg.PartnerKeyMaxLen != 128 {
		t.Fatalf("PartnerKeyMaxLen = %d, want 128", cfg.PartnerKeyMaxLen)
	}
}

func TestLoadFromEnvInvalidPartnerKeyMaxLen(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("PARTNER_KEY_MAX_LEN", "0")

	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("LoadFromEnv() error = nil, want invalid key max length error")
	}
}
