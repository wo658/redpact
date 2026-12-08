package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/infra/git"
)

func TestChangeEvent(t *testing.T) {
	at := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		change git.StateChange
		want   evidence.Event
	}{
		{"one worktree", git.StateChange{Repo: "/r", Worktree: "/r/wt"}, evidence.Event{Type: evidence.CheckoutChanged, At: at, CheckoutID: evidence.CheckoutID("/r/wt")}},
		{"the main worktree", git.StateChange{Repo: "/r", Worktree: "/r"}, evidence.Event{Type: evidence.CheckoutChanged, At: at, CheckoutID: evidence.CheckoutID("/r")}},
		{"the whole repository", git.StateChange{Repo: "/r"}, evidence.Event{Type: evidence.CheckoutChanged, At: at}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := changeEvent(tc.change, at); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("event = %+v, want %+v", got, tc.want)
			}
		})
	}
}
