package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
	"github.com/wo658/redpact/internal/domain/testdef"
	"github.com/wo658/redpact/internal/domain/verdict"
)

// `redpact result` and `redpact status` tell the agent the same thing about
// a delivery: never to merge, and what a failure asks.
func TestDeliveryNext(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	reviewed := report.Report{Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at}
	conflictBody := "Merging this branch into main conflicts in: a.txt. Merge main into this branch."
	const hint = "`redpact result --summary-file <file>`"
	const again = "The user can ask Redpact to merge this code again; tell them and leave the code as it is."
	tests := []struct {
		name     string
		delivery evidence.Delivery
		requests []report.ChangeRequest
		now      evidence.SourceState
		want     string
	}{
		{name: "queued", delivery: evidence.Delivery{State: evidence.DeliveryQueued}, now: code, want: "This work is being merged into main. Leave the worktree as it is until that ends; `redpact result` shows how it went."},
		{name: "merging", delivery: evidence.Delivery{State: evidence.DeliveryMerging}, now: code, want: "This work is being merged into main. Leave the worktree as it is until that ends; `redpact result` shows how it went."},
		{name: "resolving", delivery: evidence.Delivery{State: evidence.DeliveryResolving}, now: code, want: "This work is being merged into main. Leave the worktree as it is until that ends; `redpact result` shows how it went."},
		{name: "merged", delivery: evidence.Delivery{State: evidence.DeliveryMerged, Commit: "m1"}, now: code, want: "This work is on main. Nothing more to do here."},
		{
			name:     "merged, with a request left open",
			delivery: evidence.Delivery{State: evidence.DeliveryMerged},
			requests: []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}},
			now:      code,
			want:     "This work is on main. Nothing more to do here.",
		},
		{
			name:     "conflict: the change request says what to do",
			delivery: evidence.Delivery{State: evidence.DeliveryConflict, Reason: evidence.ReasonConflict, Conflicts: []string{"a.txt"}},
			requests: []report.ChangeRequest{{ID: 1, Body: conflictBody, At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     "The merge into main stopped on a conflict; nothing was merged. " + conflictBody + " Never merge into main yourself.",
		},
		{
			name:     "tests failed on the merged code",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonTestsFailed, Detail: "the verdict on the merged code is blocked, not ready", RunID: "r9"},
			now:      code,
			want:     "Nothing was merged into main: the code merged with it did not pass (the verdict on the merged code is blocked, not ready). Merge main into this branch, fix what fails, commit, run `redpact test --full`, then submit a new summary with " + hint + "; a person then decides on it again.",
		},
		{
			name:     "the target kept moving",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonTargetMoved, Detail: "main moved while the merge was tested, 3 times in a row"},
			now:      code,
			want:     "Nothing was merged: main moved while the merge was tested, 3 times in a row. " + again,
		},
		{
			name:     "the target has uncommitted changes",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonTargetDirty, Detail: "main is checked out at /repo, which has uncommitted changes"},
			now:      code,
			want:     "Nothing was merged: main is checked out at /repo, which has uncommitted changes. Tell the user; once those changes are committed or put away they can ask Redpact to merge this code again. Leave the code as it is.",
		},
		{
			name:     "the worktree has uncommitted changes",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonUncommitted, Detail: "d"},
			now:      code,
			want:     "Nothing was merged: this worktree has changes that are not committed. Commit them, run `redpact test --full`, then submit a new summary with " + hint + "; a person then decides on the committed work.",
		},
		{
			name:     "the merge agent failed",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonAgentFailed, Detail: "the merge agent left conflict markers in: a.txt"},
			requests: []report.ChangeRequest{{ID: 1, Body: conflictBody, At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     "Nothing was merged into main: Redpact's merge agent did not resolve the conflicts (the merge agent left conflict markers in: a.txt). Merge main into this branch, resolve the conflicts, commit, run `redpact test --full`, then submit a new summary with " + hint + "; a person then decides on it again.",
		},
		{
			name:     "the merge agent overreached",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonAgentOverreach, Detail: "the merge agent changed files that did not conflict: b.txt"},
			now:      code,
			want:     "Nothing was merged into main: Redpact's merge agent did not resolve the conflicts (the merge agent changed files that did not conflict: b.txt). Merge main into this branch, resolve the conflicts, commit, run `redpact test --full`, then submit a new summary with " + hint + "; a person then decides on it again.",
		},
		{
			name:     "the runtime stopped",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonCanceled, Detail: "the runtime stopped during the delivery"},
			now:      code,
			want:     "Nothing was merged: the Redpact runtime stopped during the merge. " + again,
		},
		{
			name:     "Git failed",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonInternal, Detail: "git: disk full"},
			now:      code,
			want:     "Nothing was merged: git: disk full. Tell the user and wait for what they decide.",
		},
		{
			name:     "pushing to a pull request",
			delivery: evidence.Delivery{State: evidence.DeliveryPushing, How: evidence.HowPR},
			now:      code,
			want:     "This work is being pushed to a pull request on origin/main. Leave the worktree as it is until that ends; `redpact result` shows how it went.",
		},
		{
			name:     "a pull request queued",
			delivery: evidence.Delivery{State: evidence.DeliveryQueued, How: evidence.HowPR},
			now:      code,
			want:     "This work is being pushed to a pull request on origin/main. Leave the worktree as it is until that ends; `redpact result` shows how it went.",
		},
		{
			name:     "pull request open",
			delivery: evidence.Delivery{State: evidence.DeliveryPROpen, How: evidence.HowPR, URL: "https://github.com/o/r/pull/7"},
			now:      code,
			want:     "A pull request for this work is open at https://github.com/o/r/pull/7. People review and merge it on GitHub; nothing more to do here unless they ask for changes.",
		},
		{
			name:     "a pull request whose base merge conflicts",
			delivery: evidence.Delivery{State: evidence.DeliveryConflict, How: evidence.HowPR, Reason: evidence.ReasonConflict, Conflicts: []string{"a.txt"}},
			requests: []report.ChangeRequest{{ID: 1, Body: conflictBody, At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     "Merging origin/main into this branch stopped on a conflict; nothing was pushed. " + conflictBody + " Never push this branch yourself.",
		},
		{
			name:     "a pull request from a branch that lacks origin's target",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, How: evidence.HowPR, Reason: evidence.ReasonBaseNotMerged, Detail: "h1 does not hold origin/main at om"},
			requests: []report.ChangeRequest{{ID: 1, Body: "Merge origin/main into this branch.", At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     "No pull request was opened: h1 does not hold origin/main at om. Merge origin/main into this branch. Never push this branch yourself.",
		},
		{
			name:     "the remote branch diverged",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, How: evidence.HowPR, Reason: evidence.ReasonRemoteDiverged, Detail: "origin/feat has commits this branch lacks"},
			now:      code,
			want:     "Nothing was pushed: origin/feat has commits this branch lacks. Tell the user; never push or force-push the branch yourself.",
		},
		{
			name:     "gh failed",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, How: evidence.HowPR, Reason: evidence.ReasonGHFailed, Detail: "gh: not signed in"},
			now:      code,
			want:     "The pull request was not opened: gh: not signed in. Tell the user and wait for what they decide.",
		},
		{
			name:     "the pull request was closed",
			delivery: evidence.Delivery{State: evidence.DeliveryFailed, How: evidence.HowPR, Reason: evidence.ReasonPRClosed, URL: "https://github.com/o/r/pull/7"},
			now:      code,
			want:     "The pull request https://github.com/o/r/pull/7 was closed without merging. Tell the user and wait for what they decide.",
		},
	}
	valid := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]testdef.Def{"unit": {}}}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stored := reviewed
			d := tt.delivery
			if d.How == "" {
				d.How = evidence.HowMerge
			}
			d.Into, d.Head, d.Version, d.At = "main", "c1", 1, at
			stored.Delivery = &d
			stored.ChangeRequests = tt.requests

			view := report.NewView("816fc349d3fa", stored, tt.now, report.Facts{Verdict: &evidence.Verdict{State: verdict.Ready, Reasons: []verdict.Reason{}}})
			var stdout, stderr bytes.Buffer
			exit := Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: &fakeReporter{view: view, link: "LINK"}})
			var out struct {
				OK       bool
				Next     string
				Delivery struct{ State, Into string }
			}
			if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if exit != ExitPassed || !out.OK {
				t.Fatalf("result: exit code = %d, ok %v; want 0 whatever the delivery", exit, out.OK)
			}
			if out.Delivery.State != string(tt.delivery.State) || out.Delivery.Into != "main" {
				t.Fatalf("result: delivery = %+v, want %s into main", out.Delivery, tt.delivery.State)
			}
			// A next that asks for a summary says how to write it.
			want := tt.want
			if strings.Contains(want, hint) {
				want += " Write the report as one HTML page that helps a person understand the work, made as `redpact guide report` says."
			}
			if out.Next != want {
				t.Fatalf("result: next =\n%s\nwant\n%s", out.Next, want)
			}

			stdout.Reset()
			env := Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Settings: &fakeSettings{loaded: valid}, Reports: &fakeReportReader{report: NewStatusReport(stored, tt.now)}}
			if exit := Run(context.Background(), []string{"status"}, env); exit != ExitPassed {
				t.Fatalf("status: exit code = %d (stderr %q)", exit, stderr.String())
			}
			var status struct {
				Next   string
				Report struct {
					State    string
					Delivery *struct{ State, Into, Reason string }
				}
			}
			if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
				t.Fatalf("status: stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if status.Report.Delivery == nil || status.Report.Delivery.State != string(tt.delivery.State) || status.Report.Delivery.Reason != string(tt.delivery.Reason) {
				t.Fatalf("status: report = %+v, want the %s delivery", status.Report, tt.delivery.State)
			}
			if status.Next != want {
				t.Fatalf("status: next =\n%s\nwant\n%s", status.Next, want)
			}
		})
	}
}

