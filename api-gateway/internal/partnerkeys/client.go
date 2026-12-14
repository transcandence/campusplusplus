package partnerkeys

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// keysetPath is Identity's internal snapshot endpoint.
const keysetPath = "/identity/internal/partner-keys/keyset"

// maxKeysetBody bounds how much of the response is decoded, so a misbehaving
// upstream cannot exhaust gateway memory.
const maxKeysetBody = 1 << 20

// ErrNotModified means the ETag sent with the request still matches Identity's
// snapshot, so the caller's copy is already current.
var ErrNotModified = errors.New("partner key set not modified")

// Entry is one key in a keyset response.
type Entry struct {
	KeyHash   string `json:"keyHash"`
	KeyID     int64  `json:"keyId"`
	CompanyID int64  `json:"companyId"`
	CampusID  int64  `json:"campusId"`
}

// Set is one successful keyset response.
type Set struct {
	Entries     []Entry
	ETag        string
	GeneratedAt time.Time
}

// Client calls Identity's internal keyset endpoint. The gateway is the only
// caller; it sends the shared internal API token.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewClient builds a client for baseURL. A non-positive timeout falls back to
// two seconds.
func NewClient(baseURL, token string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: timeout},
	}
}

// Fetch reads the current key set. When etag is still current it returns
// ErrNotModified and no entries.
func (c *Client) Fetch(ctx context.Context, etag string) (Set, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+keysetPath, nil)
	if err != nil {
		return Set{}, fmt.Errorf("building keyset request: %w", err)
	}
	req.Header.Set("X-Internal-Api-Token", c.token)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return Set{}, fmt.Errorf("fetching partner key set: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotModified:
		return Set{}, ErrNotModified
	case http.StatusOK:
	default:
		return Set{}, fmt.Errorf("fetching partner key set: identity returned %d", resp.StatusCode)
	}

	var payload struct {
		GeneratedAt time.Time `json:"generatedAt"`
		Entries     []Entry   `json:"entries"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxKeysetBody)).Decode(&payload); err != nil {
		return Set{}, fmt.Errorf("decoding partner key set: %w", err)
	}
	// `null` entries means the payload is not the shape we expect. Rejecting it
	// keeps a partial or broken response from wiping the snapshot.
	if payload.Entries == nil {
		return Set{}, errors.New("decoding partner key set: entries is null")
	}
	for _, entry := range payload.Entries {
		if !validHash(entry.KeyHash) {
			return Set{}, fmt.Errorf("decoding partner key set: invalid key hash %q", entry.KeyHash)
		}
	}

	return Set{
		Entries:     payload.Entries,
		ETag:        resp.Header.Get("ETag"),
		GeneratedAt: payload.GeneratedAt,
	}, nil
}

// validHash reports whether h is a lowercase hex SHA-256 digest, the only shape
// Snapshot.Lookup will ever be asked about.
func validHash(h string) bool {
	if len(h) != 64 || strings.ToLower(h) != h {
		return false
	}
	_, err := hex.DecodeString(h)
	return err == nil
}
