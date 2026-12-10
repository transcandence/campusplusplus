package partneradmin

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"
)

func TestGenerateAPIKey(t *testing.T) {
	first, err := GenerateAPIKey()
	if err != nil {
		t.Fatalf("GenerateAPIKey() error = %v", err)
	}
	second, err := GenerateAPIKey()
	if err != nil {
		t.Fatalf("GenerateAPIKey() error = %v", err)
	}
	if !strings.HasPrefix(first, apiKeyPrefix) {
		t.Fatalf("key %q does not have prefix %q", first, apiKeyPrefix)
	}
	if first == second {
		t.Fatal("GenerateAPIKey() returned the same key twice")
	}
}

func TestHashAPIKey(t *testing.T) {
	key := "campus_partner_test"
	want := sha256.Sum256([]byte(key))
	if got := HashAPIKey(key); !bytes.Equal(got, want[:]) {
		t.Fatalf("HashAPIKey() = %x, want %x", got, want)
	}
}
