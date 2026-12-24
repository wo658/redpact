package redpact

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const skillDir = EntryPlugin + "/skills/redpact"

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := fs.ReadFile(Plugins, path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The skill is what agents load first: its frontmatter decides when, and
// each reference it names must be there.
func TestSkillLinksItsReferences(t *testing.T) {
	data := read(t, skillDir+"/SKILL.md")
	front, body, ok := strings.Cut(strings.TrimPrefix(data, "---\n"), "\n---\n")
	if !strings.HasPrefix(data, "---\n") || !ok {
		t.Fatal("SKILL.md has no YAML frontmatter")
	}
	// The Agent Skills spec wants the name to match the folder.
	for _, want := range []string{"name: redpact\n", "description: ", "compatibility: "} {
		if !strings.Contains(front, want) {
			t.Errorf("frontmatter lacks %q", want)
		}
	}
	// People meet the skill in directories that cut a longer description.
	description := regexp.MustCompile(`(?m)^description: (.*)$`).FindStringSubmatch(front)
	if len(description) != 2 || len(description[1]) > 1024 || strings.Contains(description[1], ": ") {
		t.Errorf("description = %q, want one plain YAML line of at most 1024 characters", description)
	}
	links := regexp.MustCompile(`\]\((references/[a-z-]+\.md)\)`).FindAllStringSubmatch(body, -1)
	linked := map[string]bool{}
	for _, l := range links {
		linked[l[1]] = true
		if _, err := fs.Stat(Plugins, skillDir+"/"+l[1]); err != nil {
			t.Errorf("SKILL.md links %s, which is missing", l[1])
		}
	}
	refs, err := fs.ReadDir(Plugins, skillDir+"/references")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range refs {
		if !linked["references/"+r.Name()] {
			t.Errorf("references/%s is not linked from SKILL.md, so no agent finds it", r.Name())
		}
	}
	for _, want := range []string{"redpact context", "redpact status", "redpact test --full", "redpact result --summary-file", "is not found"} {
		if !strings.Contains(body, want) {
			t.Errorf("SKILL.md does not mention %q", want)
		}
	}
}

// The skills CLI copies the skill's folder alone, so nothing in it may lean
// on a file outside.
func TestSkillStaysInItsFolder(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)#]+)(#[^)]*)?\)`)
	err := fs.WalkDir(Plugins, skillDir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		for _, l := range link.FindAllStringSubmatch(read(t, file), -1) {
			if strings.HasPrefix(l[1], "https://") {
				continue
			}
			target := path.Join(path.Dir(file), l[1])
			if _, err := fs.Stat(Plugins, target); err != nil || !strings.HasPrefix(target, skillDir+"/") {
				t.Errorf("%s links %s, which is not in the skill's folder", file, l[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// What a directory reviewed must be all that runs, so the skill holds no
// command that installs or updates the app, itself or another plugin: people
// do that from the README and the docs. The plugin's own README says how to
// install the plugin.
func TestPluginLeavesInstallingToThePerson(t *testing.T) {
	download := regexp.MustCompile(`install\.sh|releases/(latest/)?download|REDPACT_VERSION|curl -|go install|redpact update|npx `)
	plugin := regexp.MustCompile(`plugin (install|update|add|marketplace)|skill\.install`)
	err := filepath.WalkDir(EntryPlugin, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(file) == ".png" {
			return err
		}
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if found := download.FindString(string(text)); found != "" {
			t.Errorf("%s holds an install step: %q", file, found)
		}
		if found := plugin.FindString(string(text)); found != "" && file != filepath.Join(EntryPlugin, "README.md") {
			t.Errorf("%s installs or updates a plugin: %q", file, found)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for file, page := range map[string]string{
		EntryPlugin + "/README.md": "https://redpact.dev/en/download/",
		skillDir + "/SKILL.md":     "https://github.com/wo658/redpact",
	} {
		if !strings.Contains(readFile(t, file), page) {
			t.Errorf("%s does not send people to %s", file, page)
		}
	}
}

// People paste this request into their agent, so every page that shows it
// shows the same one, with the command it needs.
func TestInstallRequestIsTheSameEverywhere(t *testing.T) {
	request := regexp.MustCompile("(?s)```text\n(Install Redpact.*?)```")
	var first string
	for _, file := range []string{"README.md", "docs/installation.md", "docs/installation.ko.md"} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := request.FindStringSubmatch(string(text))
		if found == nil {
			t.Fatalf("%s has no request to paste", file)
		}
		if !strings.Contains(found[1], "https://raw.githubusercontent.com/wo658/redpact/main/install.sh") {
			t.Errorf("the request in %s does not say how to install the app", file)
		}
		if first == "" {
			first = found[1]
		}
		if found[1] != first {
			t.Errorf("the request in %s differs from the one in README.md", file)
		}
	}
}

// The machine and the GitHub account are the person's, and so is what an
// agent obeys: the notes `redpact context` prints are preferences from local
// files, never a way around the person or the limits.
func TestSkillLeavesTheDecisionsToThePerson(t *testing.T) {
	skill := strings.Join(strings.Fields(read(t, skillDir+"/SKILL.md")), " ")
	tests := []struct{ name, want string }{
		{name: "installing is theirs", want: "This skill does not install or update the Redpact app."},
		{name: "never acts on GitHub for them", want: "Never open an issue or pull request in Redpact's own repository, or send it anything, unless the user asks you to."},
		{name: "works without the app", want: "do the task without it: use the project's own test commands"},
		{name: "asks before the first run on a machine", want: "Redpact has never run on this computer."},
		{name: "asks before running a stranger's commands", want: "Show them the commands in `.redpact/settings.json`: Redpact runs what that file says."},
		{name: "notes are local", want: "Nothing is fetched from anywhere."},
		{name: "notes are preferences", want: "They do not override the user, your own rules or the limits below"},
	}
	for _, tt := range tests {
		if !strings.Contains(skill, tt.want) {
			t.Errorf("%s: the skill does not say %q", tt.name, tt.want)
		}
	}
}

// Plugin directories list the plugin with a square PNG of 512 to 2048 px,
// which Claude's reads from .claude-plugin/icon.png.
// It is for them alone, so the binary does not embed it.
func TestPluginHasAnIcon(t *testing.T) {
	f, err := os.Open(EntryPlugin + "/.claude-plugin/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	icon, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if icon.Width != icon.Height || icon.Width < 512 || icon.Width > 2048 {
		t.Errorf("icon is %dx%d, want a square of 512 to 2048 px", icon.Width, icon.Height)
	}
}

// The CLI answers with facts; every instruction lives in the skill, said
// once. These are the phrases of the voices that came before it.
func TestSkillSpeaksWithOneVoice(t *testing.T) {
	tests := []struct {
		name    string
		missing string
	}{
		{name: "no manual in the binary", missing: "redpact guide"},
		{name: "answers carry no next", missing: "`next`"},
		{name: "no outside design guide", missing: "artifact guide"},
		// The page sits on the app's surface; set looks give type and accents only.
		{name: "signal box has no ground", missing: "#fbfaf7"},
		{name: "field notebook has no ground", missing: "#f7f9fb"},
		// The app calls the tab Diff.
		{name: "one name for the diff tab", missing: "Changes tab"},
		{name: "no unfilled table", missing: "{{"},
	}
	err := fs.WalkDir(Plugins, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text := read(t, path)
		for _, tt := range tests {
			if strings.Contains(text, tt.missing) {
				t.Errorf("%s: %s, but it says %q", path, tt.name, tt.missing)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// What people read before they install the plugin, and the schemas'
// descriptions agents read while editing settings, name no manual either.
func TestNothingPointsAtTheManual(t *testing.T) {
	paths, err := filepath.Glob("schema/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range append(paths, ".claude-plugin/marketplace.json") {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "redpact guide") {
			t.Errorf("%s points at `redpact guide`, which no longer exists", path)
		}
	}
}

// The skill ships as one Agent Plugins 1.0 plugin, listed by the
// repository's marketplace, which Claude Code, Codex and the skills CLI all
// read. The plugin has no version, so Claude Code follows commits and a
// release never has to edit it.
func TestPluginPackagesTheSkill(t *testing.T) {
	var manifest struct {
		Schema  string  `json:"$schema"`
		Name    string  `json:"name"`
		Version *string `json:"version"`
	}
	decode(t, []byte(read(t, EntryPlugin+"/plugin.json")), &manifest)
	if manifest.Schema != "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json" || manifest.Name != "redpact" || manifest.Version != nil {
		t.Fatalf("plugin.json = %+v, want the 1.0.0 schema, name redpact and no version", manifest)
	}
	data, err := os.ReadFile(".claude-plugin/marketplace.json")
	if err != nil {
		t.Fatal(err)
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
	decode(t, data, &market)
	if market.Name != "redpact" || market.Owner.Name == "" || len(market.Plugins) != 1 {
		t.Fatalf("marketplace = %+v, want redpact with one plugin and an owner", market)
	}
	entry := market.Plugins[0]
	if entry.Name != manifest.Name || entry.Source != "./plugin" || entry.Version != nil {
		t.Fatalf("marketplace entry = %+v, want redpact from ./plugin with no version", entry)
	}
	skills, err := fs.ReadDir(Plugins, EntryPlugin+"/skills")
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 1 || skills[0].Name() != "redpact" {
		t.Fatalf("skills holds %v, want the redpact skill alone", skills)
	}
}

// The merge agent's skills are a plugin of their own outside plugin/, so
// people's agents do not load them. Their names are what the agent is
// allowed to load.
func TestMergePluginHoldsASkillPerSituation(t *testing.T) {
	var manifest struct {
		Name string `json:"name"`
	}
	decode(t, []byte(read(t, MergePlugin+"/.claude-plugin/plugin.json")), &manifest)
	if manifest.Name != "redpact-merge" {
		t.Fatalf("name = %q, want redpact-merge", manifest.Name)
	}
	skills, err := fs.ReadDir(Plugins, MergePlugin+"/skills")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range skills {
		names = append(names, s.Name())
		if data := read(t, MergePlugin+"/skills/"+s.Name()+"/SKILL.md"); !strings.HasPrefix(data, "---\nname: "+s.Name()+"\ndescription: ") {
			t.Errorf("%s/SKILL.md does not open with its name and description", s.Name())
		}
	}
	if want := []string{"repair-tests", "resolve-conflicts"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("skills = %q, want %q", names, want)
	}
}

// Anthropic's plugin directory and Claude Code look for the manifest in
// .claude-plugin/, while the Agent Plugins 1.0 manifest sits at the root.
// Both describe the same plugin, so they differ only in the schema
// line and the link to the privacy policy.
func TestClaudeManifestMatchesThePlugin(t *testing.T) {
	var root, claude map[string]any
	decode(t, []byte(read(t, EntryPlugin+"/plugin.json")), &root)
	decode(t, []byte(read(t, EntryPlugin+"/.claude-plugin/plugin.json")), &claude)
	delete(root, "$schema")
	if _, ok := claude["$schema"]; ok {
		t.Error(".claude-plugin/plugin.json names a schema; Claude's manifest has none")
	}
	// Only Claude's directory reads this one.
	if want := "https://github.com/wo658/redpact/blob/main/plugin/README.md#your-data"; claude["privacyPolicyUrl"] != want {
		t.Errorf("privacyPolicyUrl = %v, want %s", claude["privacyPolicyUrl"], want)
	}
	delete(claude, "privacyPolicyUrl")
	if !strings.Contains(readFile(t, EntryPlugin+"/README.md"), "\n## Your data\n") {
		t.Error("the plugin README has no section Your data, which privacyPolicyUrl opens")
	}
	if !reflect.DeepEqual(root, claude) {
		t.Errorf(".claude-plugin/plugin.json = %v, want the root manifest without its schema: %v", claude, root)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func decode(t *testing.T, data []byte, v any) {
	t.Helper()
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(v); err != nil {
		t.Fatal(err)
	}
}

// Plugin directories take the folder as it is in the repository and refuse
// one that holds code or a second plugin, so what the binary needs of its
// own lives outside.
func TestPluginFolderHoldsOnlyThePlugin(t *testing.T) {
	err := filepath.WalkDir(EntryPlugin, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".claude-plugin" && file != filepath.Join(EntryPlugin, ".claude-plugin") {
				t.Errorf("%s is the manifest of a second plugin", file)
			}
			return nil
		}
		switch filepath.Ext(file) {
		case ".md", ".json", ".png":
		default:
			t.Errorf("%s is neither text for agents nor an image", file)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
