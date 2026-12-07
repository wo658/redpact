package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/app/update"
)

type fakeUpdater struct {
	status  update.Status
	err     error
	applied bool
}

func (f *fakeUpdater) Check(context.Context) (update.Status, error) { return f.status, f.err }

func (f *fakeUpdater) Apply(context.Context) (update.Status, error) {
	f.applied = true
	st := f.status
	st.Updated = st.Available
	return st, f.err
}

func TestUpdate(t *testing.T) {
	newer := update.Status{Current: "main-aaa1111", Latest: "main-bbb2222", Available: true}
	same := update.Status{Current: "main-aaa1111", Latest: "main-aaa1111"}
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
		{name: "built from source", updater: &fakeUpdater{err: update.ErrFromSource}, wantCode: ExitEnv, wantOut: "built from source", wantApplied: true},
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
