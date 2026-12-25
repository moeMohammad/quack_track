// Package ttlcache provides the in-memory cache shared by catalog, recommendations and seo.
package ttlcache

import (
	"context"
	"sync"
	"time"
)

type cacheEntry[V any] struct {
	value     V
	expiresAt time.Time
}

type inflightCall[V any] struct {
	done  chan struct{}
	value V
	err   error
}

// Cache is a bounded in-memory TTL cache with singleflight request coalescing.
// It keeps memory strictly capped for small Cloud Run containers while ensuring
// concurrent identical lookups share a single upstream call.
type Cache[V any] struct {
	// LoadTimeout bounds one loader call. Set it before first use.
	LoadTimeout time.Duration

	mu         sync.Mutex
	maxEntries int
	entries    map[string]cacheEntry[V]
	inflight   map[string]*inflightCall[V]
}

func New[V any](maxEntries int) *Cache[V] {
	return &Cache[V]{
		LoadTimeout: 15 * time.Second,
		maxEntries:  maxEntries,
		entries:     make(map[string]cacheEntry[V]),
		inflight:    make(map[string]*inflightCall[V]),
	}
}

func (c *Cache[V]) Get(key string) (V, bool) {
	now := time.Now()
	c.mu.Lock()
	entry, ok := c.entries[key]
	if ok && now.Before(entry.expiresAt) {
		c.mu.Unlock()
		return entry.value, true
	}
	if ok {
		delete(c.entries, key)
	}
	c.mu.Unlock()
	var zero V
	return zero, false
}

func (c *Cache[V]) Set(key string, value V, ttl time.Duration) {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.putLocked(key, value, now, now.Add(ttl))
}

func (c *Cache[V]) putLocked(key string, value V, now time.Time, expiresAt time.Time) {
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.maxEntries {
		for existingKey, existing := range c.entries {
			if !now.Before(existing.expiresAt) {
				delete(c.entries, existingKey)
			}
		}
		if len(c.entries) >= c.maxEntries {
			var oldestKey string
			var oldestExpiry time.Time
			for existingKey, existing := range c.entries {
				if oldestKey == "" || existing.expiresAt.Before(oldestExpiry) {
					oldestKey = existingKey
					oldestExpiry = existing.expiresAt
				}
			}
			delete(c.entries, oldestKey)
		}
	}
	c.entries[key] = cacheEntry[V]{value: value, expiresAt: expiresAt}
}

// GetOrLoad returns the cached value or loads it, sharing one load between
// concurrent callers. A ttl of 0 shares the load without keeping the result.
func (c *Cache[V]) GetOrLoad(ctx context.Context, key string, ttl time.Duration, loader func(context.Context) (V, error)) (V, error) {
	var zero V
	if err := ctx.Err(); err != nil {
		return zero, err
	}

	now := time.Now()
	c.mu.Lock()
	if entry, ok := c.entries[key]; ok {
		if now.Before(entry.expiresAt) {
			c.mu.Unlock()
			return entry.value, nil
		}
		delete(c.entries, key)
	}
	if call, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		select {
		case <-call.done:
			return call.value, call.err
		case <-ctx.Done():
			return zero, ctx.Err()
		}
	}
	call := &inflightCall[V]{done: make(chan struct{})}
	c.inflight[key] = call
	c.mu.Unlock()

	// Decouple the leader load from a single caller's cancellation so coalesced
	// peers don't fail if the first tab closes, while bounding total time.
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.LoadTimeout)
	go func() {
		defer cancel()
		value, err := loader(loadCtx)
		finishedAt := time.Now()
		c.mu.Lock()
		call.value = value
		call.err = err
		if err == nil && ttl > 0 {
			c.putLocked(key, value, finishedAt, finishedAt.Add(ttl))
		}
		delete(c.inflight, key)
		close(call.done)
		c.mu.Unlock()
	}()

	select {
	case <-call.done:
		return call.value, call.err
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}
