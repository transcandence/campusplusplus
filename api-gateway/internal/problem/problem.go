// Package problem writes the API gateway's RFC 9457 problem+json responses.
//
// It exists so the gateway has one response shape in one place: the
// middleware and the reverse-proxy error handler used to carry separate
// copies of the same struct and writer.
package problem

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
)

// Details is the problem body the gateway returns.
type Details struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	Instance  string `json:"instance,omitempty"`
	RequestID string `json:"requestId"`
}

// RequestID returns the incoming request id when it is a valid UUID, or a new
// one. Client-supplied values are validated before being echoed back.
func RequestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-Id"); id != "" {
		if _, err := uuid.Parse(id); err == nil {
			return id
		}
	}
	return uuid.NewString()
}

// Respond writes the gateway's default problem shape: `about:blank`, the status
// text as the title, and the request path as the instance.
func Respond(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	Write(w, r, Details{Status: status, Code: code, Detail: detail})
}

// Write fills the defaults (type, title, instance, request id) and emits the
// response. Callers add any extra headers, such as WWW-Authenticate or
// Retry-After, before calling it.
func Write(w http.ResponseWriter, r *http.Request, d Details) {
	if d.Type == "" {
		d.Type = "about:blank"
	}
	if d.Title == "" {
		d.Title = http.StatusText(d.Status)
	}
	if d.Instance == "" {
		d.Instance = r.URL.Path
	}
	if d.RequestID == "" {
		d.RequestID = RequestID(r)
	}

	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Request-Id", d.RequestID)
	w.WriteHeader(d.Status)
	_ = json.NewEncoder(w).Encode(d)
}
