package config

import (
	"errors"
	"reflect"
	"testing"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern string
		path    string
		want    bool
	}{
		{pattern: "go.mod", path: "go.mod", want: true},
		{pattern: "go.mod", path: "tools/go.mod", want: false},
		{pattern: "*.go", path: "main.go", want: true},
		{pattern: "*.go", path: "cmd/main.go", want: false},
		{pattern: "**/*.go", path: "main.go", want: true},
		{pattern: "**/*.go", path: "internal/app/run.go", want: true},
		{pattern: "web/**", path: "web/src/App.tsx", want: true},
		{pattern: "web/**", path: "web", want: false},
		{pattern: "web/**", path: "webby/a.ts", want: false},
		{pattern: "src/**/test/*.kt", path: "src/test/A.kt", want: true},
		{pattern: "src/**/test/*.kt", path: "src/a/b/test/A.kt", want: true},
		{pattern: "src/**/test/*.kt", path: "src/a/b/main/A.kt", want: false},
		{pattern: "**", path: "anything/at/all", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.pattern+" "+tt.path, func(t *testing.T) {
			if got := Match(tt.pattern, tt.path); got != tt.want {
				t.Fatalf("Match(%q, %q) = %v, want %v", tt.pattern, tt.path, got, tt.want)
			}
		})
	}
}

func TestValidPattern(t *testing.T) {
	tests := []struct {
		pattern string
		want    bool
	}{
		{pattern: "**/*.go", want: true},
		{pattern: "web/**", want: true},
		{pattern: "", want: false},
		{pattern: "/abs/*.go", want: false},
		{pattern: "../up/*.go", want: false},
		{pattern: "a/./b", want: false},
		{pattern: "a//b", want: false},
		{pattern: `src\main`, want: false},
		{pattern: "[", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			if got := ValidPattern(tt.pattern); got != tt.want {
				t.Fatalf("ValidPattern(%q) = %v, want %v", tt.pattern, got, tt.want)
			}
		})
	}
}

