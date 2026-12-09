// Package webtypes checks that the web UI's generated API types match the Go
// types the runtime encodes. It has no code of its own: tygo writes the
// types, and this test fails when someone changed a Go type and forgot to
// regenerate them.
package webtypes

import (
	"go/ast"
	"go/parser"
	"go/token"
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

// tygo also turns a group of untyped constants into a union named for
// their common prefix, a type Go never declared. Every union must be a
// type of its package, so the web narrows only on real enums.
func TestUnionsAreGoTypes(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(root, "tygo.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	packages := regexp.MustCompile(`(?m)^\s*- path: github\.com/wo658/redpact/(internal/\w+)\n\s*output_path: (`+regexp.QuoteMeta(generated)+`/\w+\.ts)$`).FindAllStringSubmatch(string(config), -1)
	if len(packages) == 0 {
		t.Fatal("tygo.yaml lists no package")
	}
	unions := regexp.MustCompile(`(?m)^export type (\w+) = typeof `)
	for _, p := range packages {
		ts, err := os.ReadFile(filepath.Join(root, p[2]))
		if err != nil {
			t.Fatal(err)
		}
		types := goTypes(t, filepath.Join(root, p[1]))
		for _, m := range unions.FindAllStringSubmatch(string(ts), -1) {
			if !slices.Contains(types, m[1]) {
				t.Errorf("%s: union %s is no Go type of %s; give its constants a type, or move them out of the files tygo reads", p[2], m[1], p[1])
			}
		}
	}
}

func isIdent(e ast.Expr) bool {
	_, ok := e.(*ast.Ident)
	return ok
}

// goTypes lists the types declared in the Go files of dir as another
// named type.
func goTypes(t *testing.T, dir string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	fset := token.NewFileSet()
	for _, path := range paths {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			gen, ok := d.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				// Only a type named for another, such as string, can
				// have constants; a union named for a struct or an
				// interface is a group that only shares its name.
				if s := spec.(*ast.TypeSpec); isIdent(s.Type) {
					types = append(types, s.Name.Name)
				}
			}
		}
	}
	return types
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
