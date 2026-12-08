package checkout

import (
	"context"
	"sync"
	"testing"
	"time"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newCache() (*Cache, *clock) {
	c := &clock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	return NewCache(c.Now, time.Minute), c
}

// An answer is kept for its time to live and dropped by Forget.
func TestKeepsAnswers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		then  func(*Cache, *clock)
		calls int
	}{
		{"asked again at once", func(*Cache, *clock) {}, 1},
		{"after the time to live", func(_ *Cache, c *clock) { c.add(time.Minute) }, 2},
		{"after Forget", func(m *Cache, _ *clock) { m.Forget() }, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, c := newCache()
			calls := 0
			read := func() (any, error) {
				calls++
				return calls, nil
			}
			_, _ = m.Do("k", read)
			tc.then(m, c)
			if _, err := m.Do("k", read); err != nil {
				t.Fatal(err)
			}
			if calls != tc.calls {
				t.Fatalf("calls = %d, want %d", calls, tc.calls)
			}
		})
	}
}

// Callers asking while a read is under way share its answer.
func TestSharesAReadUnderWay(t *testing.T) {
	m, _ := newCache()
	started, release := make(chan struct{}), make(chan struct{})
	calls := 0
	go func() {
		_, _ = m.Do("k", func() (any, error) {
			calls++
			close(started)
			<-release
			return "v", nil
		})
	}()
	<-started
	done := make(chan any)
	go func() {
		v, _ := m.Do("k", func() (any, error) { return "other", nil })
		done <- v
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	if v := <-done; v != "v" || calls != 1 {
		t.Fatalf("waiter got %v after %d reads, want the one read's answer", v, calls)
	}
}

// A failed read is shared with the callers waiting on it but not kept.
func TestDoesNotKeepErrors(t *testing.T) {
	m, _ := newCache()
	calls := 0
	fail := func() (any, error) {
		calls++
		return nil, context.DeadlineExceeded
	}
	if _, err := m.Do("k", fail); err == nil {
		t.Fatal("want the read's error")
	}
	if _, err := m.Do("k", fail); err == nil || calls != 2 {
		t.Fatalf("calls = %d, err = %v; want the failed read tried again", calls, err)
	}
}

// A read that panics still releases its waiters.
func TestReleasesWaitersOnPanic(t *testing.T) {
	m, _ := newCache()
	started, release := make(chan struct{}), make(chan struct{})
	go func() {
		defer func() { _ = recover() }()
		_, _ = m.Do("k", func() (any, error) {
			close(started)
			<-release
			panic("boom")
		})
	}()
	<-started
	done := make(chan error, 1)
	go func() {
		_, err := m.Do("k", func() (any, error) { return "fresh", nil })
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a waiter on a read that panicked got no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a waiter hung after the read panicked")
	}
}