func TestSelect(t *testing.T) {
	defs := map[string]Def{
		"unit": {Name: "unit", Mode: ModeInProcess, Command: "go test ./...", Paths: []string{"**/*.go", "go.mod"}},
		"web": {Name: "web", Mode: ModeInProcess, Command: "npm run check", Paths: []string{"web/**"},
			ChangeCommand: "npx vitest --changed $REDPACT_BASE"},
		"lint":  {Name: "lint", Mode: ModeInProcess, Command: "golangci-lint run"},
		"extra": {Name: "extra", Mode: ModeInProcess, Command: "make extra", Paths: []string{"docs/**"}},
	}
	defaults := []string{"unit", "web", "lint"}
	known := func(files ...string) Changes { return Changes{Base: "abc", Files: files} }

	type ran struct {
		Name     string
		Command  string
		Narrowed bool
	}
	tests := []struct {
		name          string
		asked         Scope
		names         []string
		changes       Changes
		wantScope     Scope
		wantEscalated Escalation
		wantRan       []ran
		wantSkipped   []Skip
		wantErr       error
	}{
		{
			name:      "change runs the tests the files touch and narrows where it can",
			asked:     ScopeChange,
			changes:   known("web/src/App.tsx"),
			wantScope: ScopeChange,
			wantRan: []ran{
				{Name: "web", Command: "npx vitest --changed $REDPACT_BASE", Narrowed: true},
				{Name: "lint", Command: "golangci-lint run"},
			},
			wantSkipped: []Skip{{Name: "unit", Reason: Unaffected}},
		},
		{
			name:      "a test without paths always runs",
			asked:     ScopeChange,
			changes:   known("internal/app/run.go"),
			wantScope: ScopeChange,
			wantRan: []ran{
				{Name: "unit", Command: "go test ./..."},
				{Name: "lint", Command: "golangci-lint run"},
			},
			wantSkipped: []Skip{{Name: "web", Reason: Unaffected}},
		},
		{
			name:      "no changed files skips every test with paths",
			asked:     ScopeChange,
			changes:   known(),
			wantScope: ScopeChange,
			wantRan:   []ran{{Name: "lint", Command: "golangci-lint run"}},
			wantSkipped: []Skip{
				{Name: "unit", Reason: Unaffected},
				{Name: "web", Reason: Unaffected},
			},
		},
		{
			name:      "a file only a non-default test claims is not unmatched, and the run names that test",
			asked:     ScopeChange,
			changes:   known("docs/guide.md"),
			wantScope: ScopeChange,
			wantRan:   []ran{{Name: "lint", Command: "golangci-lint run"}},
			wantSkipped: []Skip{
				{Name: "unit", Reason: Unaffected},
				{Name: "web", Reason: Unaffected},
				{Name: "extra", Reason: NotDefault},
			},
		},
		{
			name:      "a full run names the non-default test the changes touch",
			asked:     ScopeFull,
			changes:   known("docs/guide.md"),
			wantScope: ScopeFull,
			wantRan: []ran{
				{Name: "unit", Command: "go test ./..."},
				{Name: "web", Command: "npm run check"},
				{Name: "lint", Command: "golangci-lint run"},
			},
			wantSkipped: []Skip{{Name: "extra", Reason: NotDefault}},
		},
		{
			name:          "an escalated run names it too",
			asked:         ScopeChange,
			changes:       known("docs/guide.md", "README.md"),
			wantScope:     ScopeFull,
			wantEscalated: EscalationUnmatchedChange,
			wantRan: []ran{
				{Name: "unit", Command: "go test ./..."},
				{Name: "web", Command: "npm run check"},
				{Name: "lint", Command: "golangci-lint run"},
			},
			wantSkipped: []Skip{{Name: "extra", Reason: NotDefault}},
		},
		{
			name:          "settings changed outside Git run everything",
			asked:         ScopeChange,
			changes:       Changes{Base: "abc", Files: []string{"web/a.ts"}, Settings: true},
			wantScope:     ScopeFull,
			wantEscalated: EscalationSettingsChanged,
			wantRan: []ran{
				{Name: "unit", Command: "go test ./..."},
				{Name: "web", Command: "npm run check"},
				{Name: "lint", Command: "golangci-lint run"},
			},
		},
		{
			name:          "a file no test claims runs everything",
			asked:         ScopeChange,
			changes:       known("README.md", "web/a.ts"),
			wantScope:     ScopeFull,
			wantEscalated: EscalationUnmatchedChange,
			wantRan: []ran{
				{Name: "unit", Command: "go test ./..."},
				{Name: "web", Command: "npm run check"},
				{Name: "lint", Command: "golangci-lint run"},
			},
		},
		{
			name:          "changed settings run everything",
			asked:         ScopeChange,
			changes:       known(".redpact/settings.json", "web/a.ts"),
			wantScope:     ScopeFull,
			wantEscalated: EscalationSettingsChanged,
			wantRan: []ran{
				{Name: "unit", Command: "go test ./..."},
				{Name: "web", Command: "npm run check"},
				{Name: "lint", Command: "golangci-lint run"},
			},
		},
		{
			name:          "no base runs everything",
			asked:         ScopeChange,
			changes:       Changes{},
			wantScope:     ScopeFull,
			wantEscalated: EscalationNoBase,
			wantRan: []ran{
				{Name: "unit", Command: "go test ./..."},
				{Name: "web", Command: "npm run check"},
				{Name: "lint", Command: "golangci-lint run"},
			},
		},
		{
			name:      "full runs every default test whole",
			asked:     ScopeFull,
			changes:   known("web/a.ts"),
			wantScope: ScopeFull,
			wantRan: []ran{
				{Name: "unit", Command: "go test ./..."},
				{Name: "web", Command: "npm run check"},
				{Name: "lint", Command: "golangci-lint run"},
			},
		},
		{
			name:      "names run whole whatever was asked",
			asked:     ScopeChange,
			names:     []string{"web"},
			changes:   known("main.go"),
			wantScope: ScopeNamed,
			wantRan:   []ran{{Name: "web", Command: "npm run check"}},
		},
		{
			name:    "unknown name",
			asked:   ScopeFull,
			names:   []string{"e2e"},
			wantErr: ErrNoMatch,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Select(defs, defaults, tt.names, tt.asked, tt.changes)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if got.Scope != tt.wantScope || got.Escalated != tt.wantEscalated {
				t.Fatalf("scope = %q escalated %q, want %q escalated %q", got.Scope, got.Escalated, tt.wantScope, tt.wantEscalated)
			}
			var gotRan []ran
			for _, d := range got.Tests {
				gotRan = append(gotRan, ran{Name: d.Name, Command: d.Command, Narrowed: d.Narrowed})
			}
			if !reflect.DeepEqual(gotRan, tt.wantRan) {
				t.Fatalf("ran = %+v, want %+v", gotRan, tt.wantRan)
			}
			if !reflect.DeepEqual(got.Skipped, tt.wantSkipped) {
				t.Fatalf("skipped = %+v, want %+v", got.Skipped, tt.wantSkipped)
			}
		})
	}
}

func TestSelectWithoutPathsKeepsTodaysRun(t *testing.T) {
	defs := map[string]Def{
		"unit": {Name: "unit", Mode: ModeInProcess, Command: "go test ./..."},
	}
	got, err := Select(defs, nil, nil, ScopeChange, Changes{Base: "abc", Files: []string{"README.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Scope != ScopeChange || got.Escalated != "" || len(got.Tests) != 1 || got.Tests[0].Command != "go test ./..." {
		t.Fatalf("got %+v", got)
	}
}
