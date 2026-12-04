package seo

import (
	"context"
	"sync"
	"time"
)

type seoCacheEntry[V any] struct {
	value     V
	expiresAt time.Time
}

type seoFlight[V any] struct {
	done  chan struct{}
	value V
	err   error
}

type seoTTLCache[V any] struct {
	ttl        time.Duration
	maxEntries int
	mu         sync.Mutex
	entries    map[string]seoCacheEntry[V]
	inflight   map[string]*seoFlight[V]
}

func newSEOTTLCache[V any](ttl time.Duration, maxEntries int) *seoTTLCache[V] {
	return &seoTTLCache[V]{
		ttl:        ttl,
		maxEntries: maxEntries,
		entries:    map[string]seoCacheEntry[V]{},
		inflight:   map[string]*seoFlight[V]{},
	}
}

func (c *seoTTLCache[V]) GetOrLoad(ctx context.Context, key string, load func(context.Context) (V, error)) (V, error) {
	now := time.Now()
	c.mu.Lock()
	if entry, ok := c.entries[key]; ok && now.Before(entry.expiresAt) {
		c.mu.Unlock()
		return entry.value, nil
	}
	if flight, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		select {
		case <-flight.done:
			return flight.value, flight.err
		case <-ctx.Done():
			var zero V
			return zero, ctx.Err()
		}
	}
	flight := &seoFlight[V]{done: make(chan struct{})}
	c.inflight[key] = flight
	c.mu.Unlock()

	leaderCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	go func() {
		defer cancel()
		val, err := load(leaderCtx)
		c.mu.Lock()
		if err == nil {
			if c.maxEntries > 0 && len(c.entries) >= c.maxEntries {
				c.evictLocked(time.Now())
			}
			c.entries[key] = seoCacheEntry[V]{
				value:     val,
				expiresAt: time.Now().Add(c.ttl),
			}
		}
		delete(c.inflight, key)
		c.mu.Unlock()
		flight.value = val
		flight.err = err
		close(flight.done)
	}()

	select {
	case <-flight.done:
		return flight.value, flight.err
	case <-ctx.Done():
		var zero V
		return zero, ctx.Err()
	}
}

func (c *seoTTLCache[V]) evictLocked(now time.Time) {
	for k, e := range c.entries {
		if !now.Before(e.expiresAt) {
			delete(c.entries, k)
		}
	}
	if len(c.entries) < c.maxEntries {
		return
	}
	target := c.maxEntries / 4
	if target < 1 {
		target = 1
	}
	for i := 0; i < target && len(c.entries) > 0; i++ {
		var oldestKey string
		var oldestExp time.Time
		for k, e := range c.entries {
			if oldestKey == "" || e.expiresAt.Before(oldestExp) {
				oldestKey = k
				oldestExp = e.expiresAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(c.entries, oldestKey)
	}
}
