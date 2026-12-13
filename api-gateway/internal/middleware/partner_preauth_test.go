package middleware

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/transcandence/campusplusplus/api-gateway/internal/clientip"
	"github.com/transcandence/campusplusplus/api-gateway/internal/partnerintrospect"
	"github.com/transcandence/campusplusplus/api-gateway/internal/ratelimit"
)

func preauthResolver(t *testing.T, cidrs []string) *clientip.Resolver {
	t.Helper()
	resolver, err := clientip.New(cidrs)
	if err != nil {
		t.Fatalf("clientip.New() error = %v", err)
	}
	return resolver
}

type blockingIntrospector struct {
	key     partnerintrospect.Key
	err     error
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}

	mu          sync.Mutex
	contexts    []context.Context
	contextErrs []error
}

func newBlockingIntrospector(key partnerintrospect.Key, err error) *blockingIntrospector {
	return &blockingIntrospector{
		key:     key,
		err:     err,
		started: make(chan struct{}, 16),
		release: make(chan struct{}),
	}
}

func (f *blockingIntrospector) Introspect(ctx context.Context, _ string) (partnerintrospect.Key, error) {
	f.calls.Add(1)
	f.mu.Lock()
	f.contexts = append(f.contexts, ctx)
	f.mu.Unlock()
	f.started <- struct{}{}
	<-f.release
	f.mu.Lock()
	f.contextErrs = append(f.contextErrs, ctx.Err())
	f.mu.Unlock()
	return f.key, f.err
}

func (f *blockingIntrospector) CallCount() int {
	return int(f.calls.Load())
}

func (f *blockingIntrospector) Contexts() []context.Context {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]context.Context{}, f.contexts...)
}

func (f *blockingIntrospector) ContextErrs() []error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]error{}, f.contextErrs...)
}

