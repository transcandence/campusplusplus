package partnercache

import (
	"testing"
	"time"
)

func TestGetReturnsCachedValueUntilExpiry(t *testing.T) {
	now := time.Unix(0, 0)
	clock := func() time.Time { return now }
	c := New(30*time.Second, 10, clock)

	want := KeyInfo{CompanyID: 5, CampusID: 1, KeyID: 7}
	c.Set("hash", want)

	got, ok := c.Get("hash")
	if !ok || got != want {
		t.Fatalf("Get = (%+v, %v), want (%+v, true)", got, ok, want)
	}

	now = now.Add(29 * time.Second)
	if _, ok := c.Get("hash"); !ok {
		t.Fatal("entry expired before TTL")
	}

	now = now.Add(2 * time.Second)
	if _, ok := c.Get("hash"); ok {
		t.Fatal("entry should be expired after TTL")
	}
}

func TestSetEvictsWhenFull(t *testing.T) {
	c := New(time.Minute, 2, nil)

	c.Set("a", KeyInfo{KeyID: 1})
	c.Set("b", KeyInfo{KeyID: 2})
	c.Set("c", KeyInfo{KeyID: 3})

	if got := c.Len(); got != 2 {
		t.Fatalf("Len = %d, want 2 (bounded)", got)
	}
	if _, ok := c.Get("c"); !ok {
		t.Fatal("most recently written key should be present")
	}
}

func TestDeleteRemovesEntry(t *testing.T) {
	c := New(time.Minute, 10, nil)
	c.Set("k", KeyInfo{KeyID: 1})
	c.Delete("k")
	if _, ok := c.Get("k"); ok {
		t.Fatal("deleted entry still present")
	}
}
