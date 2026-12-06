package record

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
)

func TestRecover(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	store := newFakeStore()
	s := Service{Store: store, Clock: &fakeClock{now: now}}
	finished := evidence.Run{Info: evidence.Info{ID: "a", Status: evidence.Finished, Result: evidence.Passed}}
	running := evidence.Run{Info: evidence.Info{ID: "b", Status: evidence.Running}}
	queued := evidence.Run{Info: evidence.Info{ID: "c", Status: evidence.Queued}}

	got, err := s.Recover([]evidence.Run{finished, running, queued})
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	want := []evidence.Run{finished, evidence.Abandon(running, now), evidence.Abandon(queued, now)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("runs =\n%+v\nwant\n%+v", got, want)
	}
	if !reflect.DeepEqual(store.saved, want[1:]) {
		t.Fatalf("saved =\n%+v\nwant only the two abandoned runs", store.saved)
	}
}

func TestRecoverKeepsGoingWhenASaveFails(t *testing.T) {
	store := newFakeStore()
	store.failSave = errors.New("disk full")
	s := Service{Store: store, Clock: &fakeClock{now: time.Now()}}
	runs := []evidence.Run{
		{Info: evidence.Info{ID: "b", Status: evidence.Running}},
		{Info: evidence.Info{ID: "c", Status: evidence.Queued}},
	}
	got, err := s.Recover(runs)
	if err == nil {
		t.Fatal("want the save error reported")
	}
	if got[0].Status != evidence.Canceled || got[1].Status != evidence.Canceled {
		t.Fatalf("statuses = %s, %s; want both canceled even when saving fails", got[0].Status, got[1].Status)
	}
}
