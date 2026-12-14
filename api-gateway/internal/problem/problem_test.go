package problem

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

const validID = "0192f5b1-2c3d-7e4f-9a0b-1c2d3e4f5a6b"

func TestRequestID(t *testing.T) {
	t.Run("echoes a valid uuid", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-Id", validID)

		if got := RequestID(req); got != validID {
			t.Fatalf("RequestID() = %q, want %q", got, validID)
		}
	})

	t.Run("replaces a client-supplied non-uuid", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-Id", "not-a-uuid")

		got := RequestID(req)
		if got == "not-a-uuid" {
			t.Fatal("RequestID() echoed an untrusted value")
		}
		if _, err := uuid.Parse(got); err != nil {
			t.Fatalf("RequestID() = %q, which is not a UUID", got)
		}
	})

	t.Run("generates when missing", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)

		if _, err := uuid.Parse(RequestID(req)); err != nil {
			t.Fatalf("RequestID() did not generate a UUID: %v", err)
		}
	})
}

func TestWriteFillsDefaults(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/partner/operators", nil)
	rec := httptest.NewRecorder()

	Respond(rec, req, http.StatusUnauthorized, "invalid_api_key", "The key is invalid.")

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q", got)
	}
	if _, err := uuid.Parse(rec.Header().Get("X-Request-Id")); err != nil {
		t.Fatalf("X-Request-Id = %q, not a UUID", rec.Header().Get("X-Request-Id"))
	}

	var body Details
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.Type != "about:blank" {
		t.Fatalf("type = %q, want about:blank", body.Type)
	}
	if body.Title != "Unauthorized" {
		t.Fatalf("title = %q, want Unauthorized", body.Title)
	}
	if body.Instance != "/api/v1/partner/operators" {
		t.Fatalf("instance = %q", body.Instance)
	}
	if body.Code != "invalid_api_key" || body.Detail != "The key is invalid." {
		t.Fatalf("body = %+v", body)
	}
	if body.Status != http.StatusUnauthorized {
		t.Fatalf("status = %d", body.Status)
	}
}

func TestWriteKeepsCallerHeadersAndTypes(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/v1/thing", nil)
	rec := httptest.NewRecorder()
	rec.Header().Set("Retry-After", "5")

	Write(rec, req, Details{
		Type:   "https://api.user.ma/errors/rate-limit-exceeded",
		Status: http.StatusTooManyRequests,
		Code:   "rate_limit_exceeded",
		Detail: "Too many requests.",
	})

	if got := rec.Header().Get("Retry-After"); got != "5" {
		t.Fatalf("Retry-After = %q, want 5", got)
	}

	var body Details
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.Type != "https://api.user.ma/errors/rate-limit-exceeded" {
		t.Fatalf("type = %q", body.Type)
	}
	if body.Title != "Too Many Requests" {
		t.Fatalf("title = %q", body.Title)
	}
}