// A delivery that no longer stands is not shown, and a request the merge
// manager left open is not put in a person's mouth.
func TestDeliveryNextOnceTheCodeMoved(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	moved := evidence.SourceState{Commit: "c2", Tree: "t2"}
	body := "Merging this branch into main conflicts in: a.txt. Merge main into this branch."
	stored := report.Report{
		Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at,
		Delivery:       &evidence.Delivery{State: evidence.DeliveryConflict, Reason: evidence.ReasonConflict, How: evidence.HowMerge, Into: "main", Head: "c1", Version: 1, Conflicts: []string{"a.txt"}},
		ChangeRequests: []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}, {ID: 2, Body: body, At: at, Open: true, By: report.ByRedpact}},
	}
	const hint = "`redpact result --summary-file <file>`"

	view := report.NewView("816fc349d3fa", stored, moved, report.Facts{})
	var stdout, stderr bytes.Buffer
	Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: &fakeReporter{view: view, link: "LINK"}})
	var out struct {
		State string
		Next  string
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	want := `A person asked for changes: "rename it". ` + body + " Make them, run `redpact test --full`, then submit a new summary with " + hint + ". Write the report as one HTML page that helps a person understand the work, made as `redpact guide report` says."
	if out.State != "draft" || out.Next != want {
		t.Fatalf("result: state %s, next =\n%s\nwant draft and\n%s", out.State, out.Next, want)
	}

	stdout.Reset()
	valid := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]testdef.Def{"unit": {}}}}
	env := Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Settings: &fakeSettings{loaded: valid}, Reports: &fakeReportReader{report: NewStatusReport(stored, moved)}}
	Run(context.Background(), []string{"status"}, env)
	assertJSON(t, stdout.Bytes(), `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]},
		"report":{"state":"draft","version":1,"changeRequests":["rename it","`+body+`"]},
		"next":"A person asked for changes: \"rename it\". `+body+` Make them, then run `+"`redpact test --full`"+` and submit a new summary with `+"`redpact result --summary-file <file>`"+`. Write the report as one HTML page that helps a person understand the work, made as `+"`redpact guide report`"+` says."}`)
}
