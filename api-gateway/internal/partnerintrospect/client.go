// Package partnerintrospect is the gateway's HTTP client for Identity's
// internal partner-key introspection endpoint. The gateway is the only caller;
// it sends the key hash, never the raw key.
package partnerintrospect

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// IntrospectionPath is appended to the Identity base URL.
const IntrospectionPath = "/identity/internal/partner-keys/introspect"

// ErrKeyNotFound means Identity rejected the key (unknown, revoked, or the
// company is suspended/inactive). The gateway maps it to a partner 401.
var ErrKeyNotFound = errors.New("partner key not found")

// ErrUnavailable means Identity could not answer (5xx, timeout, transport
// error, bad body). The gateway fails closed with a 503.
var ErrUnavailable = errors.New("partner key introspection unavailable")

// Key is the successful introspection result.
type Key struct {
	CompanyID int64
	CampusID  int64
	KeyID     int64
}

// Client calls Identity's introspection endpoint.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// New builds a client for baseURL. The token is sent as X-Internal-Api-Token.
func New(baseURL, token string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: timeout},
	}
}

// Introspect resolves a hex-encoded SHA-256 key hash.
func (c *Client) Introspect(ctx context.Context, keyHash string) (Key, error) {
	body, err := json.Marshal(map[string]string{"keyHash": keyHash})
	if err != nil {
		return Key{}, fmt.Errorf("%w: encoding request: %v", ErrUnavailable, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+IntrospectionPath, bytes.NewReader(body))
	if err != nil {
		return Key{}, fmt.Errorf("%w: building request: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Api-Token", c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return Key{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusOK:
		var payload struct {
			CampusID  int64 `json:"campusId"`
			CompanyID int64 `json:"companyId"`
			KeyID     int64 `json:"keyId"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&payload); err != nil {
			return Key{}, fmt.Errorf("%w: decoding response: %v", ErrUnavailable, err)
		}
		return Key{CompanyID: payload.CompanyID, CampusID: payload.CampusID, KeyID: payload.KeyID}, nil
	case resp.StatusCode == http.StatusNotFound:
		return Key{}, ErrKeyNotFound
	default:
		return Key{}, fmt.Errorf("%w: identity returned %d", ErrUnavailable, resp.StatusCode)
	}
}

// HashKey returns the lowercase hex SHA-256 of a raw partner API key.
func HashKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
