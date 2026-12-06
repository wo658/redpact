package store

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
)

func TestListRoundTrip(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.LoadList("community"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("LoadList before any save: %v, want fs.ErrNotExist", err)
	}
	if names, err := s.ListNames(); err != nil || len(names) != 0 {
		t.Fatalf("ListNames on an empty folder = %v, %v", names, err)
	}
	for _, name := range []string{"community", "demo"} {
		if err := s.SaveList(name, []byte(`{"name":"`+name+`"}`)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.LoadList("community")
	if err != nil || string(got) != `{"name":"community"}` {
		t.Fatalf("LoadList = %s, %v", got, err)
	}
	names, err := s.ListNames()
	if err != nil || !slices.Equal(names, []string{"community", "demo"}) {
		t.Fatalf("ListNames = %v, %v", names, err)
	}
	if want := filepath.Join(s.Dir, "stacks", "demo.json"); s.ListPath("demo") != want {
		t.Fatalf("ListPath = %s, want %s", s.ListPath("demo"), want)
	}
	if err := s.SaveListCheck("demo", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if got, err := s.LoadListCheck("demo"); err != nil || string(got) != "{}" {
		t.Fatalf("LoadListCheck = %s, %v", got, err)
	}
}

func TestListRejectsNamesThatLeaveTheFolder(t *testing.T) {
	s := New(t.TempDir())
	for _, name := range []string{"../x", "a/b", "", "UP"} {
		if err := s.SaveList(name, []byte("{}")); err == nil {
			t.Errorf("SaveList(%q) succeeded", name)
		}
	}
}
