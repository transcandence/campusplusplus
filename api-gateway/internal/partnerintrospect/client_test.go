package partnerintrospect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIntrospectSendsTokenAndParsesResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != IntrospectionPath {
			t.Errorf("path = %s, want %s", r.URL.Path, IntrospectionPath)
		}
		if got := r.Header.Get("X-Internal-Api-Token"); got != "secret-token" {
			t.Errorf("token = %q, want secret-token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"campusId":1,"companyId":5,"keyId":7}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "secret-token", time.Second)
	got, err := c.Introspect(context.Background(), "abc")
	if err != nil {
		t.Fatalf("Introspect: %v", err)
	}
	want := Key{CompanyID: 5, CampusID: 1, KeyID: 7}
	if got != want {
		t.Fatalf("result = %+v, want %+v", got, want)
	}
}

func TestIntrospectNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	_, err := New(srv.URL, "t", time.Second).Introspect(context.Background(), "abc")
	if !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("err = %v, want ErrKeyNotFound", err)
	}
}

func TestIntrospectFailClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := New(srv.URL, "t", time.Second).Introspect(context.Background(), "abc")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
}

func TestHashKeyIsLowercaseHexSHA256(t *testing.T) {
	// SHA-256("abc")
	if got, want := HashKey("abc"), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; got != want {
		t.Fatalf("HashKey = %s, want %s", got, want)
	}
}
