package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/wo658/redpact/internal/domain/config"
)

func TestReportStyle(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"report": {"language": "ko", "format": "markdown"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var asked string
	repo := func(_ context.Context, dir string) config.Report {
		asked = dir
		return config.Report{Format: config.FormatAny}
	}
	got := reportStyle(home, repo)(context.Background(), "/repo")
	if asked != "/repo" {
		t.Fatalf("settings read for %q, want /repo", asked)
	}
	if want := (config.Report{Language: "ko", Format: config.FormatAny}); got != want {
		t.Fatalf("style = %+v, want %+v", got, want)
	}

	none := func(context.Context, string) config.Report { return config.Report{} }
	if got := reportStyle("", none)(context.Background(), "/repo"); got != (config.Report{Format: config.FormatHTML}) {
		t.Fatalf("style without a data folder = %+v, want the html default", got)
	}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "config.json"), []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := reportStyle(broken, none)(context.Background(), "/repo"); got != (config.Report{Format: config.FormatHTML}) {
		t.Fatalf("style with a broken config.json = %+v, want the html default", got)
	}
}
