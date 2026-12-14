package partnerkeys

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type scriptedFetcher struct {
	sets  []Set
	errs  []error
	etags []string
}

func (f *scriptedFetcher) Fetch(_ context.Context, etag string) (Set, error) {
	f.etags = append(f.etags, etag)
	i := len(f.etags) - 1
	if i < len(f.errs) && f.errs[i] != nil {
		return Set{}, f.errs[i]
	}
	if i < len(f.sets) {
		return f.sets[i], nil
	}
	return Set{}, errors.New("scripted fetcher: no response left")
}

func testPoller(fetcher Fetcher, snapshot *Snapshot) *Poller {
	p := NewPoller(fetcher, snapshot, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	p.now = func() time.Time { return time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC) }
	return p
}

func keySet(hashes ...string) Set {
	entries := make([]Entry, 0, len(hashes))
	for i, hash := range hashes {
		entries = append(entries, Entry{
			KeyHash:   hash,
			KeyID:     int64(i + 1),
			CompanyID: 1,
			CampusID:  2,
		})
	}
	return Set{Entries: entries, ETag: `"v1"`}
}

func TestPollerRefreshPopulatesAndReusesETag(t *testing.T) {
	hash := HashKey("partner-key")
	fetcher := &scriptedFetcher{
		sets: []Set{keySet(hash)},
		errs: []error{nil, ErrNotModified},
	}
	snapshot := NewSnapshot()
	p := testPoller(fetcher, snapshot)

	p.Refresh(context.Background())
	if !snapshot.Synced() {
		t.Fatal("snapshot is not synced after a successful refresh")
	}
	info, ok := snapshot.Lookup(hash)
	if !ok {
		t.Fatal("refresh did not publish the key")
	}
	if info.KeyID != 1 {
		t.Fatalf("KeyInfo = %+v", info)
	}

	// The second refresh must be conditional and keep the keys.
	snapshot.Touch(p.now().Add(-time.Minute))
	p.Refresh(context.Background())

	if got := snapshot.Age(p.now()); got != 0 {
		t.Fatalf("Age() after 304 = %s, want 0", got)
	}
	if _, ok := snapshot.Lookup(hash); !ok {
		t.Fatal("a 304 dropped the keys")
	}

	want := []string{"", `"v1"`}
	if len(fetcher.etags) != len(want) {
		t.Fatalf("fetch count = %d, want %d", len(fetcher.etags), len(want))
	}
	for i := range want {
		if fetcher.etags[i] != want[i] {
			t.Fatalf("etag[%d] = %q, want %q", i, fetcher.etags[i], want[i])
		}
	}
}

func TestPollerKeepsSnapshotOnError(t *testing.T) {
	hash := HashKey("partner-key")
	fetcher := &scriptedFetcher{
		sets: []Set{keySet(hash)},
		errs: []error{nil, errors.New("identity down"), ErrNotModified},
	}
	snapshot := NewSnapshot()
	p := testPoller(fetcher, snapshot)

	p.Refresh(context.Background())
	snapshot.Touch(p.now().Add(-2 * time.Minute))
	p.Refresh(context.Background())

	if snapshot.Len() != 1 {
		t.Fatalf("a failed refresh changed the snapshot: Len() = %d", snapshot.Len())
	}
	if age := snapshot.Age(p.now()); age != 2*time.Minute {
		t.Fatalf("Age() = %s, want the snapshot to keep ageing", age)
	}

	// The ETag must survive the failure so the next poll is still conditional.
	p.Refresh(context.Background())
	if got := fetcher.etags[2]; got != `"v1"` {
		t.Fatalf("etag after failed refresh = %q, want %q", got, `"v1"`)
	}
}

func TestPollerRequiresTwoEmptySets(t *testing.T) {
	hash := HashKey("partner-key")
	fetcher := &scriptedFetcher{
		sets: []Set{keySet(hash), {Entries: nil, ETag: `"v2"`}, {Entries: nil, ETag: `"v2"`}},
		errs: []error{nil, nil, nil},
	}
	snapshot := NewSnapshot()
	p := testPoller(fetcher, snapshot)

	p.Refresh(context.Background())

	p.Refresh(context.Background())
	if snapshot.Len() != 1 {
		t.Fatalf("the first empty set replaced the snapshot: Len() = %d", snapshot.Len())
	}
	if p.etag != `"v1"` {
		t.Fatalf("a rejected set updated the etag to %q", p.etag)
	}

	p.Refresh(context.Background())
	if snapshot.Len() != 0 {
		t.Fatalf("the second empty set was not accepted: Len() = %d", snapshot.Len())
	}
	if p.etag != `"v2"` {
		t.Fatalf("etag = %q, want %q after accepting the empty set", p.etag, `"v2"`)
	}
	if !snapshot.Synced() {
		t.Fatal("an accepted empty set must count as synced")
	}
}

func TestPollerAcceptsEmptySetWhenSnapshotIsEmpty(t *testing.T) {
	fetcher := &scriptedFetcher{
		sets: []Set{{Entries: nil, ETag: `"v1"`}},
		errs: []error{nil},
	}
	snapshot := NewSnapshot()
	p := testPoller(fetcher, snapshot)

	p.Refresh(context.Background())

	if !snapshot.Synced() {
		t.Fatal("an empty key set from a fresh gateway must still sync")
	}
	if snapshot.Len() != 0 {
		t.Fatalf("Len() = %d, want 0", snapshot.Len())
	}
}

func TestPollerRunStopsOnContextCancel(t *testing.T) {
	fetcher := &scriptedFetcher{
		sets: []Set{keySet(HashKey("partner-key"))},
		errs: []error{nil},
	}
	p := testPoller(fetcher, NewSnapshot())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.Run(ctx)

	if len(fetcher.etags) != 1 {
		t.Fatalf("fetch count = %d, want the initial refresh only", len(fetcher.etags))
	}
}
