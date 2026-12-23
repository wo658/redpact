package setup

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
)

func TestExecutableVersion(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) Executable {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
		return Executable{Path: path}
	}
	a := write("a", "binary one")
	same := write("same", "binary one")
	b := write("b", "binary two")

	if got := a.Version("1.2.0"); got != "1.2.0" {
		t.Fatalf("release version = %q, want it unchanged", got)
	}
	devA := a.Version(DevVersion)
	if !regexp.MustCompile(`^dev\+[0-9a-f]{12}$`).MatchString(devA) {
		t.Fatalf("dev version = %q, want dev+ and 12 hex characters", devA)
	}
	if got := same.Version(DevVersion); got != devA {
		t.Fatalf("same content gives %q, want %q", got, devA)
	}
	if got := b.Version(DevVersion); got == devA {
		t.Fatalf("different content gives the same version %q", got)
	}
	if got := (Executable{Path: filepath.Join(dir, "missing")}).Version(DevVersion); got != DevVersion {
		t.Fatalf("unreadable binary gives %q, want plain %q", got, DevVersion)
	}
}

func TestNewUpdateService(t *testing.T) {
	for _, tc := range []struct {
		name       string
		release    string
		mirror     string
		wantURL    string
		fromSource bool
	}{
		{name: "a release follows the latest one", release: "v1.2.0", wantURL: LatestURL},
		{name: "a mirror replaces the latest one", release: "v1.2.0", mirror: "https://mirror.example/redpact", wantURL: "https://mirror.example/redpact"},
		{name: "an edge build follows edge", release: "v1.3.0-edge.4", wantURL: EdgeURL},
		{name: "a mirror replaces edge", release: "v1.3.0-edge.4", mirror: "https://mirror.example/redpact", wantURL: "https://mirror.example/redpact"},
		{name: "another prerelease follows the latest one", release: "v1.3.0-rc.1", wantURL: LatestURL},
		{name: "a build from source", release: DevVersion, wantURL: LatestURL, fromSource: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := NewUpdateService(tc.release, "current", "/bin/redpact", tc.mirror)
			ch, ok := got.Source.(Channel)
			if !ok {
				t.Fatalf("source = %T, want a Channel", got.Source)
			}
			if ch.BaseURL != tc.wantURL || ch.OS != runtime.GOOS || ch.Arch != runtime.GOARCH || ch.Client == nil {
				t.Fatalf("channel = %+v, want %s for this system", ch, tc.wantURL)
			}
			if got.Current != "current" || got.FromSource != tc.fromSource || got.Binary != (Executable{Path: "/bin/redpact"}) {
				t.Fatalf("service = %+v", got)
			}
		})
	}
}

func TestNewUpdateServiceRefusesASourceBuild(t *testing.T) {
	// A dev build never reaches the network: its checkout decides what it runs.
	svc := NewUpdateService(DevVersion, "dev+abc", "/bin/redpact", "http://127.0.0.1:1")
	svc.Source.(Channel).Client.Transport = refuse{t}
	if _, err := svc.Apply(context.Background()); !errors.Is(err, ErrFromSource) {
		t.Fatalf("Apply = %v, want ErrFromSource", err)
	}
}

// refuse fails the test on any request.
type refuse struct{ t *testing.T }

func (r refuse) RoundTrip(req *http.Request) (*http.Response, error) {
	r.t.Errorf("requested %s", req.URL)
	return nil, errors.New("no network")
}
