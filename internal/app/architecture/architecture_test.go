package architecture

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/diagram"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
)

type fakeGit struct{}

func (fakeGit) Checkout(_ context.Context, dir string) (string, string, error) {
	switch dir {
	case "/src/channel-api/wt", "/src/channel-api":
		return "/src/channel-api", "feature", nil
	case "/src/solo":
		return "/src/solo", "main", nil
	}
	return "", "", errors.New("not a git repository")
}

type memStore struct {
	records map[string]diagram.Diagram
	pages   map[string][]byte
}

func (m *memStore) SaveDiagram(d diagram.Diagram, page []byte) error {
	m.records[d.ProjectID], m.pages[d.ProjectID] = d, page
	return nil
}

func (m *memStore) LoadDiagram(id string) (diagram.Diagram, bool, error) {
	d, ok := m.records[id]
	return d, ok, nil
}

func (m *memStore) DiagramPage(id string) ([]byte, error) {
	p, ok := m.pages[id]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return p, nil
}

type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time { return c.at }

type events []evidence.Event

func (e *events) Publish(ev evidence.Event) { *e = append(*e, ev) }

func newService() (*Service, *memStore, *events) {
	st := &memStore{records: map[string]diagram.Diagram{}, pages: map[string][]byte{}}
	ev := &events{}
	s := New(Deps{
		Git: fakeGit{},
		ProjectOf: func(_ context.Context, repo string) string {
			if repo == "/src/channel-api" {
				return "community"
			}
			return ""
		},
		Store:  st,
		Clock:  fixedClock{at: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)},
		Events: ev,
	})
	return s, st, ev
}

func TestSubmit(t *testing.T) {
	page := []byte("<!doctype html><svg></svg>")
	tests := []struct {
		name        string
		dir         string
		page        []byte
		wantProject string
		wantErr     error
	}{
		{"a worktree of a listed repository", "/src/channel-api/wt", page, "community", nil},
		{"a repository in no list is its own project", "/src/solo", page, ident.Repo("/src/solo"), nil},
		{"a folder outside git", "/tmp/x", page, "", ErrNoWorktree},
		{"an empty page", "/src/solo", []byte("  "), "", diagram.ErrEmpty},
		{"a page over the limit", "/src/solo", bytes.Repeat([]byte("a"), diagram.MaxBytes+1), "", diagram.ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, st, ev := newService()
			d, err := s.Submit(context.Background(), tt.dir, tt.page)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Submit error = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				if len(st.records) != 0 || len(*ev) != 0 {
					t.Fatalf("a refused page was kept (%v) or announced (%v)", st.records, *ev)
				}
				return
			}
			if d.ProjectID != tt.wantProject || d.Bytes != len(tt.page) || d.UpdatedAt.IsZero() {
				t.Fatalf("Submit = %+v, want project %q", d, tt.wantProject)
			}
			if string(st.pages[tt.wantProject]) != string(tt.page) {
				t.Fatalf("kept page %q", st.pages[tt.wantProject])
			}
			want := evidence.Event{Type: evidence.DiagramUpdated, At: d.UpdatedAt, ProjectID: tt.wantProject}
			if len(*ev) != 1 || (*ev)[0].Type != want.Type || (*ev)[0].ProjectID != want.ProjectID || !(*ev)[0].At.Equal(want.At) {
				t.Fatalf("events = %+v, want one %+v", *ev, want)
			}
		})
	}
}

func TestGetAndPage(t *testing.T) {
	s, _, _ := newService()
	if _, err := s.Get("community"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get before any page: error = %v, want ErrNotFound", err)
	}
	if _, err := s.Page("community"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Page before any page: error = %v, want ErrNotFound", err)
	}
	kept, err := s.Submit(context.Background(), "/src/channel-api", []byte("<p>v1</p>"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("community")
	if err != nil || got != kept {
		t.Fatalf("Get = %+v, %v; want %+v", got, err, kept)
	}
	page, err := s.Page("community")
	if err != nil || string(page) != "<p>v1</p>" {
		t.Fatalf("Page = %q, %v", page, err)
	}
}
