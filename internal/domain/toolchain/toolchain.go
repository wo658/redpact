// Package toolchain proposes test commands from the build files a project
// already has, so connecting a project needs no hand-written settings.
package toolchain

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
)

// Folder is what a scan found in one folder of the project.
type Folder struct {
	// Dir is the folder relative to the project root, with slashes; empty is
	// the root.
	Dir string
	// Files are the names of the regular files directly in the folder.
	Files []string
	// PackageJSON is the folder's package.json, or nil when it has none.
	PackageJSON []byte
}

// Snapshot is a scanned project: its root and the folders right below it.
type Snapshot struct {
	Folders []Folder
}

// Test is one proposed test command.
type Test struct {
	Name    string
	Dir     string
	Command string
}

// npmPlaceholder is the test script `npm init` writes; it always fails.
const npmPlaceholder = `echo "Error: no test specified" && exit 1`

type found struct {
	tool    string
	dir     string
	command string
}

// Detect proposes one test per build tool per folder, in folder order. A
// tool found at the root covers the same tool in the folders below it, since
// Gradle builds, Go modules and npm workspaces run their parts from the root.
func Detect(s Snapshot) []Test {
	var root Folder
	for _, f := range s.Folders {
		if f.Dir == "" {
			root = f
		}
	}
	var all []found
	atRoot := map[string]bool{}
	for _, f := range s.Folders {
		for _, hit := range detectFolder(f, root) {
			if f.Dir == "" {
				atRoot[hit.tool] = true
			} else if atRoot[hit.tool] {
				continue
			}
			all = append(all, hit)
		}
	}
	return name(all)
}

func detectFolder(f, root Folder) []found {
	has := func(names ...string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return slices.Contains(f.Files, n) })
	}
	var out []found
	add := func(tool, command string) {
		out = append(out, found{tool: tool, dir: f.Dir, command: command})
	}
	if has("go.mod") {
		add("go", "go test ./...")
	}
	switch {
	case has("gradlew"):
		add("gradle", "./gradlew test")
	case has("build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"):
		add("gradle", "gradle test")
	}
	switch {
	case has("mvnw"):
		add("maven", "./mvnw test")
	case has("pom.xml"):
		add("maven", "mvn test")
	}
	if hasTestScript(f.PackageJSON) {
		add("npm", packageManager(f, root)+" test")
	}
	if has("Cargo.toml") {
		add("cargo", "cargo test")
	}
	switch {
	case has("uv.lock"):
		add("pytest", "uv run pytest")
	case has("pyproject.toml", "pytest.ini"):
		add("pytest", "pytest")
	}
	return out
}

func hasTestScript(pkg []byte) bool {
	if pkg == nil {
		return false
	}
	var p struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(pkg, &p); err != nil {
		return false
	}
	script := strings.TrimSpace(p.Scripts["test"])
	return script != "" && script != npmPlaceholder
}

// packageManager follows the lockfile in the folder, then the one at the
// root, where a workspace keeps it.
func packageManager(f, root Folder) string {
	for _, folder := range []Folder{f, root} {
		for _, pm := range []struct{ lock, cmd string }{
			{"pnpm-lock.yaml", "pnpm"},
			{"yarn.lock", "yarn"},
			{"bun.lock", "bun run"},
			{"bun.lockb", "bun run"},
			{"package-lock.json", "npm"},
		} {
			if slices.Contains(folder.Files, pm.lock) {
				return pm.cmd
			}
		}
	}
	return "npm"
}

// name gives a lone test the conventional name unit; otherwise a root test is
// named by its tool and a folder's test by its folder.
func name(all []found) []Test {
	if len(all) == 0 {
		return nil
	}
	if len(all) == 1 {
		return []Test{{Name: "unit", Dir: all[0].dir, Command: all[0].command}}
	}
	used := map[string]bool{}
	out := make([]Test, 0, len(all))
	for _, f := range all {
		n := f.tool
		if f.dir != "" {
			n = slug(path.Base(f.dir))
		}
		if used[n] {
			n += "-" + f.tool
		}
		used[n] = true
		out = append(out, Test{Name: n, Dir: f.dir, Command: f.command})
	}
	return out
}

// slug lowercases a folder name and joins its words with hyphens, so the
// name is easy to type in `redpact test <name>`.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			continue
		}
		dash = true
	}
	if b.Len() == 0 {
		return "test"
	}
	return b.String()
}

// WorkspaceImage selects a starting image for a new repository. A proposal
// can specify its own workspace image for a pinned or mixed toolchain.
func WorkspaceImage(s Snapshot) string {
	images := map[string]string{
		"go": "golang:1.26", "gradle": "gradle:8-jdk21", "maven": "maven:3-eclipse-temurin-21",
		"npm": "node:24-slim", "cargo": "rust:1", "pytest": "python:3.13",
	}
	var image string
	for _, folder := range s.Folders {
		for _, hit := range detectFolder(folder, Folder{}) {
			candidate := images[hit.tool]
			if hit.command == "./gradlew test" || hit.command == "./mvnw test" {
				candidate = "eclipse-temurin:21-jdk"
			}
			if image != "" && candidate != image {
				return "alpine:3"
			}
			image = candidate
		}
	}
	if image == "" {
		return "alpine:3"
	}
	return image
}
