package model

import (
	"errors"
	"net/http"
	"testing"
)

func TestRequireCampus(t *testing.T) {
	if err := (Account{CampusID: 1}).RequireCampus(); err != nil {
		t.Fatalf("campus 1 should be valid, got %v", err)
	}

	err := (Account{CampusID: 0}).RequireCampus()
	var appErr *AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *AppError, got %v", err)
	}
	if appErr.Status != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", appErr.Status, http.StatusForbidden)
	}
	if appErr.Code != "forbidden" {
		t.Fatalf("code = %q, want forbidden", appErr.Code)
	}
}
