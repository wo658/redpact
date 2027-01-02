package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
)

// fakeWorktrees reads a worktree's settings the way runner.Tester does.
type fakeWorktrees struct {
	loaded runner.Loaded
	err    error
	asked  []string
	// plan and planErr are what Check answers; planned are its requests.
	plan    runner.Plan
	planErr error
	planned []runner.Request
}

func (f *fakeWorktrees) Settings(_ context.Context, dir string) (runner.Loaded, error) {
	f.asked = append(f.asked, dir)
	return f.loaded, f.err
}

func (f *fakeWorktrees) Check(_ context.Context, req runner.Request) (runner.Plan, error) {
	f.planned = append(f.planned, req)
	return f.plan, f.planErr
}

// The runtime finds the worktree, checks the summary against the settings,
// reads or submits the report and writes the whole answer.
func TestResultRoute(t *testing.T) {
	// The report is the route's checkout's, whose worktree is root.
	const root, id = "/wt/a", "aaaaaaaaaaaa"
	valid := runner.Loaded{Root: root}
	markdown := runner.Loaded{Root: root, Settings: config.Settings{Report: config.Report{Format: config.FormatMarkdown}}}
	korean := runner.Loaded{Root: root, Settings: config.Settings{Report: config.Report{Language: "ko", Format: config.FormatHTML}}}
	tests := []struct {
		name      string
		checkout  string
		body      string
		loaded    runner.Loaded
		loadErr   error
		machine   config.Local
		reportErr error
		want      int
		wantCode  string
		wantMsg   string
		// wantFormat is the format reportSettings names, "" for none.
		wantFormat string
		wantCall   string
	}{
		{name: "read", body: `{}`, loaded: valid, want: 200, wantCall: "get " + id},
		{name: "submit a summary", body: `{"summary":"<p>done</p>","submit":true}`, loaded: valid, want: 200, wantCall: `submit aaaaaaaaaaaa "<p>done</p>" html`},
		{name: "a file's name tells its format", body: `{"summary":"<h1>Done</h1>","file":"report.html","submit":true}`, loaded: valid, want: 200, wantCall: `submit aaaaaaaaaaaa "<h1>Done</h1>" html`},
		{name: "the repository's settings come before the machine's", body: `{"summary":"## Done","submit":true}`, loaded: markdown, machine: config.Local{Report: config.Report{Format: config.FormatHTML}}, want: 200, wantCall: `submit aaaaaaaaaaaa "## Done" markdown`},
		{name: "the machine's settings apply when the repository has none", body: `{"summary":"## Done","submit":true}`, loaded: valid, machine: config.Local{Report: config.Report{Format: config.FormatAny}}, want: 200, wantCall: `submit aaaaaaaaaaaa "## Done" markdown`},
		{
			name: "an empty summary", body: `{"summary":" \n","submit":true}`, loaded: valid, want: 400,
			wantCode: "invalid_request", wantMsg: "the summary is empty",
			wantFormat: "html",
		},
		{
			name: "a summary file the CLI could not read", body: `{"file":"notes.md","fileError":"open /wt/a/notes.md: no such file or directory","submit":true}`, loaded: korean, want: 400,
			wantCode: "invalid_request", wantMsg: "cannot read the summary file: open /wt/a/notes.md: no such file or directory",
			wantFormat: "html",
		},
		{
			name: "an empty summary outside a worktree is refused as empty", body: `{"summary":"","submit":true}`,
			loadErr: &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")}, want: 400,
			wantCode: "invalid_request", wantMsg: "the summary is empty",
			wantFormat: "html",
		},
		{
			name: "markdown where the settings ask for html", body: `{"summary":"## Done","file":"notes.md","submit":true}`, loaded: korean, want: 400,
			wantCode: "invalid_request", wantMsg: "the settings ask for html reports, and notes.md is markdown",
			wantFormat: "html",
		},
		{
			name: "html where the settings ask for markdown", body: `{"summary":"<p>done</p>","submit":true}`, loaded: markdown, want: 400,
			wantCode: "invalid_request", wantMsg: "the settings ask for markdown reports, and the summary is html",
			wantFormat: "markdown",
		},
		{name: "reading needs no format", body: `{}`, loaded: markdown, want: 200, wantCall: "get " + id},
		{
			name: "outside a worktree", body: `{}`, loadErr: &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")}, want: 422,
			wantCode: "no_worktree", wantMsg: "not a git repository",
		},
		{
			name: "git cannot run", body: `{}`, loadErr: &runner.Error{Code: runner.GitMissing, Err: errors.New("git cannot run")}, want: 503,
			wantCode: "git_missing", wantMsg: "git cannot run",
		},
		{name: "a worktree not set up still has its report", body: `{}`, loaded: valid, loadErr: &runner.Error{Code: runner.NotSetup, Err: errors.New("missing")}, want: 200, wantCall: "get " + id},
		{
			name: "no run yet", body: `{}`, loaded: valid, reportErr: report.ErrNotFound, want: 422, wantCall: "get " + id,
			wantCode: "not_tested", wantMsg: "this worktree has no run yet: /wt/a",
		},
		{
			name: "a summary before any run", body: `{"summary":"<p>s</p>","submit":true}`, loaded: valid, reportErr: fmt.Errorf("%w: /wt/a", report.ErrNotTested), want: 422, wantCall: `submit aaaaaaaaaaaa "<p>s</p>" html`,
			wantCode: "not_tested", wantMsg: "this worktree has no run yet: /wt/a",
		},
		{
			name: "changes not committed", body: `{"summary":"<p>s</p>","submit":true}`, loaded: valid, reportErr: fmt.Errorf("%w: commit them first", report.ErrUncommitted), want: 409, wantCall: `submit aaaaaaaaaaaa "<p>s</p>" html`,
			wantCode: "uncommitted",
		},
		{name: "a broken store", body: `{}`, loaded: valid, reportErr: errors.New("disk on fire"), want: 500, wantCall: "get " + id, wantCode: "internal", wantMsg: "disk on fire"},
		{
			// Finding the checkout adds it; a report still sums up tested work.
			name: "a checkout never tested", checkout: "cccccccccccc", body: `{}`, loaded: runner.Loaded{Root: "/wt/c"}, want: 422,
			wantCode: "not_tested", wantMsg: "this worktree has no run yet: /wt/c",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.worktrees.loaded, s.worktrees.err = tt.loaded, tt.loadErr
			s.machine = tt.machine
			s.reports.err, s.reports.all = tt.reportErr, true
			checkout := tt.checkout
			if checkout == "" {
				checkout = "aaaaaaaaaaaa"
			}
			resp := s.do(t, http.MethodPost, "/api/v1/agent/checkouts/"+checkout+":submitReport", tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			var out ResultOutput
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatal(err)
			}
			var calls []string
			if tt.wantCall != "" {
				calls = []string{tt.wantCall}
			}
			if !slices.Equal(s.reports.calls, calls) {
				t.Fatalf("calls = %q, want %q", s.reports.calls, calls)
			}
			if tt.wantCode == "" {
				if out.View == nil {
					t.Fatalf("answer = %s, want a report", body)
				}
				link := s.URL + "/#/reports/" + out.ID
				if !out.OK || out.Error != nil || out.Link != link {
					t.Fatalf("answer = %s, want ok with link %s", body, link)
				}
				return
			}
			if out.OK || out.Error == nil || out.Error.Code != tt.wantCode || out.View != nil || formatOf(out) != tt.wantFormat {
				t.Fatalf("answer = %s, want error %s with reportSettings for %q", body, tt.wantCode, tt.wantFormat)
			}
			if tt.wantMsg != "" && out.Error.Message != tt.wantMsg {
				t.Fatalf("message = %q, want %q", out.Error.Message, tt.wantMsg)
			}
		})
	}
}

// formatOf is the format an answer's reportSettings names, "" for none.
func formatOf(out ResultOutput) string {
	if out.ReportSettings == nil {
		return ""
	}
	return out.ReportSettings.Format
}
