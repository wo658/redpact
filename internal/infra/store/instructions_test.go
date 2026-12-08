package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/domain/instruction"
)

func TestInstructions(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("b.md", "second")
	write("a.md", "first")
	write("notes.txt", "not markdown")
	if err := os.Mkdir(filepath.Join(dir, "more.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := FS{}.Instructions(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []instruction.File{{Name: "a.md", Text: "first"}, {Name: "b.md", Text: "second"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Instructions = %+v, want %+v", got, want)
	}

	if got, err := (FS{}).Instructions(filepath.Join(dir, "missing")); err != nil || got != nil {
		t.Fatalf("a missing folder = %+v, %v; want nothing", got, err)
	}
}
