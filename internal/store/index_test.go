package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func runIDs(runs []evidence.Run) []string {
	ids := []string{}
	for _, b := range runs {
		ids = append(ids, b.ID)
	}
	return ids
}

func saveAll(t *testing.T, s interface{ SaveRun(evidence.Run) error }, runs ...evidence.Run) {
	t.Helper()
	for _, r := range runs {
		if err := s.SaveRun(r); err != nil {
			t.Fatal(err)
		}
	}
}

func run(id, checkout string, status evidence.Status) evidence.Run {
	return evidence.Run{
		Info:  evidence.Info{ID: id, CheckoutID: checkout, Status: status},
		Tests: []evidence.Test{{Name: "unit"}},
	}
}

func TestIndexLatest(t *testing.T) {
	s := New(t.TempDir())
	saveAll(t, s,
		run("20261201-000000-aaaaaa", "a", evidence.StatusFinished),
		run("20261203-000000-cccccc", "b", evidence.StatusFinished),
		run("20261202-000000-bbbbbb", "a", evidence.StatusFinished),
	)
	x := NewIndex(s)
	if _, err := x.Load(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		checkout string
		limit    int
		want     []string
	}{
		{want: []string{"20261203-000000-cccccc", "20261202-000000-bbbbbb", "20261201-000000-aaaaaa"}},
		{limit: 2, want: []string{"20261203-000000-cccccc", "20261202-000000-bbbbbb"}},
		{checkout: "a", want: []string{"20261202-000000-bbbbbb", "20261201-000000-aaaaaa"}},
		{checkout: "a", limit: 1, want: []string{"20261202-000000-bbbbbb"}},
		{checkout: "z", want: []string{}},
	}
	for _, tt := range tests {
		got := x.Latest(tt.checkout, tt.limit)
		if ids := runIDs(got); !reflect.DeepEqual(ids, tt.want) {
			t.Errorf("Latest(%q, %d) = %v, want %v", tt.checkout, tt.limit, ids, tt.want)
		}
	}
	// Listing reads memory, not the records.
	if err := os.RemoveAll(filepath.Join(s.Dir, "runs", "20261203-000000-cccccc")); err != nil {
		t.Fatal(err)
	}
	if ids := runIDs(x.Latest("", 1)); !reflect.DeepEqual(ids, []string{"20261203-000000-cccccc"}) {
		t.Fatalf("Briefs after the record went = %v, want it still listed until the next load", ids)
	}
}

func TestIndexSaveRun(t *testing.T) {
	s := New(t.TempDir())
	x := NewIndex(s)
	if _, err := x.Load(); err != nil {
		t.Fatal(err)
	}
	saveAll(t, x,
		run("20261202-000000-bbbbbb", "a", evidence.StatusQueued),
		run("20261201-000000-aaaaaa", "a", evidence.StatusFinished),
		run("20261203-000000-cccccc", "a", evidence.StatusQueued),
		run("20261202-000000-bbbbbb", "a", evidence.StatusFinished),
	)
	got := x.Latest("", 0)
	if ids := runIDs(got); !reflect.DeepEqual(ids, []string{"20261203-000000-cccccc", "20261202-000000-bbbbbb", "20261201-000000-aaaaaa"}) {
		t.Fatalf("ids = %v, want each run once, newest first", ids)
	}
	if got[1].Status != evidence.StatusFinished {
		t.Fatalf("status of the saved-again run = %q, want finished", got[1].Status)
	}
	if err := x.SaveRun(run("bad", "a", evidence.StatusQueued)); err == nil {
		t.Fatal("SaveRun accepted an invalid id")
	}
	if n := len(x.Latest("", 0)); n != 3 {
		t.Fatalf("%d runs listed after a failed save, want 3", n)
	}
	if _, err := x.LoadRun("20261202-000000-bbbbbb"); err != nil {
		t.Fatalf("the record was not written through: %v", err)
	}
}

// The index lives in memory and is rebuilt from run.json on each start, so
// a runtime that died between saves leaves nothing stale behind.
func TestIndexRebuildsFromRecords(t *testing.T) {
	dir := t.TempDir()
	old := NewIndex(New(dir))
	if _, err := old.Load(); err != nil {
		t.Fatal(err)
	}
	saveAll(t, old, run("20261201-000000-aaaaaa", "a", evidence.StatusRunning))
	// Written without the index, as by another runtime that then crashed.
	saveAll(t, New(dir),
		run("20261201-000000-aaaaaa", "a", evidence.StatusCanceled),
		run("20261202-000000-bbbbbb", "b", evidence.StatusRunning),
	)
	if ids := runIDs(old.Latest("", 0)); len(ids) != 1 {
		t.Fatalf("the old index changed by itself: %v", ids)
	}

	x := NewIndex(New(dir))
	runs, err := x.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].ID != "20261202-000000-bbbbbb" || runs[0].Tests[0].Name != "unit" {
		t.Fatalf("Load returned %+v, want both records with their tests, newest first", runs)
	}
	got := x.Latest("", 0)
	want := []evidence.Status{evidence.StatusRunning, evidence.StatusCanceled}
	if ids := runIDs(got); len(got) != 2 || got[0].Status != want[0] || got[1].Status != want[1] {
		t.Fatalf("rebuilt index = %v %+v, want the records' current status %v", ids, got, want)
	}
}

// A run the index holds is answered from memory; one it does not know is
// still read from its record.
func TestIndexLoadRun(t *testing.T) {
	s := New(t.TempDir())
	saveAll(t, s, run("20261201-000000-aaaaaa", "a", evidence.StatusFinished))
	x := NewIndex(s)
	if _, err := x.Load(); err != nil {
		t.Fatal(err)
	}
	saveAll(t, s, run("20261202-000000-bbbbbb", "a", evidence.StatusFinished))
	if err := os.Remove(filepath.Join(s.Dir, "runs", "20261201-000000-aaaaaa", "run.json")); err != nil {
		t.Fatal(err)
	}
	got, err := x.LoadRun("20261201-000000-aaaaaa")
	if err != nil || got.CheckoutID != "a" || len(got.Tests) != 1 {
		t.Fatalf("an indexed run = %+v, %v; want it from memory", got, err)
	}
	if got, err := x.LoadRun("20261202-000000-bbbbbb"); err != nil || got.ID != "20261202-000000-bbbbbb" {
		t.Fatalf("a run saved past the index = %+v, %v; want its record", got, err)
	}
	if _, err := x.LoadRun("20261203-000000-cccccc"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("an unknown run: %v, want not exist", err)
	}
}
