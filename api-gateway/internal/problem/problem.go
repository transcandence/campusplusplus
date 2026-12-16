package problem

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
)

type Details struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	Instance  string `json:"instance,omitempty"`
	RequestID string `json:"requestId"`
}

func RequestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-Id"); id != "" {
		if _, err := uuid.Parse(id); err == nil {
			return id
		}
	}
	return uuid.NewString()
}

func Respond(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	Write(w, r, Details{Status: status, Code: code, Detail: detail})
}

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
