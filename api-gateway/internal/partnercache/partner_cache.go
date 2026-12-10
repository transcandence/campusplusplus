// Package partnercache is a small, bounded, in-memory cache for resolved
// partner API keys. It is deliberately dependency-free: the gateway runs as
// one process, so a plain TTL map with a mutex is enough.
package partnercache

import (
	"sync"
	"time"
)

// KeyInfo is what the gateway learned about a partner key from Identity.
type KeyInfo struct {
	CompanyID int64
	CampusID  int64
	KeyID     int64
}

// Clock lets tests control time. Production uses time.Now.
type Clock func() time.Time

type entry struct {
	info      KeyInfo
	expiresAt time.Time
}

// Cache is a bounded TTL map. Once it reaches capacity the entry closest to
// expiry is evicted, which keeps random-key floods from growing it without
// bound.
type Cache struct {
	mu      sync.Mutex
	entries map[string]entry
	ttl     time.Duration
	maxSize int
	now     Clock
}

// New returns a cache holding at most maxSize entries, each valid for ttl.
// A nil clock uses time.Now.
func New(ttl time.Duration, maxSize int, clock Clock) *Cache {
	if maxSize <= 0 {
		maxSize = 1
	}
	if clock == nil {
		clock = time.Now
	}
	return &Cache{
		entries: make(map[string]entry),
		ttl:     ttl,
		maxSize: maxSize,
		now:     clock,
	}
}

// Get returns the cached key info for hash, if present and not expired.
func (c *Cache) Get(hash string) (KeyInfo, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	ent, ok := c.entries[hash]
	if !ok {
		return KeyInfo{}, false
	}
	if !c.now().Before(ent.expiresAt) {
		delete(c.entries, hash)
		return KeyInfo{}, false
	}
	return ent.info, true
}

// Set stores key info for hash until the TTL elapses, evicting the
// soonest-to-expire entry if the cache is full.
func (c *Cache) Set(hash string, info KeyInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.entries[hash]; !exists && len(c.entries) >= c.maxSize {
		c.evictSoonest()
	}
	c.entries[hash] = entry{info: info, expiresAt: c.now().Add(c.ttl)}
}

// Delete removes a key, e.g. when Identity reports it is revoked.
func (c *Cache) Delete(hash string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, hash)
}

// Len returns the number of entries, including not-yet-swept expired ones.
// Tests use it to assert bounded growth.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func (c *Cache) evictSoonest() {
	var victim string
	var victimExpiry time.Time
	for k, ent := range c.entries {
		if victim == "" || ent.expiresAt.Before(victimExpiry) {
			victim = k
			victimExpiry = ent.expiresAt
		}
	}
	if victim != "" {
		delete(c.entries, victim)
	}
}
