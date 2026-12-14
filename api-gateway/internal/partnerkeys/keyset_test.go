package partnerkeys

import (
	"testing"
	"time"
)

func TestHashKey(t *testing.T) {
	// Known vector: SHA-256 of the empty string.
	if got, want := HashKey(""), "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"; got != want {
		t.Fatalf("HashKey(\"\") = %q, want %q", got, want)
	}
	if HashKey("a") == HashKey("b") {
		t.Fatal("HashKey returned the same digest for different keys")
	}
}

func TestSnapshotEmpty(t *testing.T) {
	s := NewSnapshot()

	if s.Synced() {
		t.Fatal("new snapshot reports Synced")
	}
	if s.Len() != 0 {
		t.Fatalf("Len() = %d, want 0", s.Len())
	}
	if _, ok := s.Lookup(HashKey("any")); ok {
		t.Fatal("Lookup hit on an empty snapshot")
	}
	if age := s.Age(time.Now()); age != 0 {
		t.Fatalf("Age() = %s, want 0 before the first sync", age)
	}
}

func TestSnapshotReplaceAndTouch(t *testing.T) {
	syncedAt := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	hash := HashKey("partner-key")

	s := NewSnapshot()
	s.Replace(map[string]KeyInfo{
		hash: {CompanyID: 1, CampusID: 2, KeyID: 3},
	}, syncedAt)

	if !s.Synced() {
		t.Fatal("snapshot is not Synced after Replace")
	}
	if s.Len() != 1 {
		t.Fatalf("Len() = %d, want 1", s.Len())
	}

	info, ok := s.Lookup(hash)
	if !ok {
		t.Fatal("Lookup missed a replaced key")
	}
	if info != (KeyInfo{CompanyID: 1, CampusID: 2, KeyID: 3}) {
		t.Fatalf("Lookup() = %+v", info)
	}
	if _, ok := s.Lookup(HashKey("other")); ok {
		t.Fatal("Lookup hit an absent key")
	}

	if age := s.Age(syncedAt.Add(30 * time.Second)); age != 30*time.Second {
		t.Fatalf("Age() = %s, want 30s", age)
	}

	// A 304 moves the timestamp forward without dropping the keys.
	touched := syncedAt.Add(30 * time.Second)
	s.Touch(touched)
	if age := s.Age(touched); age != 0 {
		t.Fatalf("Age() after Touch = %s, want 0", age)
	}
	if _, ok := s.Lookup(hash); !ok {
		t.Fatal("Touch dropped the keys")
	}
}

func TestSnapshotReplaceWithEmptySetStaysSynced(t *testing.T) {
	s := NewSnapshot()
	s.Replace(map[string]KeyInfo{}, time.Now())

	if !s.Synced() {
		t.Fatal("an empty but fetched set must still count as synced")
	}
	if s.Len() != 0 {
		t.Fatalf("Len() = %d, want 0", s.Len())
	}
}
