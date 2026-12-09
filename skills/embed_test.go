package skills

import (
	"io/fs"
	"strings"
	"testing"
)

func TestSkillFiles(t *testing.T) {
	tests := []struct {
		path     string
		contains string
	}{
		{path: GuidePath, contains: "redpact test"},
		{path: GuidePath, contains: "## Starting a worktree"},
		{path: ConnectorPath, contains: "redpact guide"},
		// A cloned repository carries the skill without the binary.
		{path: ConnectorPath, contains: "is not found"},
		{path: GuidePath, contains: "redpact guide setup"},
		{path: SetupPath, contains: "redpact project check"},
		{path: SetupPath, contains: "redpact setup apply"},
		{path: SetupPath, contains: "redpact project diagram"},
		{path: GuidePath, contains: "redpact project diagram"},
		{path: GuidePath, contains: "## Releasing a worktree"},
		{path: GuidePath, contains: "`workspace`"},
		{path: SetupPath, contains: "### Running the tests in a container"},
		{path: GuidePath, contains: "redpact guide report"},
		{path: ReportPath, contains: "## What the page is for"},
		{path: ReportPath, contains: "## The plan"},
		{path: ReportPath, contains: "## Build it not to break"},
		{path: ReportPath, contains: "report.style"},
		// Schemas have no public address; the binary prints them.
		{path: GuidePath, contains: "`redpact schema settings`"},
		{path: SetupPath, contains: "`redpact schema stack`"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			data, err := fs.ReadFile(FS(), tt.path)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			front, body, ok := strings.Cut(strings.TrimPrefix(string(data), "---\n"), "\n---\n")
			if !strings.HasPrefix(string(data), "---\n") || !ok {
				t.Fatalf("%s has no YAML frontmatter", tt.path)
			}
			name := "name: redpact\n"
			switch tt.path {
			case SetupPath:
				name = "name: redpact-setup\n"
			case ReportPath:
				name = "name: redpact-report\n"
			}
			if !strings.Contains(front, name) || !strings.Contains(front, "description: ") {
				t.Fatalf("frontmatter = %q, want %q and a description", front, name)
			}
			if !strings.Contains(body, tt.contains) {
				t.Fatalf("body does not mention %q", tt.contains)
			}
		})
	}
}
