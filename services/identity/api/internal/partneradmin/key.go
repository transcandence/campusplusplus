// Package partneradmin contains helpers used by the trusted partner
// provisioning command. It is not part of the public partner API.
package partneradmin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const apiKeyPrefix = "campus_partner_"

// GenerateAPIKey returns a high-entropy API key suitable for one-time
// issuance. Only its hash should be persisted.
func GenerateAPIKey() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return apiKeyPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// HashAPIKey returns the SHA-256 digest stored in partner_api_keys.key_hash.
func HashAPIKey(key string) []byte {
	hash := sha256.Sum256([]byte(key))
	return hash[:]
}
