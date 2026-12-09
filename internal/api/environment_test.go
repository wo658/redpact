package api

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/setup"
)

// fakeEnvironment answers a fixed state and remembers whether each call
// asked for a fresh one.
type fakeEnvironment struct {
	fresh []bool
}

func (f *fakeEnvironment) State(_ context.Context, fresh bool) setup.Environment {
	f.fresh = append(f.fresh, fresh)
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	report := setup.Report{OK: true, Checks: []setup.Check{{Name: "docker", Kind: setup.KindDocker, Level: setup.LevelWarning, Detail: "no Docker host answered", Install: "Start Docker."}}}
	return setup.NewEnvironment(report, setup.Runtime{Version: "1.2.3", OS: "darwin", Arch: "arm64", PID: 7, StartedAt: at}, nil, at)
}

func TestEnvironment(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		wantFresh []bool
	}{
		{name: "polled", path: "/api/v1/environment", wantFresh: []bool{false}},
		{name: "checked anew", path: "/api/v1/environment?fresh=1", wantFresh: []bool{true}},
		{name: "fresh=0 reads the cache", path: "/api/v1/environment?fresh=0", wantFresh: []bool{false}},
		{name: "fresh=true checks anew", path: "/api/v1/environment?fresh=true", wantFresh: []bool{true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			resp := s.do(t, "GET", tt.path, "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d: %s", resp.StatusCode, body)
			}
			if !reflect.DeepEqual(s.environ.fresh, tt.wantFresh) {
				t.Fatalf("fresh = %v, want %v", s.environ.fresh, tt.wantFresh)
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"ok", "checkedAt", "runtime", "docker", "checks", "next", "unset"} {
				if _, ok := got[key]; !ok {
					t.Errorf("environment has no %q: %s", key, body)
				}
			}
			wantDocker := map[string]any{"reachable": false, "addr": "", "reason": "no Docker host answered", "fix": "Start Docker."}
			if !reflect.DeepEqual(got["docker"], wantDocker) || got["ok"] != false {
				t.Fatalf("environment = %s", body)
			}
		})
	}
}
