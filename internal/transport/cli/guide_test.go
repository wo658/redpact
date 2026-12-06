package cli

import (
	"bytes"
	"context"

	"github.com/wo658/redpact/internal/domain/config"
	"strings"
	"testing"
	"testing/fstest"
)

func TestGuide(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		file     string
		wantCode int
		wantOut  string
	}{
		{
			name:     "prints the body without frontmatter",
			args:     []string{"guide"},
			file:     "---\nname: redpact\ndescription: d\n---\n\n# Redpact\n\nRun it.\n",
			wantCode: ExitPassed,
			wantOut:  "# Redpact\n\nRun it.\n\n## Writing the report here\n\nWrite the report as one HTML page that helps a person understand the work, made as `redpact guide report` says. It comes from `report` in .redpact/settings.json or in the machine's config.json, and `next` repeats it.\n",
		},
		{
			name:     "prints a file without frontmatter as is",
			args:     []string{"guide"},
			file:     "# Redpact\n",
			wantCode: ExitPassed,
			wantOut:  "# Redpact\n\n## Writing the report here\n\nWrite the report as one HTML page that helps a person understand the work, made as `redpact guide report` says. It comes from `report` in .redpact/settings.json or in the machine's config.json, and `next` repeats it.\n",
		},
		{
			name:     "setup prints the setup guide",
			args:     []string{"guide", "setup"},
			file:     "---\nname: redpact-setup\ndescription: d\n---\n\n# Setting Redpact up\n",
			wantCode: ExitPassed,
			wantOut:  "# Setting Redpact up\n",
		},
		{
			name:     "report prints the report design guide",
			args:     []string{"guide", "report"},
			file:     "---\nname: redpact-report\ndescription: d\n---\n\n# Report pages\n",
			wantCode: ExitPassed,
			wantOut:  "# Report pages\n",
		},
		{
			name:     "rejects arguments",
			args:     []string{"guide", "extra"},
			file:     "# Redpact\n",
			wantCode: ExitInput,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			skills := fstest.MapFS{"redpact/SKILL.md": {Data: []byte(tt.file)}, "setup/SKILL.md": {Data: []byte(tt.file)}, "report/SKILL.md": {Data: []byte(tt.file)}}
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), tt.args, Env{Stdout: &stdout, Stderr: &stderr, Skills: skills})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if stdout.String() != tt.wantOut {
				t.Fatalf("stdout = %q, want %q", stdout.String(), tt.wantOut)
			}
		})
	}
}

func TestUsageListsCommands(t *testing.T) {
	var stdout bytes.Buffer
	Run(context.Background(), []string{"help"}, Env{Stdout: &stdout})
	for _, cmd := range []string{"status", "test", "result", "guide", "skills install", "version", "project scan", "project check", "project apply", "project save"} {
		if !strings.Contains(stdout.String(), "  "+cmd) {
			t.Errorf("usage does not list %q:\n%s", cmd, stdout.String())
		}
	}
}

func TestGuideSaysTheReportSettings(t *testing.T) {
	skills := fstest.MapFS{"redpact/SKILL.md": {Data: []byte("# Redpact\n")}}
	var stdout, stderr bytes.Buffer
	var asked string
	style := func(_ context.Context, dir string) config.Report {
		asked = dir
		return config.Report{Language: "ko", Format: config.FormatAny}
	}
	Run(context.Background(), []string{"guide"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Skills: skills, ReportStyle: style})
	if asked != "/repo" {
		t.Fatalf("settings read for %q, want /repo", asked)
	}
	if want := "Write the report in Korean (ko), as one HTML page that helps a person understand the work, or one Markdown file; a page made as `redpact guide report` says."; !strings.Contains(stdout.String(), want) {
		t.Fatalf("guide = %q, want it to contain %q", stdout.String(), want)
	}
}

func TestGuideEndsWithThePersonsInstructions(t *testing.T) {
	skills := fstest.MapFS{"redpact/SKILL.md": {Data: []byte("# Redpact\n")}, "setup/SKILL.md": {Data: []byte("# Setting Redpact up\n")}}
	var asked string
	instructions := func(_ context.Context, dir string) string {
		asked = dir
		return "\n\n## Instructions from the people you work for\n\nWrite in Korean.\n"
	}
	for _, args := range [][]string{{"guide"}, {"guide", "setup"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(context.Background(), args, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Skills: skills, Instructions: instructions}); code != ExitPassed {
			t.Fatalf("%v: exit code %d", args, code)
		}
		if asked != "/repo" {
			t.Fatalf("%v: instructions read for %q, want /repo", args, asked)
		}
		if !strings.HasSuffix(stdout.String(), "\n\n## Instructions from the people you work for\n\nWrite in Korean.\n") {
			t.Fatalf("%v: guide = %q, want it to end with the instructions", args, stdout.String())
		}
	}
}
