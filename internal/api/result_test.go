package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
)

// fakeWorktrees reads a worktree's settings the way runner.Service does.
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

// defaultStyle is how reports are written when nothing says otherwise.
var defaultStyle = config.Report{}.Over(config.Report{})

// howToWrite is what a next asking for a summary ends with by default.
const howToWrite = " Write the report as one HTML page that helps a person understand the work, made as `redpact guide report` says."

func TestResultOf(t *testing.T) {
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
		Verdict: &evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}, RunID: &run,
	}
	out := ResultOf(report.NewView("816fc349d3fa", stored, code, facts), "http://127.0.0.1:1/#/reports/816fc349d3fa", defaultStyle)
	sameJSON(t, out, `{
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

// next tells the agent what to do in each state.
func TestResultNext(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	codeA := evidence.SourceState{Commit: "c1", Tree: "t1"}
	codeB := evidence.SourceState{Commit: "c2", Tree: "t2"}
	editedA := evidence.SourceState{Commit: "c1", Changes: "h", Tree: "t3"}
	ready := &evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}
	stale := &evidence.Verdict{State: evidence.StateStale, Reasons: []evidence.Reason{evidence.ReasonSourceChanged, evidence.ReasonBaseMoved}}
	blocked := &evidence.Verdict{State: evidence.StateBlocked, Reasons: []evidence.Reason{evidence.ReasonNewFailures}}
	submitted := report.Report{Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: codeA}, SubmittedAt: at, UpdatedAt: at}
	asked := submitted
	// A person's request ends a failed merge: they want other work now.
	failedThenAsked := submitted
	failedThenAsked.Delivery = &evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonCanceled, How: evidence.HowMerge, Into: "main", Head: "c1", Version: 1}
	failedThenAsked.ChangeRequests = []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}}
	asked.ChangeRequests = []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}, {ID: 2, Body: "add a \"test\"", At: at, Open: true}}
	summary := SummaryHint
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
			out := ResultOf(report.NewView("816fc349d3fa", tt.stored, tt.now, report.Facts{Verdict: tt.verdict, Uncommitted: tt.now.Changes != ""}), "LINK", defaultStyle)
			if !out.OK || out.Error != nil {
				t.Fatalf("ok %v, error %+v; want ok whatever the state", out.OK, out.Error)
			}
			// Every next that asks for a summary says how to write it.
			want := tt.want
			if strings.Contains(want, summary) {
				want += howToWrite
			}
			if out.Next != want {
				t.Fatalf("next =\n%s\nwant\n%s", out.Next, want)
			}
		})
	}
}

func TestResultSaysHowToWriteTheReport(t *testing.T) {
	korean := config.Report{Language: "ko", Format: config.FormatHTML}
	view := report.NewView("816fc349d3fa", report.Report{}, evidence.SourceState{}, report.Facts{Verdict: &evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}})
	if got, want := ResultOf(view, "LINK", korean).Next, "Submit your summary with `redpact result --summary-file <file>`. Write the report in Korean (ko), as one HTML page that helps a person understand the work, made as `redpact guide report` says."; got != want {
		t.Fatalf("next = %q, want %q", got, want)
	}
}

// The runtime finds the worktree, checks the summary against the settings,
// reads or submits the report and writes the whole answer.
func TestResultRoute(t *testing.T) {
	const root = "/wt/a"
	id := evidence.CheckoutID(root)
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
		wantNext  string
		wantCall  string
	}{
		{name: "read", body: `{}`, loaded: valid, want: 200, wantCall: "get " + id},
		{name: "submit a summary", body: `{"summary":"<p>done</p>","submit":true}`, loaded: valid, want: 200, wantCall: `submit /wt/a "<p>done</p>" html`},
		{name: "a file's name tells its format", body: `{"summary":"<h1>Done</h1>","file":"report.html","submit":true}`, loaded: valid, want: 200, wantCall: `submit /wt/a "<h1>Done</h1>" html`},
		{name: "the repository's settings come before the machine's", body: `{"summary":"## Done","submit":true}`, loaded: markdown, machine: config.Local{Report: config.Report{Format: config.FormatHTML}}, want: 200, wantCall: `submit /wt/a "## Done" markdown`},
		{name: "the machine's settings apply when the repository has none", body: `{"summary":"## Done","submit":true}`, loaded: valid, machine: config.Local{Report: config.Report{Format: config.FormatAny}}, want: 200, wantCall: `submit /wt/a "## Done" markdown`},
		{
			name: "an empty summary", body: `{"summary":" \n","submit":true}`, loaded: valid, want: 400,
			wantCode: "invalid_request", wantMsg: "the summary is empty",
			wantNext: "Write the report to a file and pass it with " + SummaryHint + "." + howToWrite,
		},
		{
			name: "a summary file the CLI could not read", body: `{"file":"notes.md","fileError":"open /wt/a/notes.md: no such file or directory","submit":true}`, loaded: korean, want: 400,
			wantCode: "invalid_request", wantMsg: "cannot read the summary file: open /wt/a/notes.md: no such file or directory",
			wantNext: "Write the report to a file and pass its path: " + SummaryHint + ". Write the report in Korean (ko), as one HTML page that helps a person understand the work, made as `redpact guide report` says.",
		},
		{
			name: "an empty summary outside a worktree is refused as empty", body: `{"summary":"","submit":true}`,
			loadErr: &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")}, want: 400,
			wantCode: "invalid_request", wantMsg: "the summary is empty",
			wantNext: "Write the report to a file and pass it with " + SummaryHint + "." + howToWrite,
		},
		{
			name: "markdown where the settings ask for html", body: `{"summary":"## Done","file":"notes.md","submit":true}`, loaded: korean, want: 400,
			wantCode: "invalid_request", wantMsg: "the settings ask for html reports, and notes.md is markdown",
			wantNext: "Write the report in Korean (ko), as one HTML page that helps a person understand the work, made as `redpact guide report` says. Pass it with `redpact result --summary-file report.html`.",
		},
		{
			name: "html where the settings ask for markdown", body: `{"summary":"<p>done</p>","submit":true}`, loaded: markdown, want: 400,
			wantCode: "invalid_request", wantMsg: "the settings ask for markdown reports, and the summary is html",
			wantNext: "Write the report as one Markdown file. Pass it with `redpact result --summary-file report.md`.",
		},
		{name: "reading needs no format", body: `{}`, loaded: markdown, want: 200, wantCall: "get " + id},
		{
			name: "outside a worktree", body: `{}`, loadErr: &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")}, want: 422,
			wantCode: "no_worktree", wantMsg: "not a git repository", wantNext: "Run redpact inside a git worktree.",
		},
		{
			name: "git cannot run", body: `{}`, loadErr: &runner.Error{Code: runner.GitMissing, Err: errors.New("git cannot run")}, want: 503,
			wantCode: "git_missing", wantMsg: "git cannot run", wantNext: GitMissingNext,
		},
		{name: "a worktree not set up still has its report", body: `{}`, loaded: valid, loadErr: &runner.Error{Code: runner.NotSetup, Err: errors.New("missing")}, want: 200, wantCall: "get " + id},
		{
			name: "no run yet", body: `{}`, loaded: valid, reportErr: report.ErrNotFound, want: 422, wantCall: "get " + id,
			wantCode: "not_tested", wantMsg: "this worktree has no run yet: /wt/a",
			wantNext: "This worktree has no run yet, so it has no report. Run `redpact test` first, then `redpact result` again.",
		},
		{
			name: "a summary before any run", body: `{"summary":"<p>s</p>","submit":true}`, loaded: valid, reportErr: fmt.Errorf("%w: /wt/a", report.ErrNotTested), want: 422, wantCall: `submit /wt/a "<p>s</p>" html`,
			wantCode: "not_tested", wantMsg: "this worktree has no run yet: /wt/a",
			wantNext: "This worktree has no run yet, so it has no report. Run `redpact test` first, then `redpact result` again.",
		},
		{
			name: "changes not committed", body: `{"summary":"<p>s</p>","submit":true}`, loaded: valid, reportErr: fmt.Errorf("%w: commit them first", report.ErrUncommitted), want: 409, wantCall: `submit /wt/a "<p>s</p>" html`,
			wantCode: "uncommitted",
			wantNext: "Commit the tested changes as they are, then submit again with " + SummaryHint + ". Committing them as they are keeps the verdict, so no new run is needed." + howToWrite,
		},
		{name: "a broken store", body: `{}`, loaded: valid, reportErr: errors.New("disk on fire"), want: 500, wantCall: "get " + id, wantCode: "internal", wantMsg: "disk on fire"},
		{
			// Finding the checkout adds it; a report still sums up tested work.
			name: "a checkout never tested", checkout: "cccccccccccc", body: `{}`, loaded: runner.Loaded{Root: "/wt/c"}, want: 422,
			wantCode: "not_tested", wantMsg: "this worktree has no run yet: /wt/c",
			wantNext: "This worktree has no run yet, so it has no report. Run `redpact test` first, then `redpact result` again.",
		},
		{name: "an unknown checkout", checkout: "bbbbbbbbbbbb", body: `{}`, want: 404, wantCode: "not_found", wantMsg: "unknown checkout"},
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
				if !out.OK || out.Error != nil || out.Link != link || out.Next == "" {
					t.Fatalf("answer = %s, want ok with link %s and a next", body, link)
				}
				return
			}
			if out.OK || out.Error == nil || out.Error.Code != tt.wantCode || out.Next != tt.wantNext || out.View != nil {
				t.Fatalf("answer = %s, want error %s with next %q", body, tt.wantCode, tt.wantNext)
			}
			if tt.wantMsg != "" && out.Error.Message != tt.wantMsg {
				t.Fatalf("message = %q, want %q", out.Error.Message, tt.wantMsg)
			}
		})
	}
}

func TestResultOutputFollowsItsSchema(t *testing.T) {
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	stored, err := report.Submit(report.Report{}, "s", report.FormatMarkdown, code, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	view := report.NewView("816fc349d3fa", stored, code, report.Facts{Commits: []report.Commit{{SHA: "c1"}}})
	s, ok := schemaAndOutput(t, "result-output.schema.json", ResultOf(view, "http://127.0.0.1:1/#/reports/816fc349d3fa", defaultStyle))
	declares(t, "result", map[string]any{"properties": s["properties"], "required": s["then"].(map[string]any)["required"]}, ok)
	facts := s["$defs"].(map[string]any)["facts"].(map[string]any)
	declares(t, "result facts", facts, ok["facts"].(map[string]any))

	// Every error code the command prints is one the schema lists.
	codes := s["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	for _, code := range append(slices.Clone(ResultCodes), "interrupted") {
		if !slices.Contains(codes, any(code)) {
			t.Errorf("result: error code %q is not in the schema", code)
		}
	}
	if len(codes) != len(ResultCodes)+1 {
		t.Errorf("the schema lists %d error codes, the command knows %d", len(codes), len(ResultCodes)+1)
	}
	_, failed := schemaAndOutput(t, "result-output.schema.json", resultFailure("not_tested", "no run", defaultStyle))
	declares(t, "result error", map[string]any{"properties": s["properties"], "required": []any{"ok", "error"}}, failed)
}

// The client finds the checkout holding its folder and hands the runtime's
// answer over as it came, refusals too.
func TestClientResult(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	stored := report.Report{Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at}
	ok := ResultOf(report.NewView("816fc349d3fa", stored, code, report.Facts{}), "LINK", defaultStyle)
	asked := []string{"POST /api/v1/checkouts", "POST /api/v1/agent/checkouts/abc:submitReport"}
	tests := []struct {
		name      string
		dir       string
		status    int
		answer    any
		body      string
		want      any
		wantPaths []string
		callErr   bool
	}{
		{name: "a report", dir: "/wt", status: 200, answer: ok, wantPaths: asked},
		{name: "a refusal is an answer too", dir: "/wt", status: 422, answer: resultFailure("not_tested", "this worktree has no run yet: /wt", defaultStyle), wantPaths: asked},
		{
			name: "a folder outside a repository", dir: "/tmp", wantPaths: []string{"POST /api/v1/checkouts"},
			want: ResultOutput{Error: &Problem{Code: "no_worktree", Message: "no git repository at /tmp"}, Next: "Run redpact inside a git worktree."},
		},
		{
			name: "a git that cannot run", dir: "/nogit", wantPaths: []string{"POST /api/v1/checkouts"},
			want: ResultOutput{Error: &Problem{Code: "git_missing", Message: "git cannot run"}, Next: GitMissingNext},
		},
		{name: "no JSON is an error", dir: "/wt", status: 502, body: "bad gateway", callErr: true, wantPaths: asked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &setupRuntime{status: tt.status, body: tt.body}
			if tt.answer != nil {
				data, _ := json.Marshal(tt.answer)
				rt.body = string(data)
			}
			req := ResultRequest{Dir: tt.dir, Summary: "s", File: "notes.md", Submit: true}
			out, err := rt.start(t).Result(context.Background(), req)
			if !slices.Equal(rt.paths, tt.wantPaths) {
				t.Errorf("paths %q, want %q", rt.paths, tt.wantPaths)
			}
			if tt.callErr {
				if err == nil {
					t.Fatalf("no error: %+v", out)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := tt.want
			if want == nil {
				want = tt.answer
				// The folder only finds the checkout; the route names it.
				sent := map[string]any{"summary": "s", "file": "notes.md", "submit": true}
				if !reflect.DeepEqual(rt.sent, sent) {
					t.Fatalf("request %v, want %v", rt.sent, sent)
				}
			}
			data, _ := json.Marshal(want)
			sameJSON(t, out, string(data))
		})
	}
}
