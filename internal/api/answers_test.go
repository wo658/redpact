package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
	"github.com/wo658/redpact/skills"
)

var update = flag.Bool("update", false, "rewrite the golden answers in testdata/answers")

// The answers are the Go structs the CLI prints as they are, so their JSON
// is what agents read. A golden file per answer makes every change to that
// shape show up in review: rerun with -update and read the diff.
func TestAnswersKeepTheirShape(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	stored := report.Report{
		Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at,
		Delivery:       &evidence.Delivery{State: evidence.DeliveryStateConflict, Reason: evidence.DeliveryReasonConflict, How: evidence.HowMerge, Into: "main", Head: "c1", Version: 1, At: at, Conflicts: []string{"a.txt"}},
		ChangeRequests: []report.ChangeRequest{{ID: 1, Body: "merge main in", At: at, Open: true, By: report.ByRedpact}},
	}
	known := storedStatus(stored, code)
	known.Services = map[string]map[int]string{"db": {5432: "127.0.0.1:1"}}
	loaded := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]config.Def{"unit": {}}}}

	merged := passedRun()
	merged.Conflicts, merged.Base, merged.Purpose = []string{"a.txt"}, &evidence.BaseRef{}, evidence.PurposeMerge

	tests := []struct {
		name   string
		answer any
	}{
		{name: "test-passed", answer: TestAnswer(passedRun(), "LINK", defaultStyle)},
		{name: "test-merge", answer: TestAnswer(merged, "LINK", defaultStyle)},
		{name: "test-refused", answer: TestRefusal(&runner.Error{Code: runner.NotSetup, Err: errors.New("no settings")})},
		{name: "test-interrupted", answer: Interrupted("20261201-153045-a1b2c3", "LINK")},
		{name: "status", answer: statusOf(loaded, nil, known, defaultStyle)},
		{name: "status-refused", answer: statusOf(runner.Loaded{Root: "/repo"}, &runner.Error{Code: runner.SettingsInvalid, Err: errors.New("tests: empty")}, statusKnown{}, defaultStyle)},
		{name: "result", answer: ResultOf(report.NewView("816fc349d3fa", stored, code, report.Facts{Branch: "feature", Base: "main", Head: "c1", Ahead: 1, Commits: []report.Commit{{SHA: "c1"}}}), "LINK", defaultStyle)},
		{name: "result-refused", answer: resultFailure("not_tested", "no run", defaultStyle)},
		{name: "setup-scan", answer: setupScanAnswer(setup.ScanResult{Root: "/r", SettingsPath: "/r/.redpact/settings.json", Candidates: []setup.Test{{Name: "unit", Dir: ".", Command: "go test ./..."}}}, nil)},
		{name: "setup-check", answer: second(setupCheckAnswer(setup.CheckResult{Root: "/r", State: setup.StateFailing, Warnings: []string{"w"}, Tests: []setup.Checked{
			{Name: "unit", Dir: ".", Command: "go test ./...", Status: runner.RunnerFailed, ExitCode: 127, Detail: "x", LogTail: "y"},
		}}, nil, "p.json"))},
		{name: "setup-apply", answer: second(setupApplyAnswer(setup.ApplyResult{Path: "/r/.redpact/settings.json", Action: setup.Replaced}, nil))},
		{name: "setup-refused", answer: second(setupApplyAnswer(setup.ApplyResult{}, &setup.Error{Code: setup.NotChecked, Err: errors.New("x")}))},
		{name: "env-list", answer: envDone("/repo", []string{"DATABASE_URL"}, "next")},
		{name: "env-refused", answer: second(envRefusal(&setup.VaultError{Code: setup.InvalidName, Err: errors.New("bad name")}, ""))},
		{name: "release", answer: second(releaseAnswer(runner.Released{Worktree: "/wt", Checkout: "c1", Volumes: []string{"v"}}, nil))},
		{name: "release-partial", answer: second(releaseAnswer(
			runner.Released{Worktree: "/wt", Checkout: "c1", Failed: []runner.Failure{{Name: "v", Err: errors.New("in use")}}},
			&runner.ReleaseError{Code: runner.ReleasePartial, Err: errors.New("could not remove 1")},
		))},
		{name: "project-scan", answer: second(projectScanAnswer(setup.ProjectScanResult{Repos: []setup.ScannedRepo{{Name: "a", Root: "/a", Compose: []string{"compose.yml"}}},
			Candidates: []setup.Candidate{{Name: "db", From: "a/compose.yml", Image: "x", Problem: "p"}}, Draft: []byte(`{"name":"a"}`), Warnings: []string{"w"}}, nil))},
		{name: "project-check", answer: second(projectCheckAnswer(setup.ProjectCheckResult{Name: "p", State: setup.ListBroken,
			Repos:    []setup.CheckedRepo{{Name: "a", Location: "/a", Problems: []string{"x"}}},
			Services: []setup.CheckedService{{Name: "db", Kind: config.ServiceKindCompose, Repo: "a", Detail: "d", Problems: []string{"x"}}},
			Tests:    []setup.CheckedTest{{Repo: "a", Test: "t", Services: []string{}, Problem: "x"}},
		}, nil, "list.json"))},
		{name: "project-save", answer: second(projectSaveAnswer(setup.WriteResult{Path: "/p", Action: setup.ProjectReplaced}, nil, "p"))},
		{name: "project-refused", answer: second(projectSaveAnswer(setup.WriteResult{}, &setup.ProjectError{Code: setup.NoList, Err: errors.New("x")}, "p"))},
		{name: "project-diagram", answer: second(diagramKept(diagram.Diagram{ProjectID: "p", UpdatedAt: diagramAt, Bytes: 1}, "http://h/x"))},
		{name: "environment", answer: (&fakeEnvironment{}).State(context.Background(), false)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			golden(t, filepath.Join("testdata", "answers", tt.name+".json"), tt.answer)
		})
	}
}

