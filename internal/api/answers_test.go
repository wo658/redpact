package api

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact"
	"github.com/wo658/redpact/internal/runner"
)

// Every code in a refusal table is listed in its command's code list.
func TestErrorCodesAreAnswered(t *testing.T) {
	tests := []struct {
		name    string
		codes   []string
		refused []string
	}{
		{name: "test", codes: TestCodes, refused: keys(testRefusals.codes)},
		{name: "result", codes: ResultCodes, refused: keys(resultRefusals.codes)},
		{name: "release", codes: ReleaseCodes, refused: keys(releaseRefusals.codes)},
		{name: "env", codes: EnvCodes, refused: keys(envRefusals.codes)},
		{name: "setup", codes: SetupCodes, refused: keys(setupRefusals.codes)},
		{name: "project", codes: ProjectCodes, refused: keys(projectRefusals.codes)},
		{name: "project diagram", codes: DiagramCodes, refused: keys(diagramRefusals.codes)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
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
	for _, c := range slices.Concat(TestCodes, StatusCodes, ResultCodes, ReleaseCodes, SetupCodes, ProjectCodes, DiagramCodes, BaseAppCodes, BaseCodes, []string{"proposal_unreadable"}) {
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
