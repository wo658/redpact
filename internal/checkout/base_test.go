package checkout

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// fakeBases keeps the chosen base of each main worktree and makes Base on
// fakeBoardGit follow it, as git does.
type fakeBases struct {
	board    *fakeBoardGit
	inferred map[string]string
	chosen   map[string]string
	branches []string
}

func (f *fakeBases) ChosenBase(_ context.Context, dir string) (string, error) {
	return f.chosen[dir], nil
}

func (f *fakeBases) SetBase(_ context.Context, dir, branch string) error {
	if branch == "" {
		delete(f.chosen, dir)
		f.board.bases[dir] = f.inferred[dir]
		return nil
	}
	f.chosen[dir] = branch
	f.board.bases[dir] = branch
	return nil
}

func (f *fakeBases) Branches(context.Context, string) ([]string, error) {
	return f.branches, nil
}

func TestBaseChoice(t *testing.T) {
	ctx := context.Background()
	branches := []string{"develop", "feature", "main", "origin/develop"}
	tests := []struct {
		name string
		// set is the branch picked before reading; "-" reads only.
		set     string
		want    BaseChoice
		wantErr error
	}{
		{name: "inferred", set: "-", want: BaseChoice{RepoID: "r1", Base: "main", Branches: branches}},
		{name: "chosen", set: "develop", want: BaseChoice{RepoID: "r1", Base: "develop", Chosen: true, Branches: branches}},
		{name: "chosen remote branch", set: "origin/develop", want: BaseChoice{RepoID: "r1", Base: "origin/develop", Chosen: true, Branches: branches}},
		{name: "cleared", set: "", want: BaseChoice{RepoID: "r1", Base: "main", Branches: branches}},
		{name: "unknown branch", set: "nope", wantErr: ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, fg := newService()
			bases := &fakeBases{board: fg, inferred: map[string]string{"/r1": "main"}, chosen: map[string]string{"/r1": "feature"}, branches: branches}
			fg.bases["/r1"] = "feature"
			s.Bases = bases
			var got BaseChoice
			var err error
			if tt.set == "-" {
				delete(bases.chosen, "/r1")
				fg.bases["/r1"] = "main"
				got, err = s.Base(ctx, "r1")
			} else {
				got, err = s.SetBase(ctx, "r1", tt.set)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if bases.chosen["/r1"] != "feature" {
					t.Fatalf("a refused choice changed the base to %q", bases.chosen["/r1"])
				}
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("choice = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// A chosen branch that is gone stays the base: Redpact never swaps a
// person's choice for a guess.
func TestBaseChoiceGone(t *testing.T) {
	s, fg := newService()
	fg.bases["/r1"] = "release"
	s.Bases = &fakeBases{board: fg, chosen: map[string]string{"/r1": "release"}, branches: []string{"main"}}
	got, err := s.Base(context.Background(), "r1")
	if err != nil || got.Base != "release" || !got.Chosen {
		t.Fatalf("choice = %+v, %v; want the gone release, chosen", got, err)
	}
}

func TestBaseChoiceUnknownRepo(t *testing.T) {
	s, fg := newService()
	s.Bases = &fakeBases{board: fg, chosen: map[string]string{}}
	if _, err := s.Base(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
	if _, err := s.SetBase(context.Background(), "nope", "main"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("set err = %v, want not found", err)
	}
}
