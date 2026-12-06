package events

import (
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
)

func ev(run string) evidence.Event { return evidence.Event{Type: evidence.TestLog, RunID: run} }

func ids(entries []Entry) []int {
	var out []int
	for _, e := range entries {
		out = append(out, e.ID)
	}
	return out
}

func TestBacklog(t *testing.T) {
	b := NewBus(3)
	for _, run := range []string{"a", "b", "a", "a"} {
		b.Publish(ev(run))
	}
	tests := []struct {
		name   string
		after  int
		replay bool
		run    string
		want   []int
	}{
		{name: "live only", want: nil},
		{name: "live only ignores after", after: 3, want: nil},
		{name: "everything kept", replay: true, want: []int{2, 3, 4}},
		{name: "after an id", after: 3, replay: true, want: []int{4}},
		{name: "after the last id", after: 4, replay: true, want: nil},
		{name: "filtered by run", replay: true, run: "a", want: []int{3, 4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backlog, _, cancel := b.Subscribe(tt.after, tt.replay, tt.run)
			defer cancel()
			if got := ids(backlog); !equal(got, tt.want) {
				t.Fatalf("backlog ids = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLive(t *testing.T) {
	b := NewBus(10)
	_, live, cancel := b.Subscribe(0, false, "a")
	b.Publish(ev("b"))
	b.Publish(ev("a"))
	select {
	case e := <-live:
		if e.ID != 2 || e.Event.RunID != "a" {
			t.Fatalf("got %+v, want event 2 of run a", e)
		}
	case <-time.After(time.Second):
		t.Fatal("no live event")
	}
	cancel()
	if _, ok := <-live; ok {
		t.Fatal("channel still open after cancel")
	}
	b.Publish(ev("a")) // must not block or panic after cancel
}

func TestSlowSubscriberIsDropped(t *testing.T) {
	b := NewBus(10)
	_, live, cancel := b.Subscribe(0, false, "")
	defer cancel()
	for range subscriberBuffer + 10 {
		b.Publish(ev("a"))
	}
	n := 0
	for range live {
		n++
	}
	if n != subscriberBuffer {
		t.Fatalf("received %d events before the drop, want %d", n, subscriberBuffer)
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Before sees each event ahead of every subscriber, so what a subscriber
// asks for next already reflects it.
func TestBeforeRunsAheadOfSubscribers(t *testing.T) {
	b := NewBus(10)
	var seen []evidence.EventType
	b.Before = func(e evidence.Event) { seen = append(seen, e.Type) }
	_, ch, cancel := b.Subscribe(0, false, "")
	defer cancel()

	b.Publish(evidence.Event{Type: evidence.RunFinished})
	select {
	case got := <-ch:
		if len(seen) != 1 || seen[0] != got.Event.Type {
			t.Fatalf("before saw %v when the subscriber got %s, want it first", seen, got.Event.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}
}
