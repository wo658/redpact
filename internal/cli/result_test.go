package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
)

type fakeReporter struct {
	view report.View
	link string
	err  error
	req  ResultRequest
	n    int
}

func (f *fakeReporter) Result(_ context.Context, req ResultRequest) (Reported, error) {
	f.req = req
	f.n++
	if f.err != nil {
		return Reported{}, f.err
	}
	return Reported{Report: f.view, Link: f.link}, nil
}

type codedError struct{ code, message string }

func (e codedError) Error() string     { return e.message }
func (e codedError) ErrorCode() string { return e.code }

func TestResultRequest(t *testing.T) {
	files := map[string]string{"/repo/sub/notes.md": "from a file\n", "/abs/notes.md": "absolute\n", "/repo/sub/report.html": "<h1>Done</h1>\n"}
	anyFormat := config.Report{Format: config.FormatAny}
	tests := []struct {
		name string
		args []string
		// style is the report settings; zero means any format.
		style    config.Report
		want     ResultRequest
		wantCode int
		// wantError is the error code printed without asking the runtime.
		wantError string
	}{
		{name: "read only", args: nil, want: ResultRequest{Dir: "/repo/sub"}},
		{name: "summary text", args: []string{"--summary", "what and why"}, want: ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "what and why", Format: "markdown"}},
		{name: "summary with an equals sign", args: []string{"--summary=what and why"}, want: ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "what and why", Format: "markdown"}},
		{name: "summary file, relative to the folder", args: []string{"--summary-file", "notes.md"}, want: ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "from a file\n", Format: "markdown"}},
		{name: "summary file, absolute", args: []string{"--summary-file=/abs/notes.md"}, want: ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "absolute\n", Format: "markdown"}},
		{name: "html file", args: []string{"--summary-file", "report.html"}, style: config.Report{Format: config.FormatHTML}, want: ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "<h1>Done</h1>\n", Format: "html"}},
		{name: "inline html", args: []string{"--summary", "<p>done</p>"}, want: ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "<p>done</p>", Format: "html"}},
		{name: "markdown where the settings ask for html", args: []string{"--summary-file", "notes.md"}, style: config.Report{Language: "ko", Format: config.FormatHTML}, wantCode: ExitInput, wantError: "invalid_request"},
		{name: "html where the settings ask for markdown", args: []string{"--summary-file", "report.html"}, style: config.Report{Format: config.FormatMarkdown}, wantCode: ExitInput, wantError: "invalid_request"},
		{name: "reading needs no format", args: nil, style: config.Report{Format: config.FormatHTML}, want: ResultRequest{Dir: "/repo/sub"}},
		{name: "summary file that cannot be read", args: []string{"--summary-file", "missing.md"}, wantCode: ExitInput, wantError: "invalid_request"},
		{name: "both flags", args: []string{"--summary", "s", "--summary-file", "notes.md"}, wantCode: ExitInput},
		{name: "a flag without its value", args: []string{"--summary"}, wantCode: ExitInput},
		{name: "an unknown flag", args: []string{"--approve"}, wantCode: ExitInput},
		{name: "an argument", args: []string{"notes.md"}, wantCode: ExitInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reporter := &fakeReporter{}
			var stdout, stderr bytes.Buffer
			style := tt.style
			if style == (config.Report{}) {
				style = anyFormat
			}
			env := Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Reporter: reporter, ReportStyle: func(context.Context, string) config.Report { return style }, ReadFile: func(path string) ([]byte, error) {
				data, ok := files[path]
				if !ok {
					return nil, fs.ErrNotExist
				}
				return []byte(data), nil
			}}
			code := Run(context.Background(), append([]string{"result"}, tt.args...), env)
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if tt.wantCode != ExitPassed {
				if reporter.n != 0 {
					t.Fatalf("the runtime was asked %+v, want no request", reporter.req)
				}
				if tt.wantError == "" && (stdout.Len() != 0 || !strings.Contains(stderr.String(), "redpact result")) {
					t.Fatalf("stdout %q, stderr %q; want only a usage error", stdout.String(), stderr.String())
				}
				if tt.wantError != "" {
					var out struct {
						OK    bool
						Error struct{ Code string }
						Next  string
					}
					if err := json.Unmarshal(stdout.Bytes(), &out); err != nil || out.OK || out.Error.Code != tt.wantError || out.Next == "" {
						t.Fatalf("stdout = %s, want error %s with a next step", stdout.String(), tt.wantError)
					}
				}
				return
			}
			if reporter.req != tt.want {
				t.Fatalf("request = %+v, want %+v", reporter.req, tt.want)
			}
		})
	}
}

