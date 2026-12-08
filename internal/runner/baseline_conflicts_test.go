package runner

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestConflicts(t *testing.T) {
	ref := Ref{Repo: "/repo", Branch: "main", Commit: "c1", Tree: "t1"}
	broken := errors.New("git too old")
	tests := []struct {
		name       string
		git        *fakeBaselineGit
		ref        Ref
		want       []string
		wantMerges []string
		wantErr    error
	}{
		{
			name:       "a feature worktree that conflicts",
			git:        &fakeBaselineGit{conflicts: []string{"a.txt"}},
			ref:        ref,
			want:       []string{"a.txt"},
			wantMerges: []string{"/wt c1 HEAD"},
		},
		{
			name:       "a feature worktree that merges cleanly",
			git:        &fakeBaselineGit{},
			ref:        ref,
			wantMerges: []string{"/wt c1 HEAD"},
		},
		{name: "the base branch's own checkout is not checked", git: &fakeBaselineGit{branch: "main", conflicts: []string{"a.txt"}}, ref: ref},
		{name: "a repository without a base branch is not checked", git: &fakeBaselineGit{conflicts: []string{"a.txt"}}, ref: Ref{}},
		{name: "a merge that cannot be previewed", git: &fakeBaselineGit{mergeErr: broken}, ref: ref, wantMerges: []string{"/wt c1 HEAD"}, wantErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewBaseline(tt.git, &fakeRunner{}, "/home/state/base").Conflicts(context.Background(), "/wt", tt.ref)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Conflicts = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(tt.git.merges, tt.wantMerges) {
				t.Fatalf("merges previewed = %v, want %v", tt.git.merges, tt.wantMerges)
			}
		})
	}
}
