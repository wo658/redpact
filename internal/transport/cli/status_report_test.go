package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/report"
	"github.com/wo658/redpact/internal/domain/testdef"
)

type fakeReportReader struct {
	report *StatusReport
	err    error
	root   string
}

func (f *fakeReportReader) Report(_ context.Context, root string) (*StatusReport, error) {
	f.root = root
	return f.report, f.err
}

// Status shows the stored report without the runtime; open change requests
// come first in next (decision 0014).
func TestStatusReport(t *testing.T) {
	valid := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]testdef.Def{"unit": {}}}}
	settings := `"settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]}`
	tests := []struct {
		name     string
		loaded   runner.Loaded
		err      error
		reader   *fakeReportReader
		wantCode int
		want     string
	}{
		{
			name:   "no report stored",
			loaded: valid,
			reader: &fakeReportReader{},
			want:   `{"ok":true,"worktree":"/repo",` + settings + `,"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
		},
		{
			name:   "a report in review",
			loaded: valid,
			reader: &fakeReportReader{report: &StatusReport{State: report.Review, Version: 2, ChangeRequests: []string{}}},
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"review","version":2,"changeRequests":[]},
				"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
		},
		{
			name:   "open change requests",
			loaded: valid,
			reader: &fakeReportReader{report: &StatusReport{State: report.Draft, Version: 1, ChangeRequests: []string{"rename it", "add a test"}}},
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"draft","version":1,"changeRequests":["rename it","add a test"]},
				"next":"A person asked for changes: \"rename it\"; \"add a test\". Make them, then run ` + "`redpact test --full`" + ` and submit a new summary with ` + "`redpact result --summary-file <file>`" + `. Write the report as one HTML page that helps a person understand the work, made as ` + "`redpact guide report`" + ` says."}`,
		},
		{
			name:   "a report that cannot be read does not stop status",
			loaded: valid,
			reader: &fakeReportReader{err: errors.New("disk on fire")},
			want:   `{"ok":true,"worktree":"/repo",` + settings + `,"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
		},
		{
			name:     "change requests come before a settings problem",
			loaded:   runner.Loaded{Root: "/repo"},
			err:      &runner.Error{Code: runner.SettingsInvalid, Err: errors.New("bad key")},
			reader:   &fakeReportReader{report: &StatusReport{State: report.Draft, Version: 1, ChangeRequests: []string{"rename it"}}},
			wantCode: ExitInput,
			want: `{"ok":false,"worktree":"/repo","settings":{"found":true,"valid":false,"tests":[],"warnings":[]},
				"report":{"state":"draft","version":1,"changeRequests":["rename it"]},
				"error":{"code":"settings_invalid","message":"bad key"},
				"next":"A person asked for changes: \"rename it\". Fix .redpact/settings.json as error.message says, then run ` + "`redpact status`" + ` again."}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			env := Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Settings: &fakeSettings{loaded: tt.loaded, err: tt.err}, Reports: tt.reader}
			if code := Run(context.Background(), []string{"status"}, env); code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if tt.reader.root != "/repo" {
				t.Fatalf("report read for %q, want the worktree root", tt.reader.root)
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
}
