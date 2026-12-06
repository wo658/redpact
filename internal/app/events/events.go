// Package events fans runtime events out to subscribers and keeps recent
// ones so clients can resume with Last-Event-ID (decision 0003).
package events

import (
	"sync"

	"github.com/wo658/redpact/internal/domain/evidence"
)

// subscriberBuffer is how many events a subscriber may fall behind before it
// is dropped; it then reconnects and resumes from the backlog.
const subscriberBuffer = 1024

// Entry is an event with its sequence number.
type Entry struct {
	ID    int
	Event evidence.Event
}

// Bus publishes events. The zero value is not usable; call NewBus.
type Bus struct {
	// Before, when set, sees every event ahead of the subscribers, so a
	// cache dropped there is gone before a client asks again. Set it
	// before the bus is used; it must not publish.
	Before func(evidence.Event)

	mu       sync.Mutex
	capacity int
	ring     []Entry
	next     int
	subs     map[*subscriber]struct{}
}

type subscriber struct {
	run string
	ch  chan Entry
}

// NewBus returns a bus that keeps the last capacity events.
func NewBus(capacity int) *Bus {
	return &Bus{capacity: capacity, next: 1, subs: map[*subscriber]struct{}{}}
}

// Publish numbers an event and sends it to every matching subscriber.
func (b *Bus) Publish(e evidence.Event) {
	if b.Before != nil {
		b.Before(e)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	entry := Entry{ID: b.next, Event: e}
	b.next++
	b.ring = append(b.ring, entry)
	if len(b.ring) > b.capacity {
		b.ring = b.ring[len(b.ring)-b.capacity:]
	}
	for s := range b.subs {
		if s.run != "" && s.run != e.RunID {
			continue
		}
		select {
		case s.ch <- entry:
		default:
			delete(b.subs, s)
			close(s.ch)
		}
	}
}

// Subscribe returns, when replay is set, the kept events after the given id,
// and a channel of later ones, both limited to run when it is not
// empty. The channel closes on cancel or when the subscriber falls too far
// behind.
func (b *Bus) Subscribe(after int, replay bool, run string) ([]Entry, <-chan Entry, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var backlog []Entry
	if replay {
		for _, e := range b.ring {
			if e.ID > after && (run == "" || e.Event.RunID == run) {
				backlog = append(backlog, e)
			}
		}
	}
	s := &subscriber{run: run, ch: make(chan Entry, subscriberBuffer)}
	b.subs[s] = struct{}{}
	cancel := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, ok := b.subs[s]; ok {
			delete(b.subs, s)
			close(s.ch)
		}
	}
	return backlog, s.ch, cancel
}
