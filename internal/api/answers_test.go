package api

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
)

// Each list of error codes is what its command's answer can carry: a code
// the runtime refuses with comes out as it went in, and every code in a
// refusal table is listed.
func TestErrorCodesAreAnswered(t *testing.T) {
	fail := errors.New("x")
	tests := []struct {
		name    string
		codes   []string
		refused []string
		answer  func(code string) *Problem
	}{
		{
			name: "test", codes: TestCodes, refused: keys(testRefusals.codes),
			answer: func(c string) *Problem {
				if c == "interrupted" {
					return Interrupted("", "").Error
				}
				return TestRefusal(&runner.Error{Code: runner.Code(c), Err: fail}).Error
			},
		},
		{
			name: "status", codes: StatusCodes, refused: keys(statusRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return statusOf(runner.Loaded{}, fail, statusKnown{}).Error
				}
				return statusOf(runner.Loaded{}, &runner.Error{Code: runner.Code(c), Err: fail}, statusKnown{}).Error
			},
		},
		{
			name: "result", codes: ResultCodes, refused: keys(resultRefusals.codes),
			answer: func(c string) *Problem { return resultFailure(c, "x", defaultStyle).Error },
		},
		{
			name: "release", codes: ReleaseCodes, refused: keys(releaseRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(releaseAnswer(runner.Released{}, fail)).Error
				}
				return second(releaseAnswer(runner.Released{}, &runner.ReleaseError{Code: runner.ReleaseCode(c), Err: fail})).Error
			},
		},
		{
			name: "env", codes: EnvCodes, refused: keys(envRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(envRefusal(fail, "")).Error
				}
				return second(envRefusal(&setup.VaultError{Code: setup.VaultCode(c), Err: fail}, "")).Error
			},
		},
		{
			name: "setup", codes: SetupCodes, refused: keys(setupRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(setupApplyAnswer(setup.ApplyResult{}, fail)).Error
				}
				return second(setupApplyAnswer(setup.ApplyResult{}, &setup.Error{Code: setup.Code(c), Err: fail})).Error
			},
		},
		{
			name: "project", codes: ProjectCodes, refused: keys(projectRefusals.codes),
			answer: func(c string) *Problem {
				if c == "internal" {
					return second(ProjectRefusal(fail)).Error
				}
				return second(ProjectRefusal(&setup.ProjectError{Code: setup.ProjectCode(c), Err: fail})).Error
			},
		},
		{
			name: "project diagram", codes: DiagramCodes, refused: keys(diagramRefusals.codes),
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
			for _, c := range tt.refused {
				// A missing git is every command's environment problem,
				// found before the runtime is asked.
				if c != string(runner.GitMissing) && !slices.Contains(tt.codes, c) {
					t.Errorf("code %q is in a refusal table but is not listed", c)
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
// agents read what each means in the skill's errors.md, so every code a
// command can print is there. `redpact env` is for people, who read its
// message.
func TestSkillListsEveryErrorCode(t *testing.T) {
	listed := skillCodes(t)
	for _, c := range slices.Concat(TestCodes, StatusCodes, ResultCodes, ReleaseCodes, SetupCodes, ProjectCodes, DiagramCodes, BaseAppCodes, []string{"proposal_unreadable"}) {
		if !slices.Contains(listed, c) {
			t.Errorf("errors.md does not explain error code %q", c)
		}
	}
}

// skillCodes reads the codes in the first column of errors.md's tables.
func skillCodes(t *testing.T) []string {
	t.Helper()
	data, err := fs.ReadFile(redpact.Plugins, redpact.EntryPlugin+"/skills/redpact/references/errors.md")
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		cell, _, _ := strings.Cut(strings.TrimPrefix(line, "| "), " |")
		codes = append(codes, strings.Trim(strings.TrimSpace(cell), "`"))
	}
	return codes
}

// The skill names the contract it was written for; an agent compares it
// with what `redpact context` prints, so the two move together.
func TestSkillNamesTheContract(t *testing.T) {
	data, err := fs.ReadFile(redpact.Plugins, redpact.EntryPlugin+"/skills/redpact/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("contract %d", Contract)
	for _, phrase := range []string{want + " (redpact context prints it)", fmt.Sprintf("`contract` is below %d", Contract), fmt.Sprintf("`contract` is above %d", Contract)} {
		if !strings.Contains(string(data), phrase) {
			t.Errorf("SKILL.md does not say %q", phrase)
		}
	}
}

func second[A, B any](_ A, b B) B {
	return b
}