func TestResultOutput(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	stored := report.Report{
		Version:        2,
		Summary:        &report.Summary{Text: "what and why", At: at, Source: code},
		ChangeRequests: []report.ChangeRequest{{ID: 1, Body: "rename it", At: at}},
		SubmittedAt:    at, UpdatedAt: at,
	}
	run := "20261201-153045-a1b2c3"
	facts := report.Facts{
		Branch: "feature", Base: "main", Head: "c1", Ahead: 1,
		Commits: []report.Commit{{SHA: "c1", Message: "first", Author: "sora", At: at}},
		Files:   git.DiffStat{Changed: 1, Insertions: 2},
		Verdict: &evidence.Verdict{State: evidence.Ready, Reasons: []evidence.Reason{}}, RunID: &run,
	}
	reporter := &fakeReporter{view: report.NewView("816fc349d3fa", stored, code, facts), link: "http://127.0.0.1:1/#/reports/816fc349d3fa"}
	var stdout, stderr bytes.Buffer
	exit := Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: reporter})
	if exit != ExitPassed {
		t.Fatalf("exit code = %d (stderr %q)", exit, stderr.String())
	}
	assertJSON(t, stdout.Bytes(), `{
		"ok": true,
		"id": "816fc349d3fa", "checkoutId": "816fc349d3fa", "version": 2, "state": "review",
		"summary": {"text": "what and why", "format": "text", "at": "2026-12-01T10:00:00Z", "stale": false},
		"facts": {
			"branch": "feature", "base": "main", "head": "c1", "ahead": 1, "behind": 0,
			"commits": [{"sha": "c1", "message": "first", "author": "sora", "at": "2026-12-01T10:00:00Z", "verdict": null}],
			"files": {"changed": 1, "insertions": 2, "deletions": 0},
			"uncommitted": false,
			"verdict": {"state": "ready", "reasons": []}, "runId": "20261201-153045-a1b2c3",
			"newFailures": [], "conflicts": []
		},
		"changeRequests": [{"id": 1, "body": "rename it", "at": "2026-12-01T10:00:00Z", "open": false, "version": 0, "answeredBy": null}],
		"versions": [],
		"delivery": {"state": "none", "how": "", "into": "", "head": "", "commit": "", "runId": "", "reason": "", "detail": "", "conflicts": [], "agentId": "", "url": ""},
		"submittedAt": "2026-12-01T10:00:00Z", "updatedAt": "2026-12-01T10:00:00Z",
		"next": "The report is waiting for a person to review it at http://127.0.0.1:1/#/reports/816fc349d3fa. Wait for their decision; never merge your own work.",
		"link": "http://127.0.0.1:1/#/reports/816fc349d3fa"
	}`)
}

