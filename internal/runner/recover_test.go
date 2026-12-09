package runner

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

func TestRecover(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	store := newFakeStore()
	s := Recorder{Store: store, Clock: &fakeClock{now: now}}
	finished := evidence.Run{Info: evidence.Info{ID: "a", Status: evidence.StatusFinished, Result: evidence.ResultPassed}}
	running := evidence.Run{Info: evidence.Info{ID: "b", Status: evidence.StatusRunning}}
	queued := evidence.Run{Info: evidence.Info{ID: "c", Status: evidence.StatusQueued}}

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
	s := Recorder{Store: store, Clock: &fakeClock{now: time.Now()}}
	runs := []evidence.Run{
		{Info: evidence.Info{ID: "b", Status: evidence.StatusRunning}},
		{Info: evidence.Info{ID: "c", Status: evidence.StatusQueued}},
	}
	got, err := s.Recover(runs)
	if err == nil {
		t.Fatal("want the save error reported")
	}
	if got[0].Status != evidence.StatusCanceled || got[1].Status != evidence.StatusCanceled {
		t.Fatalf("statuses = %s, %s; want both canceled even when saving fails", got[0].Status, got[1].Status)
	}
}
