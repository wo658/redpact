// Package webtypes checks that the web UI's generated API types match the Go
// types the runtime encodes. It has no code of its own: tygo writes the
// types, and this test fails when someone changed a Go type and forgot to
// regenerate them.
package webtypes

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	generated  = "web/src/api/generated"
	regenerate = "go tool -modfile=tools/go.mod tygo generate"
)

func TestGeneratedTypesAreFresh(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(root, "tygo.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// go test caches a result by the files the test itself opens, not those
	// tygo reads; reading the Go sources here makes a changed type rerun it.
	readGoSources(t, filepath.Join(root, "internal"))

	out := t.TempDir()
	paths := regexp.MustCompile(`(?m)^(\s*output_path:\s*)` + regexp.QuoteMeta(generated) + `/`)
	if !paths.Match(config) {
		t.Fatalf("tygo.yaml writes nothing into %s", generated)
	}
	redirected := paths.ReplaceAll(config, []byte("${1}"+filepath.ToSlash(out)+"/"))
	configPath := filepath.Join(out, "tygo.yaml")
	if err := os.WriteFile(configPath, redirected, 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "tool", "-modfile=tools/go.mod", "tygo", "generate", "--config", configPath)
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tygo generate: %v\n%s", err, output)
	}

	want := tsFiles(t, out)
	got := tsFiles(t, filepath.Join(root, generated))
	for _, name := range union(want, got) {
		fresh, _ := os.ReadFile(filepath.Join(out, name))
		committed, _ := os.ReadFile(filepath.Join(root, generated, name))
		if string(fresh) != string(committed) {
			t.Errorf("%s/%s is not what tygo generates from the Go types; run `%s` at the repository root", generated, name, regenerate)
		}
	}
}

func readGoSources(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		_, err = os.ReadFile(path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func tsFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".ts") {
			names = append(names, e.Name())
		}
	}
	return names
}

func union(a, b []string) []string {
	all := slices.Concat(a, b)
	slices.Sort(all)
	return slices.Compact(all)
}
