package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/diagram"
)

func TestDiagramRoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		project string
		// folder is where the files land under diagrams/.
		folder string
	}{
		{"a listed project", "community", "community"},
		{"a repository's own project", "a1c4e9f02b7d", "a1c4e9f02b7d"},
		{"a name that would leave the folder", "../x", "%2E.%2Fx"},
		{"a name with a leading dot", ".hidden", "%2Ehidden"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := New(t.TempDir())
			if _, found, err := s.LoadDiagram(tt.project); found || err != nil {
				t.Fatalf("LoadDiagram before any save = found %v, %v", found, err)
			}
			if _, err := s.DiagramPage(tt.project); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("DiagramPage before any save: error = %v, want fs.ErrNotExist", err)
			}
			page := []byte("<!doctype html><svg></svg>")
			d := diagram.Diagram{ProjectID: tt.project, UpdatedAt: at, Bytes: len(page)}
			if err := s.SaveDiagram(d, page); err != nil {
				t.Fatal(err)
			}
			got, found, err := s.LoadDiagram(tt.project)
			if err != nil || !found || got != d {
				t.Fatalf("LoadDiagram = %+v, %v, %v; want %+v", got, found, err, d)
			}
			kept, err := s.DiagramPage(tt.project)
			if err != nil || string(kept) != string(page) {
				t.Fatalf("DiagramPage = %q, %v", kept, err)
			}
			if _, err := os.Stat(filepath.Join(s.Dir, "diagrams", tt.folder, "diagram.html")); err != nil {
				t.Fatalf("the page is not where decision 0022 keeps it: %v", err)
			}
		})
	}
}

func TestSaveDiagramRefusesNoProject(t *testing.T) {
	s := New(t.TempDir())
	if err := s.SaveDiagram(diagram.Diagram{}, []byte("x")); err == nil {
		t.Fatal("SaveDiagram without a project saved it")
	}
}