func second[A, B any](_ A, b B) B {
	return b
}

// golden compares v, encoded as the CLI prints it, with the file at path,
// or rewrites the file under -update.
func golden(t *testing.T, path string, v any) {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v; run go test -update to write it", err)
	}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("%s changed; if that is meant, run go test -update and review the diff\ngot:\n%s", path, buf.Bytes())
	}
}

// Each list of error codes is what its command's answer can carry: a code
// the runtime refuses with comes out as it went in, and every code with a
// next of its own is listed.
func TestErrorCodesAreAnswered(t *testing.T) {
	fail := errors.New("x")
	tests := []struct {
		name   string
		codes  []string
		nexts  []string
		answer func(code string) *Problem
	}{
		{
			name: "test", codes: TestCodes, nexts: keys(testNext),
			answer: func(c string) *Problem {
				if c == "interrupted" {
					return Interrupted("", "").Error
				}
				return TestRefusal(&runner.Error{Code: runner.Code(c), Err: fail}).Error
			},
		},
		{
			name: "status", codes: StatusCodes, nexts: keys(statusNext),
			answer: func(c string) *Problem {
				if c == "internal" {
					return statusOf(runner.Loaded{}, fail, statusKnown{}, defaultStyle).Error
				}
				return statusOf(runner.Loaded{}, &runner.Error{Code: runner.Code(c), Err: fail}, statusKnown{}, defaultStyle).Error
			},
		},
		{
			name: "result", codes: ResultCodes, nexts: keys(resultNext),
			answer: func(c string) *Problem { return resultFailure(c, "x", defaultStyle).Error },
		},
		{
			name: "release", codes: ReleaseCodes, nexts: keys(releaseNext),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(releaseAnswer(runner.Released{}, fail)).Error
				}
				return second(releaseAnswer(runner.Released{}, &runner.ReleaseError{Code: runner.ReleaseCode(c), Err: fail})).Error
			},
		},
		{
			name: "env", codes: EnvCodes, nexts: keys(envNext),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(envRefusal(fail, "")).Error
				}
				return second(envRefusal(&setup.VaultError{Code: setup.VaultCode(c), Err: fail}, "")).Error
			},
		},
		{
			name: "setup", codes: SetupCodes, nexts: keys(setupNext),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(setupApplyAnswer(setup.ApplyResult{}, fail)).Error
				}
				return second(setupApplyAnswer(setup.ApplyResult{}, &setup.Error{Code: setup.Code(c), Err: fail})).Error
			},
		},
		{
			name: "project", codes: ProjectCodes, nexts: keys(projectNext),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(ProjectRefusal(fail)).Error
				}
				return second(ProjectRefusal(&setup.ProjectError{Code: setup.ProjectCode(c), Err: fail})).Error
			},
		},
		{
			name: "project diagram", codes: DiagramCodes, nexts: keys(diagramNext),
			answer: func(c string) *Problem { return second(diagramFailure(c, "x")).Error },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, c := range tt.codes {
				if got := tt.answer(c); got == nil || got.Code != c {
					t.Errorf("code %q is answered as %+v", c, got)
				}
			}
			for _, c := range tt.nexts {
				if !slices.Contains(tt.codes, c) {
					t.Errorf("code %q has a next but is not listed", c)
				}
			}
		})
	}
}

func keys[K ~string, V any](m map[K]V) []string {
	var out []string
	for k := range m {
		out = append(out, string(k))
	}
	return out
}

// The code lists above are the documentation of what each command prints;
// agents read it in the guides' error-code tables, so every code a command
// can print is in its guide's table, or in the main guide's for the codes
// every command shares. `redpact env` is for people, who read its next.
func TestGuidesListEveryErrorCode(t *testing.T) {
	main := guideCodes(t, skills.GuidePath)
	tests := []struct {
		name  string
		path  string
		codes [][]string
	}{
		{name: "guide", path: skills.GuidePath, codes: [][]string{TestCodes, StatusCodes, ResultCodes, ReleaseCodes}},
		{name: "setup guide", path: skills.SetupPath, codes: [][]string{SetupCodes, ProjectCodes, DiagramCodes}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listed := guideCodes(t, tt.path)
			for _, c := range slices.Concat(tt.codes...) {
				if !slices.Contains(listed, c) && !slices.Contains(main, c) {
					t.Errorf("%s does not list error code %q", tt.path, c)
				}
			}
		})
	}
}

// guideCodes reads the codes in the first column of a guide's
// "## Error codes" table.
func guideCodes(t *testing.T, path string) []string {
	t.Helper()
	data, err := fs.ReadFile(skills.FS(), path)
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(data), "\n## Error codes\n")
	if !ok {
		t.Fatalf("%s has no error codes section", path)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	var codes []string
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		cell, _, _ := strings.Cut(strings.TrimPrefix(line, "| "), " |")
		for _, c := range strings.Split(cell, ",") {
			codes = append(codes, strings.Trim(strings.TrimSpace(c), "`"))
		}
	}
	return codes
}
