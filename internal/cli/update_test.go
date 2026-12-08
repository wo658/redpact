package cli

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/setup"
)

type fakeUpdater struct {
	status  setup.Status
	err     error
	applied bool
}

func (f *fakeUpdater) Check(context.Context) (setup.Status, error) { return f.status, f.err }

func (f *fakeUpdater) Apply(context.Context) (setup.Status, error) {
	f.applied = true
	st := f.status
	st.Updated = st.Available
	return st, f.err
}

func TestUpdate(t *testing.T) {
	newer := setup.Status{Current: "main-aaa1111", Latest: "main-bbb2222", Available: true}
	same := setup.Status{Current: "main-aaa1111", Latest: "main-aaa1111"}
	tests := []struct {
		name        string
		args        []string
		updater     *fakeUpdater
		wantCode    int
		wantOut     string
		wantApplied bool
	}{
		{name: "installs a newer build", updater: &fakeUpdater{status: newer}, wantOut: "Updated redpact main-aaa1111 → main-bbb2222", wantApplied: true},
		{name: "already up to date", updater: &fakeUpdater{status: same}, wantOut: "up to date (main-aaa1111)", wantApplied: true},
		{name: "check only", args: []string{"--check"}, updater: &fakeUpdater{status: newer}, wantOut: "main-bbb2222 is available"},
		{name: "built from source", updater: &fakeUpdater{err: setup.ErrFromSource}, wantCode: ExitEnv, wantOut: "built from source", wantApplied: true},
		{name: "network error", updater: &fakeUpdater{err: errors.New("download failed")}, wantCode: ExitEnv, wantOut: "download failed", wantApplied: true},
		{name: "unknown flag", args: []string{"--force"}, updater: &fakeUpdater{}, wantCode: ExitInput, wantOut: "unexpected argument"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			env := Env{Stdout: &stdout, Stderr: &stderr, Updater: tt.updater}
			code := Run(context.Background(), append([]string{"update"}, tt.args...), env)
			if code != tt.wantCode {
				t.Fatalf("code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if out := stdout.String() + stderr.String(); !strings.Contains(out, tt.wantOut) {
				t.Fatalf("output = %q, want it to contain %q", out, tt.wantOut)
			}
			if tt.updater.applied != tt.wantApplied {
				t.Fatalf("applied = %v, want %v", tt.updater.applied, tt.wantApplied)
			}
		})
	}
}

func TestRuntimeUpdaterRestartsTheRuntime(t *testing.T) {
	newer := setup.Status{Current: "v1", Latest: "v2", Available: true}
	same := setup.Status{Current: "v1", Latest: "v1"}
	// current answers health checks as a runtime of v2.
	current := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"version": "v2"}`))
	}))
	defer current.Close()
	for _, tc := range []struct {
		name string
		// addr is the runtime runtime.json names; empty writes none.
		addr      string
		status    setup.Status
		spawnErr  error
		wantSpawn bool
		wantLog   string
	}{
		{name: "nothing was updated", addr: "127.0.0.1:1", status: same},
		{name: "no runtime runs", status: newer},
		{name: "the runtime runs the new build", addr: strings.TrimPrefix(current.URL, "http://"), status: newer, wantLog: "redpact: the runtime now runs v2\n"},
		{name: "the runtime cannot start", addr: "127.0.0.1:1", status: newer, spawnErr: errors.New("no binary"), wantSpawn: true, wantLog: "redpact: the runtime was not restarted: cannot start the runtime: no binary\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if tc.addr != "" {
				if err := api.WriteInfo(home, api.Info{Version: "v1", PID: 1, Addr: tc.addr}); err != nil {
					t.Fatal(err)
				}
			}
			spawned := false
			var log bytes.Buffer
			u := RuntimeUpdater{
				Updater: &fakeUpdater{status: tc.status},
				Home:    home,
				Spawn: func() error {
					spawned = true
					return tc.spawnErr
				},
				Log: &log,
			}
			st, err := u.Apply(context.Background())
			if err != nil || st.Updated != tc.status.Available {
				t.Fatalf("Apply = %+v, %v; want the updater's status", st, err)
			}
			if spawned != tc.wantSpawn || log.String() != tc.wantLog {
				t.Fatalf("spawned = %v, log = %q; want %v, %q", spawned, log.String(), tc.wantSpawn, tc.wantLog)
			}
		})
	}
}