func TestCachedKeyDoesNotConsumePreAuthBudget(t *testing.T) {
	validKey := "campus_partner_valid"
	client := &mapIntrospector{keys: map[string]partnerintrospect.Key{
		partnerintrospect.HashKey(validKey): {CompanyID: 1, CampusID: 1, KeyID: 1},
	}}
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(1, 1, 0, nil)
	deps.Limiter = ratelimit.New(1000, 1000, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	if rec := serve(handler, preauthRequest(validKey, "203.0.113.1:1234")); rec.Code != http.StatusNoContent {
		t.Fatalf("warm request status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	for i := 0; i < 100; i++ {
		if rec := serve(handler, preauthRequest(validKey, "203.0.113.1:1234")); rec.Code != http.StatusNoContent {
			t.Fatalf("cached request %d status = %d, want %d", i, rec.Code, http.StatusNoContent)
		}
	}

	// The single pre-auth token was spent by the warm request. A cache miss from
	// the same IP must therefore be limited; the cached requests above did not
	// consume or refund the budget.
	rec := serve(handler, preauthRequest("different-key", "203.0.113.1:1234"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("cache-miss status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
}

func TestPreAuthBudgetStopsWrongKeys(t *testing.T) {
	client := &mapIntrospector{keys: map[string]partnerintrospect.Key{}}
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(2, 2, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	var got []int
	for i := 0; i < 5; i++ {
		rec := serve(handler, preauthRequest(string(rune('a'+i)), "203.0.113.1:1234"))
		got = append(got, rec.Code)
		if rec.Code == http.StatusTooManyRequests {
			if retry := rec.Header().Get("Retry-After"); retry == "" {
				t.Fatal("429 missing Retry-After")
			} else if retry == "0" {
				t.Fatal("Retry-After must be >= 1")
			}
		}
	}

	want := []int{401, 401, 429, 429, 429}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("statuses = %v, want %v", got, want)
		}
	}
	if calls := client.CallCount(); calls != 2 {
		t.Fatalf("introspection calls = %d, want 2", calls)
	}
}

func TestMissingAndOversizedKeysDoNotConsumePreAuthBudget(t *testing.T) {
	client := &mapIntrospector{keys: map[string]partnerintrospect.Key{}}
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(1, 1, 0, nil)
	deps.KeyMaxLen = 4
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	serve(handler, preauthRequest("", "203.0.113.1:1234"))
	serve(handler, preauthRequest("12345", "203.0.113.1:1234"))

	rec := serve(handler, preauthRequest("nope", "203.0.113.1:1234"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong-key status = %d, want %d (budget should be intact)", rec.Code, http.StatusUnauthorized)
	}
	if calls := client.CallCount(); calls != 1 {
		t.Fatalf("introspection calls = %d, want 1", calls)
	}
}

func TestPreAuthBudgetIsPerIP(t *testing.T) {
	client := &mapIntrospector{keys: map[string]partnerintrospect.Key{}}
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(1, 1, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	if rec := serve(handler, preauthRequest("wrong-1", "203.0.113.1:1234")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("IP 1 first status = %d, want 401", rec.Code)
	}
	if rec := serve(handler, preauthRequest("wrong-2", "203.0.113.2:1234")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("IP 2 first status = %d, want 401", rec.Code)
	}
	if rec := serve(handler, preauthRequest("wrong-3", "203.0.113.1:1234")); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("IP 1 second status = %d, want 429", rec.Code)
	}
}

func TestPreAuthBudgetCollapsesIPv6To64(t *testing.T) {
	client := &mapIntrospector{keys: map[string]partnerintrospect.Key{}}
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(1, 1, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	if rec := serve(handler, preauthRequest("wrong-1", "[2001:db8:1:2::1]:1234")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("first IPv6 status = %d, want 401", rec.Code)
	}
	if rec := serve(handler, preauthRequest("wrong-2", "[2001:db8:1:2::2]:1234")); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second IPv6 status = %d, want 429 (same /64)", rec.Code)
	}
}

func TestPreAuthIgnoresSpoofedXFFFromUntrustedPeer(t *testing.T) {
	client := &mapIntrospector{keys: map[string]partnerintrospect.Key{}}
	deps := newPartnerDeps(t, client)
	deps.Resolver = preauthResolver(t, nil)
	deps.PreAuth = ratelimit.New(1, 1, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	if rec := serve(handler, preauthRequest("wrong-1", "203.0.113.1:1234", "198.51.100.1")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("first status = %d, want 401", rec.Code)
	}
	if rec := serve(handler, preauthRequest("wrong-2", "203.0.113.1:1234", "198.51.100.2")); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429 (spoofed XFF ignored)", rec.Code)
	}
}

func TestPreAuthUsesXFFFromTrustedProxy(t *testing.T) {
	client := &mapIntrospector{keys: map[string]partnerintrospect.Key{}}
	deps := newPartnerDeps(t, client)
	deps.Resolver = preauthResolver(t, []string{"10.0.0.0/8"})
	deps.PreAuth = ratelimit.New(1, 1, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	if rec := serve(handler, preauthRequest("wrong-1", "10.0.0.1:1234", "198.51.100.1")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("client 1 status = %d, want 401", rec.Code)
	}
	if rec := serve(handler, preauthRequest("wrong-2", "10.0.0.1:1234", "198.51.100.2")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("client 2 status = %d, want 401 (different XFF client)", rec.Code)
	}
	if rec := serve(handler, preauthRequest("wrong-3", "10.0.0.1:1234", "198.51.100.1")); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("client 1 second status = %d, want 429", rec.Code)
	}
}

func TestSingleflightCollapsesWrongKeyIntrospection(t *testing.T) {
	client := newBlockingIntrospector(partnerintrospect.Key{}, partnerintrospect.ErrKeyNotFound)
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(1000, 1000, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	const requests = 50
	ready := make(chan struct{}, requests)
	results := make(chan int, requests)
	for i := 0; i < requests; i++ {
		go func() {
			ready <- struct{}{}
			results <- serve(handler, preauthRequest("same-wrong-key", "203.0.113.1:1234")).Code
		}()
	}
	for i := 0; i < requests; i++ {
		<-ready
	}
	<-client.started
	time.Sleep(100 * time.Millisecond)
	close(client.release)

	for i := 0; i < requests; i++ {
		if code := <-results; code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", code)
		}
	}
	if calls := client.CallCount(); calls != 1 {
		t.Fatalf("introspection calls = %d, want 1", calls)
	}
}

func TestSingleflightCollapsesValidKeyIntrospection(t *testing.T) {
	client := newBlockingIntrospector(partnerintrospect.Key{CompanyID: 1, CampusID: 1, KeyID: 1}, nil)
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(1000, 1000, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	const requests = 50
	ready := make(chan struct{}, requests)
	results := make(chan int, requests)
	for i := 0; i < requests; i++ {
		go func() {
			ready <- struct{}{}
			results <- serve(handler, preauthRequest("same-valid-key", "203.0.113.1:1234")).Code
		}()
	}
	for i := 0; i < requests; i++ {
		<-ready
	}
	<-client.started
	time.Sleep(100 * time.Millisecond)
	close(client.release)

	for i := 0; i < requests; i++ {
		if code := <-results; code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", code)
		}
	}
	if calls := client.CallCount(); calls != 1 {
		t.Fatalf("introspection calls = %d, want 1", calls)
	}
}

func TestSingleflightSurvivesLeaderCancellation(t *testing.T) {
	client := newBlockingIntrospector(partnerintrospect.Key{CompanyID: 1, CampusID: 1, KeyID: 1}, nil)
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(1000, 1000, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	leaderCtx, cancel := context.WithCancel(context.Background())
	leaderReq := preauthRequest("same-valid-key", "203.0.113.1:1234").WithContext(leaderCtx)
	leaderDone := make(chan int, 1)
	go func() {
		leaderDone <- serve(handler, leaderReq).Code
	}()

	<-client.started
	cancel()

	followerDone := make(chan int, 1)
	go func() {
		followerDone <- serve(handler, preauthRequest("same-valid-key", "203.0.113.1:1234")).Code
	}()
	time.Sleep(100 * time.Millisecond)
	close(client.release)

	if code := <-followerDone; code != http.StatusNoContent {
		t.Fatalf("follower status = %d, want 204", code)
	}
	<-leaderDone

	errs := client.ContextErrs()
	if len(errs) != 1 {
		t.Fatalf("introspection contexts = %d, want 1", len(errs))
	}
	if errs[0] != nil {
		t.Fatalf("introspection context was cancelled: %v", errs[0])
	}
}

func TestBulkheadRejectsWithoutWaitingAndRefundsToken(t *testing.T) {
	client := newBlockingIntrospector(partnerintrospect.Key{}, partnerintrospect.ErrKeyNotFound)
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(3, 3, 0, nil)
	deps.Inflight = make(chan struct{}, 2)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	var wg sync.WaitGroup
	for _, key := range []string{"key-1", "key-2"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			serve(handler, preauthRequest(key, "203.0.113.1:1234"))
		}(key)
	}
	<-client.started
	<-client.started

	rec := serve(handler, preauthRequest("key-3", "203.0.113.1:1234"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("bulkhead status = %d, want 503", rec.Code)
	}
	if retry := rec.Header().Get("Retry-After"); retry != "1" {
		t.Fatalf("Retry-After = %q, want 1", retry)
	}
	if calls := client.CallCount(); calls != 2 {
		t.Fatalf("introspection calls = %d, want 2", calls)
	}

	// If the rejected request's token was refunded, this request reaches the
	// bulkhead again instead of being rejected by the IP budget with 429.
	rec = serve(handler, preauthRequest("key-4", "203.0.113.1:1234"))
	if rec.Code == http.StatusTooManyRequests {
		t.Fatal("IP token was not refunded after bulkhead rejection")
	}

	close(client.release)
	wg.Wait()
}

func TestUnavailableRefundsPreAuthBudget(t *testing.T) {
	client := &fakeIntrospector{err: partnerintrospect.ErrUnavailable}
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(1, 1, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	if rec := serve(handler, preauthRequest("key-1", "203.0.113.1:1234")); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("outage status = %d, want 503", rec.Code)
	}

	client.err = partnerintrospect.ErrKeyNotFound
	if rec := serve(handler, preauthRequest("key-2", "203.0.113.1:1234")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("second status = %d, want 401 (budget should be refunded)", rec.Code)
	}
}

func TestWrongKeyFloodDoesNotBlockCachedOrFreshIP(t *testing.T) {
	validOne := "campus_partner_valid_one"
	validTwo := "campus_partner_valid_two"
	client := &mapIntrospector{keys: map[string]partnerintrospect.Key{
		partnerintrospect.HashKey(validOne): {CompanyID: 1, CampusID: 1, KeyID: 1},
		partnerintrospect.HashKey(validTwo): {CompanyID: 2, CampusID: 1, KeyID: 2},
	}}
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(2, 2, 0, nil)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	if rec := serve(handler, preauthRequest(validOne, "198.51.100.2:1234")); rec.Code != http.StatusNoContent {
		t.Fatalf("warm valid status = %d, want 204", rec.Code)
	}

	for i := 0; i < 3; i++ {
		serve(handler, preauthRequest(string(rune('a'+i)), "203.0.113.1:1234"))
	}

	if rec := serve(handler, preauthRequest(validOne, "198.51.100.2:1234")); rec.Code != http.StatusNoContent {
		t.Fatalf("cached valid after flood status = %d, want 204", rec.Code)
	}
	if rec := serve(handler, preauthRequest(validTwo, "198.51.100.3:1234")); rec.Code != http.StatusNoContent {
		t.Fatalf("fresh valid on fresh IP status = %d, want 204", rec.Code)
	}
}

func TestBulkheadSlotReleasedAfterIntrospectionError(t *testing.T) {
	client := &fakeIntrospector{err: partnerintrospect.ErrUnavailable}
	deps := newPartnerDeps(t, client)
	deps.PreAuth = ratelimit.New(100, 100, 0, nil)
	deps.Inflight = make(chan struct{}, 2)
	handler := PartnerAuth(deps, okHandler(http.StatusNoContent))

	for i := 0; i < 3; i++ {
		rec := serve(handler, preauthRequest(string(rune('a'+i)), "203.0.113.1:1234"))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("request %d status = %d, want 503", i, rec.Code)
		}
		if retry := rec.Header().Get("Retry-After"); retry != "" {
			t.Fatalf("request %d hit bulkhead instead of Identity outage (Retry-After=%q)", i, retry)
		}
	}
	if calls := client.calls; calls != 3 {
		t.Fatalf("introspection calls = %d, want 3", calls)
	}
}
