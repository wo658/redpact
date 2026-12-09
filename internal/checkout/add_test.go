package checkout

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

type fakeAdded struct {
	paths []string
	saves int
}

func (a *fakeAdded) LoadAdded() ([]string, error) { return slices.Clone(a.paths), nil }

func (a *fakeAdded) SaveAdded(paths []string) error {
	a.paths = slices.Clone(paths)
	a.saves++
	return nil
}

// A repository added by path shows before its first run, keeps showing
// after a restart and is kept once however often it is added.
func TestAdd(t *testing.T) {
	ctx := context.Background()
	git := &fakeGit{branches: map[string]string{"/wt/a": "main"}, roots: map[string]string{"/wt/a/sub": "/wt/a", "/wt/a": "/wt/a"}}
	added := &fakeAdded{}
	r := New(git, &fakeStore{}, fakeClock{})
	r.UseAdded(added)

	got, err := r.Add(ctx, "/wt/a/sub")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != evidence.CheckoutID("/wt/a") || got.Path != "/wt/a" || got.Repo != "/repo" || got.Branch != "main" || got.LastRunID != nil || !got.UpdatedAt.Equal(t0) {
		t.Fatalf("added = %+v, want the worktree root with no run", got)
	}
	if _, ok := r.Get(got.ID); !ok {
		t.Fatal("added checkout is not listed")
	}
	if _, err := r.Add(ctx, "/wt/a"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(added.paths, []string{"/wt/a"}) || added.saves != 1 {
		t.Fatalf("kept %v after %d saves, want /wt/a once", added.paths, added.saves)
	}

	restarted := New(git, &fakeStore{}, fakeClock{})
	restarted.UseAdded(added)
	restarted.Load(ctx, nil)
	if _, ok := restarted.Get(got.ID); !ok {
		t.Fatal("added checkout is lost after a restart")
	}
}

func TestAddRefuses(t *testing.T) {
	ctx := context.Background()
	git := &fakeGit{roots: map[string]string{}}
	r := New(git, &fakeStore{}, fakeClock{})
	r.UseAdded(&fakeAdded{})
	for _, dir := range []string{"relative/path", "", "/not/a/repo"} {
		if _, err := r.Add(ctx, dir); !errors.Is(err, ErrNotRepository) {
			t.Errorf("Add(%q) = %v, want ErrNotRepository", dir, err)
		}
	}
}

// Removing forgets an added worktree that no run named; one learned from
// runs stays, since a restart would bring it back.
func TestRemove(t *testing.T) {
	ctx := context.Background()
	git := &fakeGit{branches: map[string]string{}}
	added := &fakeAdded{}
	r := New(git, &fakeStore{}, fakeClock{})
	r.UseAdded(added)
	a, err := r.Add(ctx, "/wt/a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Add(ctx, "/wt/b")
	if err != nil {
		t.Fatal(err)
	}
	r.Note(ctx, run("r1", b.ID, "/wt/b", evidence.StatusQueued, time.Time{}))

	if err := r.Remove(b.ID); !errors.Is(err, ErrHasRuns) {
		t.Fatalf("Remove with runs = %v, want ErrHasRuns", err)
	}
	if err := r.Remove("cccccccccccc"); !errors.Is(err, ErrNotAdded) {
		t.Fatalf("Remove unknown = %v, want ErrNotAdded", err)
	}
	if err := r.Remove(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Get(a.ID); ok {
		t.Fatal("removed checkout is still listed")
	}
	if !slices.Equal(added.paths, []string{"/wt/b"}) {
		t.Fatalf("kept %v, want only /wt/b", added.paths)
	}
}

// A git that cannot run is still a refused add, and keeps its code, so the
// runtime can tell the person to install git rather than to move.
func TestAddKeepsAMissingGit(t *testing.T) {
	missing := &git.MissingError{Err: errors.New("no git on PATH")}
	r := New(&fakeGit{rootErr: missing}, &fakeStore{}, fakeClock{})
	_, err := r.Add(context.Background(), "/wt/a")
	var coded interface{ ErrorCode() string }
	if !errors.Is(err, ErrNotRepository) || !errors.As(err, &coded) || coded.ErrorCode() != "git_missing" {
		t.Fatalf("Add = %v, want ErrNotRepository that keeps git_missing", err)
	}
}
