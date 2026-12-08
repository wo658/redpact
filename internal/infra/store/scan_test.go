package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/domain/toolchain"
)

func TestScan(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module x")
	write("web/package.json", `{"scripts": {}}`)
	write("web/src/deep/package.json", "{}")
	write("api/build.gradle.kts", "")
	write("node_modules/pkg/package.json", "{}")
	write(".github/workflows/ci.yml", "")
	write("testdata/fixture/go.mod", "")
	write("empty/.keep", "")

	got, err := FS{}.Scan(root)
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	want := toolchain.Snapshot{Folders: []toolchain.Folder{
		{Dir: "", Files: []string{"go.mod"}},
		{Dir: "api", Files: []string{"build.gradle.kts"}},
		{Dir: "empty", Files: []string{".keep"}},
		{Dir: "web", Files: []string{"package.json"}, PackageJSON: []byte(`{"scripts": {}}`)},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Scan() = %#v\nwant %#v", got, want)
	}
}
