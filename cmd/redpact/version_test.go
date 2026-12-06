package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestBuildVersion(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a := write("a", "binary one")
	same := write("same", "binary one")
	b := write("b", "binary two")

	if got := buildVersion("1.2.0", a); got != "1.2.0" {
		t.Fatalf("release version = %q, want it unchanged", got)
	}
	devA := buildVersion(devVersion, a)
	if !regexp.MustCompile(`^dev\+[0-9a-f]{12}$`).MatchString(devA) {
		t.Fatalf("dev version = %q, want dev+ and 12 hex characters", devA)
	}
	if got := buildVersion(devVersion, same); got != devA {
		t.Fatalf("same content gives %q, want %q", got, devA)
	}
	if got := buildVersion(devVersion, b); got == devA {
		t.Fatalf("different content gives the same version %q", got)
	}
	if got := buildVersion(devVersion, filepath.Join(dir, "missing")); got != devVersion {
		t.Fatalf("unreadable binary gives %q, want plain %q", got, devVersion)
	}
}