// next tells the agent what to do in each state; the state never changes
// the exit code.
func TestResultNext(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	codeA := evidence.SourceState{Commit: "c1", Tree: "t1"}
	codeB := evidence.SourceState{Commit: "c2", Tree: "t2"}
	editedA := evidence.SourceState{Commit: "c1", Changes: "h", Tree: "t3"}
	ready := &evidence.Verdict{State: evidence.Ready, Reasons: []evidence.Reason{}}
	stale := &evidence.Verdict{State: evidence.Stale, Reasons: []evidence.Reason{evidence.SourceChanged, evidence.BaseMoved}}
	blocked := &evidence.Verdict{State: evidence.Blocked, Reasons: []evidence.Reason{evidence.NewFailures}}
	submitted := report.Report{Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: codeA}, SubmittedAt: at, UpdatedAt: at}
	asked := submitted
	// A person's request ends a failed merge: they want other work now.
	failedThenAsked := submitted
	failedThenAsked.Delivery = &evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonCanceled, How: evidence.HowMerge, Into: "main", Head: "c1", Version: 1}
	failedThenAsked.ChangeRequests = []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}}
	asked.ChangeRequests = []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}, {ID: 2, Body: "add a \"test\"", At: at, Open: true}}
	summary := "`redpact result --summary-file <file>`"
	tests := []struct {
		name    string
		stored  report.Report
		now     evidence.SourceState
		verdict *evidence.Verdict
		want    string
	}{
		{name: "draft, ready", stored: report.Report{}, now: codeA, verdict: ready, want: "Submit your summary with " + summary + "."},
		{name: "draft, ready, changes not committed", stored: report.Report{}, now: editedA, verdict: ready, want: "Commit the tested changes as they are, then submit your summary with " + summary + ". A report covers committed work only."},
		{name: "draft, no finished run", stored: report.Report{}, now: codeA, want: "No full run has finished here yet. Run `redpact test --full`, then submit your summary with " + summary + "."},
		{name: "draft, verdict not ready", stored: report.Report{}, now: codeA, verdict: blocked, want: "The verdict is blocked (new_failures), not ready. Fix what `redpact test --full` reports and run it again, then submit your summary with " + summary + "."},
		{
			name: "open change requests come first", stored: asked, now: codeA, verdict: stale,
			want: `A person asked for changes: "rename it"; "add a \"test\"". Make them, run ` + "`redpact test --full`" + `, then submit a new summary with ` + summary + ".",
		},
		{
			name: "a failed merge, then a person's request", stored: failedThenAsked, now: codeA, verdict: ready,
			want: `A person asked for changes: "rename it". Make them, run ` + "`redpact test --full`" + `, then submit a new summary with ` + summary + ".",
		},
		{name: "review", stored: submitted, now: codeA, verdict: ready, want: "The report is waiting for a person to review it at LINK. Wait for their decision; never merge your own work."},
		{name: "review, verdict not ready", stored: submitted, now: codeA, verdict: blocked, want: "The verdict is blocked (new_failures), not ready. Fix what `redpact test --full` reports and run it again, then submit a new summary with " + summary + ". The report is waiting for a person, who sees this verdict."},
		{name: "review, code changed since the summary", stored: submitted, now: codeB, verdict: stale, want: "The code changed after the summary was written, and the verdict is stale (source_changed, base_moved), not ready. Run `redpact test --full`, then submit a new summary with " + summary + "."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reporter := &fakeReporter{view: report.NewView("816fc349d3fa", tt.stored, tt.now, report.Facts{Verdict: tt.verdict, Uncommitted: tt.now.Changes != ""}), link: "LINK"}
			var stdout, stderr bytes.Buffer
			exit := Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: reporter})
			var out struct {
				OK    bool
				State string
				Next  string
			}
			if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if exit != ExitPassed || !out.OK {
				t.Fatalf("exit code = %d, ok %v; want 0 whatever the state (%s)", exit, out.OK, out.State)
			}
			// Every next that asks for a summary says how to write it.
			want := tt.want
			if strings.Contains(want, summary) {
				want += " Write the report as one HTML page that helps a person understand the work, made as `redpact guide report` says."
			}
			if out.Next != want {
				t.Fatalf("next =\n%s\nwant\n%s", out.Next, want)
			}
		})
	}
}

func TestResultErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
		want     string
	}{
		{
			name:     "no run yet",
			err:      codedError{code: "not_tested", message: "this worktree has no run yet: /repo"},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"not_tested","message":"this worktree has no run yet: /repo"},"next":"This worktree has no run yet, so it has no report. Run ` + "`redpact test`" + ` first, then ` + "`redpact result`" + ` again."}`,
		},
		{
			name:     "outside a worktree",
			err:      &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"},"next":"Run redpact inside a git worktree."}`,
		},
		{
			name:     "an empty summary",
			err:      codedError{code: "invalid_request", message: "invalid request: the text is empty"},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"invalid_request","message":"invalid request: the text is empty"},"next":"Write the report to a file and pass it with ` + "`redpact result --summary-file <file>`" + `. Write the report as one HTML page that helps a person understand the work, made as ` + "`redpact guide report`" + ` says."}`,
		},
		{
			name:     "changes not committed",
			err:      codedError{code: "uncommitted", message: "the worktree has changes that are not committed"},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"uncommitted","message":"the worktree has changes that are not committed"},"next":"Commit the tested changes as they are, then submit again with ` + "`redpact result --summary-file <file>`" + `. Committing them as they are keeps the verdict, so no new run is needed. Write the report as one HTML page that helps a person understand the work, made as ` + "`redpact guide report`" + ` says."}`,
		},
		{
			name:     "git cannot run",
			err:      codedError{code: "git_missing", message: "git cannot run"},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"git_missing","message":"git cannot run"},"next":"Git is missing or cannot run. Ask the user to run ` + "`redpact doctor`" + ` and install what it lists."}`,
		},
		{
			name:     "the runtime could not be replaced",
			err:      codedError{code: "runtime_mismatch", message: "old runtime"},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"runtime_mismatch","message":"old runtime"}}`,
		},
		{
			name:     "a code outside the schema",
			err:      codedError{code: "shutting_down", message: "the runtime is shutting down"},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"the runtime is shutting down"}}`,
		},
		{
			name:     "any other error",
			err:      errors.New("disk on fire"),
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"disk on fire"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: &fakeReporter{err: tt.err}})
			if exit != tt.wantCode {
				t.Fatalf("exit code = %d, want %d", exit, tt.wantCode)
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
}

func TestResultWithoutADataFolder(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr}); exit != ExitEnv {
		t.Fatalf("exit code = %d, want %d", exit, ExitEnv)
	}
}

func TestResultSaysHowToWriteTheReport(t *testing.T) {
	korean := func(context.Context, string) config.Report {
		return config.Report{Language: "ko", Format: config.FormatHTML}
	}

	reporter := &fakeReporter{view: report.NewView("816fc349d3fa", report.Report{}, evidence.SourceState{}, report.Facts{Verdict: &evidence.Verdict{State: evidence.Ready, Reasons: []evidence.Reason{}}}), link: "LINK"}
	var stdout, stderr bytes.Buffer
	Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: reporter, ReportStyle: korean})
	var out struct{ Next string }
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if want := "Submit your summary with `redpact result --summary-file <file>`. Write the report in Korean (ko), as one HTML page that helps a person understand the work, made as `redpact guide report` says."; out.Next != want {
		t.Fatalf("next = %q, want %q", out.Next, want)
	}

	stdout.Reset()
	env := Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: reporter, ReportStyle: korean, ReadFile: func(string) ([]byte, error) { return []byte("## Done"), nil }}
	if code := Run(context.Background(), []string{"result", "--summary-file", "notes.md"}, env); code != ExitInput {
		t.Fatalf("exit code = %d, want %d", code, ExitInput)
	}
	assertJSON(t, stdout.Bytes(), `{"ok": false,
		"error": {"code": "invalid_request", "message": "the settings ask for html reports, and notes.md is markdown"},
		"next": "Write the report in Korean (ko), as one HTML page that helps a person understand the work, made as `+"`redpact guide report`"+` says. Pass it with `+"`redpact result --summary-file report.html`"+`."}`)
}

// An empty summary is refused as empty, not as a summary in the wrong
// format, and the runtime is not asked.
func TestResultRefusesAnEmptySummary(t *testing.T) {
	html := func(context.Context, string) config.Report { return config.Report{Format: config.FormatHTML} }
	tests := []struct {
		name string
		args []string
		file string
	}{
		{name: "flag", args: []string{"result", "--summary", ""}},
		{name: "blank flag", args: []string{"result", "--summary", " \n"}},
		{name: "empty file", args: []string{"result", "--summary-file", "report.html"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reporter := &fakeReporter{}
			var stdout, stderr bytes.Buffer
			env := Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: reporter, ReportStyle: html, ReadFile: func(string) ([]byte, error) { return nil, nil }}
			if code := Run(context.Background(), tt.args, env); code != ExitInput {
				t.Fatalf("exit code = %d, want %d", code, ExitInput)
			}
			var out struct {
				Error struct{ Code, Message string }
			}
			if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if out.Error.Code != "invalid_request" || out.Error.Message != "the summary is empty" {
				t.Fatalf("error = %+v, want invalid_request: the summary is empty", out.Error)
			}
		})
	}
}
