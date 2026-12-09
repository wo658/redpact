package runner

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

const scopedSettings = `{"tests": {
  "unit": {"mode": "in-process", "command": "go test ./...", "paths": ["**/*.go"]},
  "web": {"mode": "in-process", "command": "npm run check", "changeCommand": "npx vitest --changed", "paths": ["web/**"]}
}, "default": ["unit", "web"]}`

type fakeChanges struct {
	base  string
	files []string
	err   error
}

func (c fakeChanges) Changes(context.Context, string) (string, []string, error) {
	return c.base, c.files, c.err
}

func TestCheckSelectsByScope(t *testing.T) {
	tests := []struct {
		name          string
		scope         config.Scope
		names         []string
		changes       Changes
		wantScope     config.Scope
		wantEscalated config.Escalation
		wantTests     []string
		wantCommands  []string
		wantSkipped   []config.Skip
		wantWarning   bool
	}{
		{
			name:         "change runs what the files touch",
			scope:        config.ScopeChange,
			changes:      fakeChanges{base: "b4se", files: []string{"web/App.tsx"}},
			wantScope:    config.ScopeChange,
			wantTests:    []string{"web"},
			wantCommands: []string{"npx vitest --changed"},
			wantSkipped:  []config.Skip{{Name: "unit", Reason: config.Unaffected}},
		},
		{
			name:         "the zero scope is full",
			changes:      fakeChanges{base: "b4se", files: []string{"web/App.tsx"}},
			wantScope:    config.ScopeFull,
			wantTests:    []string{"unit", "web"},
			wantCommands: []string{"go test ./...", "npm run check"},
		},
		{
			name:          "no changes port runs everything",
			scope:         config.ScopeChange,
			wantScope:     config.ScopeFull,
			wantEscalated: config.EscalationNoBase,
			wantTests:     []string{"unit", "web"},
			wantCommands:  []string{"go test ./...", "npm run check"},
		},
		{
			name:          "a git failure runs everything and says so",
			scope:         config.ScopeChange,
			changes:       fakeChanges{err: errors.New("broken")},
			wantScope:     config.ScopeFull,
			wantEscalated: config.EscalationNoBase,
			wantTests:     []string{"unit", "web"},
			wantCommands:  []string{"go test ./...", "npm run check"},
			wantWarning:   true,
		},
		{
			name:         "names",
			scope:        config.ScopeChange,
			names:        []string{"web"},
			changes:      fakeChanges{base: "b4se"},
			wantScope:    config.ScopeNamed,
			wantTests:    []string{"web"},
			wantCommands: []string{"npm run check"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Service{
				Worktree: fakeWorktree{root: root},
				Files:    fakeFiles{root + "/" + config.SettingsFile: []byte(scopedSettings)},
				Executor: &fakeExecutor{t: t},
				Changes:  tt.changes,
			}
			plan, err := s.Check(context.Background(), Request{Dir: root, Names: tt.names, Scope: tt.scope})
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			var gotTests, gotCommands []string
			for _, d := range plan.Tests {
				gotTests = append(gotTests, d.Name)
				gotCommands = append(gotCommands, d.Command)
			}
			if plan.Scope != tt.wantScope || plan.Escalated != tt.wantEscalated {
				t.Fatalf("scope = %q escalated %q, want %q escalated %q", plan.Scope, plan.Escalated, tt.wantScope, tt.wantEscalated)
			}
			if !reflect.DeepEqual(gotTests, tt.wantTests) || !reflect.DeepEqual(gotCommands, tt.wantCommands) {
				t.Fatalf("tests = %v %v, want %v %v", gotTests, gotCommands, tt.wantTests, tt.wantCommands)
			}
			if !reflect.DeepEqual(plan.Skipped, tt.wantSkipped) {
				t.Fatalf("skipped = %v, want %v", plan.Skipped, tt.wantSkipped)
			}
			if (len(plan.Warnings) > 0) != tt.wantWarning {
				t.Fatalf("warnings = %v, want some: %v", plan.Warnings, tt.wantWarning)
			}
		})
	}
}

