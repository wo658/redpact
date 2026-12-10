package api

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/guide"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
)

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
			name: "test", codes: TestCodes, nexts: keys(testRefusals.codes),
			answer: func(c string) *Problem {
				if c == "interrupted" {
					return Interrupted("", "").Error
				}
				return TestRefusal(&runner.Error{Code: runner.Code(c), Err: fail}).Error
			},
		},
		{
			name: "status", codes: StatusCodes, nexts: keys(statusRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return statusOf(runner.Loaded{}, fail, statusKnown{}).Error
				}
				return statusOf(runner.Loaded{}, &runner.Error{Code: runner.Code(c), Err: fail}, statusKnown{}).Error
			},
		},
		{
			name: "result", codes: ResultCodes, nexts: keys(resultRefusals.codes),
			answer: func(c string) *Problem { return resultFailure(c, "x", defaultStyle).Error },
		},
		{
			name: "release", codes: ReleaseCodes, nexts: keys(releaseRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(releaseAnswer(runner.Released{}, fail)).Error
				}
				return second(releaseAnswer(runner.Released{}, &runner.ReleaseError{Code: runner.ReleaseCode(c), Err: fail})).Error
			},
		},
		{
			name: "env", codes: EnvCodes, nexts: keys(envRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(envRefusal(fail, "")).Error
				}
				return second(envRefusal(&setup.VaultError{Code: setup.VaultCode(c), Err: fail}, "")).Error
			},
		},
		{
			name: "setup", codes: SetupCodes, nexts: keys(setupRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(setupApplyAnswer(setup.ApplyResult{}, fail)).Error
				}
				return second(setupApplyAnswer(setup.ApplyResult{}, &setup.Error{Code: setup.Code(c), Err: fail})).Error
			},
		},
		{
			name: "project", codes: ProjectCodes, nexts: keys(projectRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(ProjectRefusal(fail)).Error
				}
				return second(ProjectRefusal(&setup.ProjectError{Code: setup.ProjectCode(c), Err: fail})).Error
			},
		},
		{
			name: "project diagram", codes: DiagramCodes, nexts: keys(diagramRefusals.codes),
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
				// A missing git is every command's environment problem,
				// found before the runtime is asked.
				if c != string(runner.GitMissing) && !slices.Contains(tt.codes, c) {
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
	main := guideCodes(t, guide.MainPath)
	tests := []struct {
		name  string
		path  string
		codes [][]string
	}{
		{name: "guide", path: guide.MainPath, codes: [][]string{TestCodes, StatusCodes, ResultCodes, ReleaseCodes}},
		{name: "setup guide", path: guide.SetupPath, codes: [][]string{SetupCodes, ProjectCodes, DiagramCodes}},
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
	data, err := Manual(guide.FS(), path)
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

func second[A, B any](_ A, b B) B {
	return b
}

// The manual's error code tables come from GuideCodes and SetupGuideCodes
// alone: the Markdown holds only where they go.
func TestManualTablesComeFromCode(t *testing.T) {
	for _, path := range []string{guide.MainPath, guide.SetupPath} {
		t.Run(path, func(t *testing.T) {
			raw, err := fs.ReadFile(guide.FS(), path)
			if err != nil {
				t.Fatal(err)
			}
			_, section, _ := strings.Cut(string(raw), "\n## Error codes\n")
			section, _, _ = strings.Cut(section, "\n## ")
			if strings.Contains(section, "| `") || !strings.Contains(section, codesMarker) {
				t.Fatalf("%s writes its own error code table:\n%s", path, section)
			}
			got, err := Manual(guide.FS(), path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(got), "{{") || !strings.Contains(string(got), "| `no_worktree` |") {
				t.Fatalf("Manual(%s) did not fill in the table", path)
			}
		})
	}
}

// A refusal's next says what the manual's table says of its code, so the
// two never disagree.
func TestRefusalsFollowTheManual(t *testing.T) {
	tables := map[string]refusals{
		"test": testRefusals, "status": statusRefusals, "result": resultRefusals, "release": releaseRefusals,
		"setup": setupRefusals, "project": projectRefusals, "diagram": diagramRefusals,
	}
	for name, table := range tables {
		for code := range table.codes {
			t.Run(name+"/"+code, func(t *testing.T) {
				_, _, next := table.answer(code, "x")
				want := GuideErrors
				if table.setup {
					want = GuideSetupErrors
				}
				if next == nil || next.Guide != want || what(table.manual, code) == "" {
					t.Fatalf("next = %+v, want %s, which says what to do about %s", next, want, code)
				}
			})
		}
	}
}
