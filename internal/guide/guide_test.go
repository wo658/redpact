package guide

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

func TestManualFiles(t *testing.T) {
	tests := []struct {
		path     string
		contains string
	}{
		{path: MainPath, contains: "redpact test"},
		{path: MainPath, contains: "## Starting a worktree"},
		{path: MainPath, contains: "redpact guide setup"},
		{path: SetupPath, contains: "redpact project check"},
		{path: SetupPath, contains: "redpact setup apply"},
		{path: SetupPath, contains: "redpact project diagram"},
		{path: MainPath, contains: "redpact project diagram"},
		{path: MainPath, contains: "## Releasing a worktree"},
		{path: MainPath, contains: "`workspace`"},
		{path: SetupPath, contains: "### Running the tests in a container"},
		{path: MainPath, contains: "redpact guide report"},
		{path: ReportPath, contains: "## What the page is for"},
		{path: ReportPath, contains: "## The plan"},
		{path: ReportPath, contains: "## Build it not to break"},
		{path: ReportPath, contains: "report.style"},
		// Schemas have no public address; the binary prints them.
		{path: MainPath, contains: "`redpact schema settings`"},
		{path: SetupPath, contains: "`redpact schema stack`"},
	}
	for _, tt := range tests {
		t.Run(tt.path+"/"+tt.contains, func(t *testing.T) {
			data, err := fs.ReadFile(FS(), tt.path)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			// The manual is printed as it is, so it carries no skill
			// frontmatter for a loader to read.
			if strings.HasPrefix(string(data), "---\n") {
				t.Fatalf("%s starts with frontmatter", tt.path)
			}
			if !strings.Contains(string(data), tt.contains) {
				t.Fatalf("%s does not mention %q", tt.path, tt.contains)
			}
		})
	}
}

// The entry skill ships apart from the binary, so it only sends agents
// here; a test reads it from the repository instead of embedding it.
func TestEntrySkillPointsAtGuide(t *testing.T) {
	data, err := os.ReadFile("../../skills/redpact/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	front, body, ok := strings.Cut(strings.TrimPrefix(string(data), "---\n"), "\n---\n")
	if !strings.HasPrefix(string(data), "---\n") || !ok {
		t.Fatal("entry skill has no YAML frontmatter")
	}
	// The Agent Skills spec wants the name to match the folder.
	if !strings.Contains(front, "name: redpact\n") || !strings.Contains(front, "description: ") {
		t.Fatalf("frontmatter = %q, want name redpact and a description", front)
	}
	for _, want := range []string{"redpact guide", "is not found"} {
		if !strings.Contains(body, want) {
			t.Errorf("entry skill does not mention %q", want)
		}
	}
	// Nothing writes or replaces the file any more.
	if strings.Contains(body, "Written by redpact") {
		t.Error("entry skill still carries the install marker")
	}
}
