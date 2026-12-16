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

const keysetPath = "/identity/internal/partner-keys/keyset"

const maxKeysetBody = 1 << 20

var ErrNotModified = errors.New("partner key set not modified")

type Entry struct {
	KeyHash   string `json:"keyHash"`
	KeyID     int64  `json:"keyId"`
	CompanyID int64  `json:"companyId"`
	CampusID  int64  `json:"campusId"`
}

type Set struct {
	Entries     []Entry
	ETag        string
	GeneratedAt time.Time
}

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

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

func validHash(h string) bool {
	if len(h) != 64 || strings.ToLower(h) != h {
		return false
	}
	_, err := hex.DecodeString(h)
	return err == nil
}
