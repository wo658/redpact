package guide

import (
	"bytes"
	"encoding/json"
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
	data, err := os.ReadFile("../../plugin/skills/redpact/SKILL.md")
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

// The skill ships as one Agent Plugins 1.0 plugin in plugin/, listed by
// the repository's marketplace, which Claude Code, Codex and the skills
// CLI all read. The plugin has no version, so Claude Code follows commits
// and a release never has to edit it.
func TestPluginPackagesTheSkill(t *testing.T) {
	var manifest struct {
		Schema  string  `json:"$schema"`
		Name    string  `json:"name"`
		Version *string `json:"version"`
	}
	readJSON(t, "../../plugin/plugin.json", &manifest)
	if manifest.Schema != "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json" || manifest.Name != "redpact" || manifest.Version != nil {
		t.Fatalf("plugin.json = %+v, want the 1.0.0 schema, name redpact and no version", manifest)
	}
	var market struct {
		Name    string                `json:"name"`
		Owner   struct{ Name string } `json:"owner"`
		Plugins []struct {
			Name    string  `json:"name"`
			Source  string  `json:"source"`
			Version *string `json:"version"`
		} `json:"plugins"`
	}
	readJSON(t, "../../.claude-plugin/marketplace.json", &market)
	if market.Name != "redpact" || market.Owner.Name == "" || len(market.Plugins) != 1 {
		t.Fatalf("marketplace = %+v, want redpact with one plugin and an owner", market)
	}
	entry := market.Plugins[0]
	if entry.Name != manifest.Name || entry.Source != "./plugin" || entry.Version != nil {
		t.Fatalf("marketplace entry = %+v, want redpact from ./plugin with no version", entry)
	}
	entries, err := os.ReadDir("../../plugin/skills")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "redpact" {
		t.Fatalf("plugin/skills holds %v, want the redpact skill alone", entries)
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// Each rule is said once, in one manual, and nothing outside the binary
// overrides it: a second voice is how agents end up following the wrong one.
func TestManualSpeaksWithOneVoice(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		missing string
	}{
		// A guide outside the binary does not match its version.
		{name: "no outside design guide", path: ReportPath, missing: "artifact guide"},
		{name: "the main guide does not defer to artifacts", path: MainPath, missing: "the way Claude makes an artifact"},
		// The page sits on the app's surface; set looks give type and accents only.
		{name: "signal box has no ground", path: ReportPath, missing: "#fbfaf7"},
		{name: "field notebook has no ground", path: ReportPath, missing: "#f7f9fb"},
		{name: "set looks do not paint the ground", path: ReportPath, missing: "type, ground and colours"},
		// What the page holds is the report guide's to say.
		{name: "the main guide does not repeat the page's parts", path: MainPath, missing: "**What to check by hand**"},
		// The app calls the tab Diff.
		{name: "one name for the diff tab", path: ReportPath, missing: "Changes tab"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := fs.ReadFile(FS(), tt.path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), tt.missing) {
				t.Fatalf("%s still says %q", tt.path, tt.missing)
			}
		})
	}
}
