// Package memo keeps answers for a short time and lets callers asking the
// same at once share one answer. The web asks for the same lists on every
// event and from each open tab; without this each of them runs git again.
package memo

import (
	"errors"
	"sync"
	"time"
)

// ErrPanicked is what callers waiting on an answer get when reading it
// panicked; the caller that read it sees the panic itself.
var ErrPanicked = errors.New("read panicked")

// Cache is safe for concurrent use. Errors are shared with the callers
// waiting on them but never kept.
type Cache struct {
	now func() time.Time
	ttl time.Duration

	mu      sync.Mutex
	entries map[string]*entry
	swept   time.Time
}

type entry struct {
	done chan struct{}
	at   time.Time
	val  any
	err  error
}

// New returns a cache that keeps answers for ttl, by the time now tells.
func New(now func() time.Time, ttl time.Duration) *Cache {
	return &Cache{now: now, ttl: ttl, entries: map[string]*entry{}}
}

// Do returns fn's answer for key: a kept one younger than the time to
// live, the one being read now, or a new one.
func (c *Cache) Do(key string, fn func() (any, error)) (any, error) {
	c.mu.Lock()
	if e, ok := c.entries[key]; ok {
		select {
		case <-e.done:
			if e.err == nil && c.fresh(e) {
				c.mu.Unlock()
				return e.val, nil
			}
		default:
			c.mu.Unlock()
			<-e.done
			return e.val, e.err
		}
	}
	c.sweep()
	e := &entry{done: make(chan struct{}), err: ErrPanicked}
	c.entries[key] = e
	c.mu.Unlock()

	// Waiters are released whatever fn does; a panic goes on to this caller.
	defer func() {
		c.mu.Lock()
		e.at = c.now()
		if e.err != nil && c.entries[key] == e {
			delete(c.entries, key)
		}
		c.mu.Unlock()
		close(e.done)
	}()
	e.val, e.err = fn()
	return e.val, e.err
}

func (c *Cache) fresh(e *entry) bool {
	return c.now().Sub(e.at) < c.ttl
}

// sweep drops answers past their time to live, at most once per time to
// live, so keys of worktrees that are gone do not pile up. c.mu is held.
func (c *Cache) sweep() {
	now := c.now()
	if now.Sub(c.swept) < c.ttl {
		return
	}
	c.swept = now
	for key, e := range c.entries {
		select {
		case <-e.done:
			if !c.fresh(e) {
				delete(c.entries, key)
			}
		default:
		}
	}
}

// Forget drops every kept answer; reads under way still finish for the
// callers waiting on them.
func (c *Cache) Forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, e := range c.entries {
		select {
		case <-e.done:
			delete(c.entries, key)
		default:
		}
	}
}
