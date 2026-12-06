package record

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/app/baseline"
	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/verdict"
)

// A run previews the merge into the base commit it started with; a conflict
// blocks even when every command passed (decision 0014).
func TestTestRecordsConflicts(t *testing.T) {
	ref := baseline.Ref{Repo: "/main", Branch: "main", Commit: "b1b1b1b1b1", Tree: "base-tree"}
	same := []sourceState{{commit: "c1", tree: "t1"}, {commit: "c1", tree: "t1"}}
	tests := []struct {
		name         string
		states       []sourceState
		base         *fakeBaseline
		want         []string
		wantVerdict  evidence.Verdict
		wantWarnings []string
	}{
		{
			name:        "a conflict blocks a passing run",
			states:      same,
			base:        &fakeBaseline{ref: ref, conflicts: []string{"a.txt", "dir/b.txt"}},
			want:        []string{"a.txt", "dir/b.txt"},
			wantVerdict: evidence.Verdict{State: verdict.Blocked, Reasons: []verdict.Reason{verdict.Conflict}},
		},
		{
			name:        "a clean merge leaves the run ready",
			states:      same,
			base:        &fakeBaseline{ref: ref},
			wantVerdict: evidence.Verdict{State: verdict.Ready, Reasons: []verdict.Reason{}},
		},
		{
			name:         "a merge that cannot be previewed only warns",
			states:       same,
			base:         &fakeBaseline{ref: ref, conflictErr: errors.New("git too old")},
			wantVerdict:  evidence.Verdict{State: verdict.Ready, Reasons: []verdict.Reason{}},
			wantWarnings: []string{"cannot preview the merge into main: git too old"},
		},
		{
			name:        "code that changed under the run proves nothing, conflict or not",
			states:      []sourceState{{commit: "c1", tree: "t1"}, {commit: "c2", tree: "t2"}},
			base:        &fakeBaseline{ref: ref, conflicts: []string{"a.txt"}},
			want:        []string{"a.txt"},
			wantVerdict: evidence.Verdict{State: verdict.Unverified, Reasons: []verdict.Reason{verdict.SourceChanged}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.files.write(root+"/"+runner.SettingsPath, []byte(`{"tests": {"lint": {"mode": "in-process", "command": "lint-cmd"}}}`))
			h.worktree.states = tt.states
			h.service.Base = tt.base
			run, err := h.service.Test(context.Background(), Request{Dir: root})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			if !reflect.DeepEqual(run.Conflicts, tt.want) {
				t.Fatalf("conflicts = %v, want %v", run.Conflicts, tt.want)
			}
			if !reflect.DeepEqual(run.Verdict, tt.wantVerdict) || run.Result != evidence.Passed {
				t.Fatalf("verdict = %+v, result %q; want %+v and passed", run.Verdict, run.Result, tt.wantVerdict)
			}
			if !reflect.DeepEqual(run.Warnings, tt.wantWarnings) {
				t.Fatalf("warnings = %q, want %q", run.Warnings, tt.wantWarnings)
			}
			if saved := h.store.saved[len(h.store.saved)-1]; !reflect.DeepEqual(saved.Conflicts, tt.want) {
				t.Fatalf("saved conflicts = %v, want %v", saved.Conflicts, tt.want)
			}
			if !reflect.DeepEqual(tt.base.merged, []baseline.Ref{ref}) {
				t.Fatalf("merges previewed against %v, want %v once", tt.base.merged, ref)
			}
		})
	}
}
