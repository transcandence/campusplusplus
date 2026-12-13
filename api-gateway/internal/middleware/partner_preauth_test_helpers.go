package middleware

import (
	"context"
	"net/http"
	"sync/atomic"

	"github.com/transcandence/campusplusplus/api-gateway/internal/partnerintrospect"
)

func preauthRequest(key, remoteAddr string, xff ...string) *http.Request {
	req := partnerRequest(key)
	req.RemoteAddr = remoteAddr
	for _, value := range xff {
		req.Header.Add("X-Forwarded-For", value)
	}
	return req
}

func okHandler(status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
	})
}

type mapIntrospector struct {
	keys  map[string]partnerintrospect.Key
	calls atomic.Int32
}

func (f *mapIntrospector) Introspect(_ context.Context, hash string) (partnerintrospect.Key, error) {
	f.calls.Add(1)
	if key, ok := f.keys[hash]; ok {
		return key, nil
	}
	return partnerintrospect.Key{}, partnerintrospect.ErrKeyNotFound
}

func (f *mapIntrospector) CallCount() int {
	return int(f.calls.Load())
}
