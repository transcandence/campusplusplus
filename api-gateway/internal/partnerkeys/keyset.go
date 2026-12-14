// Package partnerkeys keeps a local snapshot of Identity's active partner API
// keys. Partner requests are authenticated against that snapshot, so a request
// never reaches Identity: only the poller does, once per refresh interval. This
// is what keeps an unauthenticated flood of random keys from turning into
// database work.
package partnerkeys

import (
	"crypto/sha256"
	"encoding/hex"
	"sync/atomic"
	"time"
)

// KeyInfo is what the gateway needs to scope a partner request.
type KeyInfo struct {
	CompanyID int64
	CampusID  int64
	KeyID     int64
}

// Snapshot is an immutable key set that is replaced atomically. Readers never
// take a lock; the poller builds a new map and swaps it in.
//
// The map and the timestamp are stored separately: Replace publishes both,
// Touch (a 304 Not Modified) only moves the timestamp forward. Both are
// written by the single poller goroutine, so they cannot interleave.
type Snapshot struct {
	keys     atomic.Pointer[map[string]KeyInfo]
	syncedAt atomic.Int64
}

// NewSnapshot returns an empty snapshot. Lookups fail until the first
// successful poll, which makes partner auth fail closed at startup.
func NewSnapshot() *Snapshot {
	return &Snapshot{}
}

// Replace publishes keys as the current snapshot and records when Identity
// confirmed it. keys must not be mutated after the call.
func (s *Snapshot) Replace(keys map[string]KeyInfo, syncedAt time.Time) {
	s.keys.Store(&keys)
	s.syncedAt.Store(syncedAt.UnixNano())
}

// Touch records that Identity revalidated the current keys (304 Not Modified)
// without replacing them.
func (s *Snapshot) Touch(syncedAt time.Time) {
	s.syncedAt.Store(syncedAt.UnixNano())
}

// Lookup returns the tenant info for a lowercase hex SHA-256 key hash.
func (s *Snapshot) Lookup(hash string) (KeyInfo, bool) {
	keys := s.keys.Load()
	if keys == nil {
		return KeyInfo{}, false
	}
	info, ok := (*keys)[hash]
	return info, ok
}

// Synced reports whether at least one successful poll has completed.
func (s *Snapshot) Synced() bool {
	return s.keys.Load() != nil
}

// Len returns the number of keys in the snapshot.
func (s *Snapshot) Len() int {
	keys := s.keys.Load()
	if keys == nil {
		return 0
	}
	return len(*keys)
}

// Age returns how long ago Identity last confirmed the snapshot, or 0 when no
// poll has succeeded yet.
func (s *Snapshot) Age(now time.Time) time.Duration {
	at := s.syncedAt.Load()
	if at == 0 {
		return 0
	}
	return now.Sub(time.Unix(0, at))
}

// HashKey returns the lowercase hex SHA-256 of a raw partner API key, matching
// the partner_api_keys.key_hash values Identity returns in the keyset.
func HashKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
