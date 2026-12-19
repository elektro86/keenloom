// Package statuscache shares short-lived, read-only status snapshots.
// It is not used for network configuration or tunnel recovery decisions.
package statuscache

import (
	"context"
	"sync"
	"time"
)

// Cache holds at most one key. Values must be treated as immutable.
type Cache[T any] struct {
	mu      sync.Mutex
	current *entry[T]
}

type entry[T any] struct {
	key      string
	done     chan struct{}
	expires  time.Time
	value    T
	err      error
	canceled bool
}

// Clear detaches a pending read as well, so it cannot repopulate the cache.
func (c *Cache[T]) Clear() {
	c.mu.Lock()
	c.current = nil
	c.mu.Unlock()
}

func (c *Cache[T]) Get(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (T, error)) (T, error) {
	var zero T
	for {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		c.mu.Lock()
		e := c.current
		if e != nil && e.key == key && (e.expires.IsZero() || time.Now().Before(e.expires)) {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return zero, ctx.Err()
			case <-e.done:
				if e.canceled {
					continue
				}
				return e.value, e.err
			}
		}
		e = &entry[T]{key: key, done: make(chan struct{})}
		c.current = e
		c.mu.Unlock()

		return c.fill(ctx, e, ttl, load)
	}
}

// Wake waiters even if the request handler panics. A canceled owner cannot
// supply a reliable snapshot to another browser.
func (c *Cache[T]) fill(ctx context.Context, e *entry[T], ttl time.Duration, load func(context.Context) (T, error)) (value T, err error) {
	completed := false
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		e.value, e.err = value, err
		e.canceled = !completed || ctx.Err() != nil
		if e.canceled || err != nil || ttl <= 0 {
			if c.current == e {
				c.current = nil
			}
		} else {
			e.expires = time.Now().Add(ttl)
		}
		close(e.done)
	}()
	value, err = load(ctx)
	completed = true
	if ctx.Err() != nil {
		var zero T
		return zero, ctx.Err()
	}
	return value, err
}