func TestTestMarksPartialRuns(t *testing.T) {
	s := Service{
		Worktree: fakeWorktree{root: root},
		Files:    fakeFiles{root + "/" + config.SettingsFile: []byte(scopedSettings)},
		Executor: &fakeExecutor{t: t, run: func(string, string, io.Writer) int { return 0 }},
		Changes:  fakeChanges{base: "b4se", files: []string{"web/App.tsx"}},
	}
	got, err := s.Test(context.Background(), Request{Dir: root, Scope: config.ScopeChange})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	want := evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonPartial}}
	if !reflect.DeepEqual(got.Verdict, want) {
		t.Fatalf("verdict = %+v, want %+v", got.Verdict, want)
	}
	got, err = s.Test(context.Background(), Request{Dir: root, Scope: config.ScopeFull})
	if err != nil || got.Verdict.State != evidence.StateReady {
		t.Fatalf("full verdict = %+v %v, want ready", got.Verdict, err)
	}
}

func TestRunGivesCommandsTheScope(t *testing.T) {
	files := fakeFiles{root + "/" + config.SettingsFile: []byte(unitSettings)}
	exec := &envExecutor{files: files}
	s := Service{Worktree: fakeWorktree{root: root}, Files: files, Executor: exec}
	plan, err := s.Check(context.Background(), Request{Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	// The project's own env.set cannot replace Redpact's variables.
	plan.Tests[0].Env.Set = map[string]string{"REDPACT_SCOPE": "mine"}
	vars := Vars(config.ScopeChange, "b4se", "/data/runs/x/changed.txt")
	s.Run(context.Background(), root, plan.Tests, []string{"PATH=/bin"}, vars, nil)
	want := []string{"PATH=/bin", "REDPACT_SCOPE=change", "REDPACT_BASE=b4se", "REDPACT_CHANGED_FILES=/data/runs/x/changed.txt"}
	if !reflect.DeepEqual(exec.env, want) {
		t.Fatalf("env = %v, want %v", exec.env, want)
	}
}

func TestResume(t *testing.T) {
	s := Service{
		Worktree: fakeWorktree{root: root},
		Files:    fakeFiles{root + "/" + config.SettingsFile: []byte(scopedSettings)},
		Executor: &fakeExecutor{t: t},
		Changes:  fakeChanges{base: "b4se", files: []string{"go.mod"}},
	}
	ctx := context.Background()

	plan, err := s.Resume(ctx, root, []Pick{{Name: "web", Narrowed: true}, {Name: "unit"}})
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	var got []string
	for _, d := range plan.Tests {
		got = append(got, d.Name+": "+d.Command)
	}
	want := []string{"web: npx vitest --changed", "unit: go test ./..."}
	if !reflect.DeepEqual(got, want) || plan.MergeBase != "b4se" || !reflect.DeepEqual(plan.Changed, []string{"go.mod"}) {
		t.Fatalf("plan = %v base %q changed %v, want %v", got, plan.MergeBase, plan.Changed, want)
	}

	// A change run that skipped everything resumes to nothing, never to the
	// default list.
	plan, err = s.Resume(ctx, root, nil)
	if err != nil || len(plan.Tests) != 0 {
		t.Fatalf("Resume(nothing) = %+v %v, want no tests", plan.Tests, err)
	}

	// Settings that lost a queued test, or its change command, fail.
	for _, picks := range [][]Pick{{{Name: "e2e"}}, {{Name: "unit", Narrowed: true}}} {
		_, err := s.Resume(ctx, root, picks)
		var rerr *Error
		if !errors.As(err, &rerr) || rerr.Code != NoTestsMatched {
			t.Fatalf("Resume(%v) err = %v, want %s", picks, err, NoTestsMatched)
		}
	}
}
