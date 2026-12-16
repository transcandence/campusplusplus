package partnerkeys

import (
	"crypto/sha256"
	"encoding/hex"
	"sync/atomic"
	"time"
)

type KeyInfo struct {
	CompanyID int64
	CampusID  int64
	KeyID     int64
}

type Snapshot struct {
	keys     atomic.Pointer[map[string]KeyInfo]
	syncedAt atomic.Int64
}

func NewSnapshot() *Snapshot {
	return &Snapshot{}
}

func (s *Snapshot) Replace(keys map[string]KeyInfo, syncedAt time.Time) {
	s.keys.Store(&keys)
	s.syncedAt.Store(syncedAt.UnixNano())
}

func (s *Snapshot) Touch(syncedAt time.Time) {
	s.syncedAt.Store(syncedAt.UnixNano())
}

func (s *Snapshot) Lookup(hash string) (KeyInfo, bool) {
	keys := s.keys.Load()
	if keys == nil {
		return KeyInfo{}, false
	}
	info, ok := (*keys)[hash]
	return info, ok
}

func (s *Snapshot) Synced() bool {
	return s.keys.Load() != nil
}

func (s *Snapshot) Len() int {
	keys := s.keys.Load()
	if keys == nil {
		return 0
	}
	return len(*keys)
}

func (s *Snapshot) Age(now time.Time) time.Duration {
	at := s.syncedAt.Load()
	if at == 0 {
		return 0
	}
	return now.Sub(time.Unix(0, at))
}

func HashKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
