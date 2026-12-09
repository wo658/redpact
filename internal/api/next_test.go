package api

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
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
		{name: "queued", delivery: evidence.Delivery{State: evidence.DeliveryStateQueued}, now: code, want: "This work is being merged into main. Leave the worktree as it is until that ends; `redpact result` shows how it went."},
		{name: "merging", delivery: evidence.Delivery{State: evidence.DeliveryStateMerging}, now: code, want: "This work is being merged into main. Leave the worktree as it is until that ends; `redpact result` shows how it went."},
		{name: "resolving", delivery: evidence.Delivery{State: evidence.DeliveryStateResolving}, now: code, want: "This work is being merged into main. Leave the worktree as it is until that ends; `redpact result` shows how it went."},
		{name: "merged", delivery: evidence.Delivery{State: evidence.DeliveryStateMerged, Commit: "m1"}, now: code, want: "This work is on main. Nothing more to do here."},
		{
			name:     "merged, with a request left open",
			delivery: evidence.Delivery{State: evidence.DeliveryStateMerged},
			requests: []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}},
			now:      code,
			want:     "This work is on main. Nothing more to do here.",
		},
		{
			name:     "conflict: the change request says what to do",
			delivery: evidence.Delivery{State: evidence.DeliveryStateConflict, Reason: evidence.DeliveryReasonConflict, Conflicts: []string{"a.txt"}},
			requests: []report.ChangeRequest{{ID: 1, Body: conflictBody, At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     "The merge into main stopped on a conflict; nothing was merged. " + conflictBody + " Never merge into main yourself.",
		},
		{
			name:     "tests failed on the merged code",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonTestsFailed, Detail: "the verdict on the merged code is blocked, not ready", RunID: "r9"},
			now:      code,
			want:     "Nothing was merged into main: the code merged with it did not pass (the verdict on the merged code is blocked, not ready). Merge main into this branch, fix what fails, commit, run `redpact test --full`, then submit a new summary with " + hint + "; a person then decides on it again.",
		},
		{
			name:     "the target kept moving",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonTargetMoved, Detail: "main moved while the merge was tested, 3 times in a row"},
			now:      code,
			want:     "Nothing was merged: main moved while the merge was tested, 3 times in a row. " + again,
		},
		{
			name:     "the target has uncommitted changes",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonTargetDirty, Detail: "main is checked out at /repo, which has uncommitted changes"},
			now:      code,
			want:     "Nothing was merged: main is checked out at /repo, which has uncommitted changes. Tell the user; once those changes are committed or put away they can ask Redpact to merge this code again. Leave the code as it is.",
		},
		{
			name:     "the worktree has uncommitted changes",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonUncommitted, Detail: "d"},
			now:      code,
			want:     "Nothing was merged: this worktree has changes that are not committed. Commit them, run `redpact test --full`, then submit a new summary with " + hint + "; a person then decides on the committed work.",
		},
		{
			name:     "the merge agent failed",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonAgentFailed, Detail: "the merge agent left conflict markers in: a.txt"},
			requests: []report.ChangeRequest{{ID: 1, Body: conflictBody, At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     "Nothing was merged into main: Redpact's merge agent did not resolve the conflicts (the merge agent left conflict markers in: a.txt). Merge main into this branch, resolve the conflicts, commit, run `redpact test --full`, then submit a new summary with " + hint + "; a person then decides on it again.",
		},
		{
			name:     "the merge agent overreached",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonAgentOverreach, Detail: "the merge agent changed files that did not conflict: b.txt"},
			now:      code,
			want:     "Nothing was merged into main: Redpact's merge agent did not resolve the conflicts (the merge agent changed files that did not conflict: b.txt). Merge main into this branch, resolve the conflicts, commit, run `redpact test --full`, then submit a new summary with " + hint + "; a person then decides on it again.",
		},
		{
			name:     "the runtime stopped",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonCanceled, Detail: "the runtime stopped during the delivery"},
			now:      code,
			want:     "Nothing was merged: the Redpact runtime stopped during the merge. " + again,
		},
		{
			name:     "Git failed",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonInternal, Detail: "git: disk full"},
			now:      code,
			want:     "Nothing was merged: git: disk full. Tell the user and wait for what they decide.",
		},
		{
			name:     "pushing to a pull request",
			delivery: evidence.Delivery{State: evidence.DeliveryStatePushing, How: evidence.HowPR},
			now:      code,
			want:     "This work is being pushed to a pull request on origin/main. Leave the worktree as it is until that ends; `redpact result` shows how it went.",
		},
		{
			name:     "a pull request queued",
			delivery: evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowPR},
			now:      code,
			want:     "This work is being pushed to a pull request on origin/main. Leave the worktree as it is until that ends; `redpact result` shows how it went.",
		},
		{
			name:     "pull request open",
			delivery: evidence.Delivery{State: evidence.DeliveryStatePROpen, How: evidence.HowPR, URL: "https://github.com/o/r/pull/7"},
			now:      code,
			want:     "A pull request for this work is open at https://github.com/o/r/pull/7. People review and merge it on GitHub; nothing more to do here unless they ask for changes.",
		},
		{
			name:     "a pull request whose base merge conflicts",
			delivery: evidence.Delivery{State: evidence.DeliveryStateConflict, How: evidence.HowPR, Reason: evidence.DeliveryReasonConflict, Conflicts: []string{"a.txt"}},
			requests: []report.ChangeRequest{{ID: 1, Body: conflictBody, At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     "Merging origin/main into this branch stopped on a conflict; nothing was pushed. " + conflictBody + " Never push this branch yourself.",
		},
		{
			name:     "a pull request from a branch that lacks origin's target",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, How: evidence.HowPR, Reason: evidence.DeliveryReasonBaseNotMerged, Detail: "h1 does not hold origin/main at om"},
			requests: []report.ChangeRequest{{ID: 1, Body: "Merge origin/main into this branch.", At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     "No pull request was opened: h1 does not hold origin/main at om. Merge origin/main into this branch. Never push this branch yourself.",
		},
		{
			name:     "the remote branch diverged",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, How: evidence.HowPR, Reason: evidence.DeliveryReasonRemoteDiverged, Detail: "origin/feat has commits this branch lacks"},
			now:      code,
			want:     "Nothing was pushed: origin/feat has commits this branch lacks. Tell the user; never push or force-push the branch yourself.",
		},
		{
			name:     "gh failed",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, How: evidence.HowPR, Reason: evidence.DeliveryReasonGHFailed, Detail: "gh: not signed in"},
			now:      code,
			want:     "The pull request was not opened: gh: not signed in. Tell the user and wait for what they decide.",
		},
		{
			name:     "the pull request was closed",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, How: evidence.HowPR, Reason: evidence.DeliveryReasonPRClosed, URL: "https://github.com/o/r/pull/7"},
			now:      code,
			want:     "The pull request https://github.com/o/r/pull/7 was closed without merging. Tell the user and wait for what they decide.",
		},
	}
	valid := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]config.Def{"unit": {}}}}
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

			view := report.NewView("816fc349d3fa", stored, tt.now, report.Facts{Verdict: &evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}})
			out := ResultOf(view, "LINK", defaultStyle)
			if !out.OK {
				t.Fatalf("result: ok %v; want ok whatever the delivery", out.OK)
			}
			if out.Delivery.State != tt.delivery.State || out.Delivery.Into != "main" {
				t.Fatalf("result: delivery = %+v, want %s into main", out.Delivery, tt.delivery.State)
			}
			// A next that asks for a summary says how to write it.
			want := tt.want
			if strings.Contains(want, hint) {
				want += howToWrite
			}
			if out.Next != want {
				t.Fatalf("result: next =\n%s\nwant\n%s", out.Next, want)
			}

			status := statusOf(valid, nil, storedStatus(stored, tt.now), defaultStyle)
			if !status.OK || status.Report == nil || status.Report.Delivery == nil || status.Report.Delivery.State != tt.delivery.State || status.Report.Delivery.Reason != tt.delivery.Reason {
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
		Delivery:       &evidence.Delivery{State: evidence.DeliveryStateConflict, Reason: evidence.DeliveryReasonConflict, How: evidence.HowMerge, Into: "main", Head: "c1", Version: 1, Conflicts: []string{"a.txt"}},
		ChangeRequests: []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}, {ID: 2, Body: body, At: at, Open: true, By: report.ByRedpact}},
	}

	out := ResultOf(report.NewView("816fc349d3fa", stored, moved, report.Facts{}), "LINK", defaultStyle)
	want := `A person asked for changes: "rename it". ` + body + " Make them, run `redpact test --full`, then submit a new summary with " + SummaryHint + "." + howToWrite
	if out.State != evidence.ReportStateDraft || out.Next != want {
		t.Fatalf("result: state %s, next =\n%s\nwant draft and\n%s", out.State, out.Next, want)
	}

	valid := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]config.Def{"unit": {}}}}
	sameJSON(t, statusOf(valid, nil, storedStatus(stored, moved), defaultStyle), `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]},
		"report":{"state":"draft","version":1,"changeRequests":["rename it","`+body+`"]},
		"next":"A person asked for changes: \"rename it\". `+body+` Make them, then run `+"`redpact test --full`"+` and submit a new summary with `+SummaryHint+`.`+howToWrite+`"}`)
}

// A delivery is declared wherever an output carries it,
// with every state and reason the merge manager can store.
func TestOutputSchemasDeclareTheDelivery(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	stored := report.Report{
		Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at,
		Delivery:       &evidence.Delivery{State: evidence.DeliveryStateConflict, Reason: evidence.DeliveryReasonConflict, How: evidence.HowMerge, Into: "main", Head: "c1", Version: 1, At: at, Conflicts: []string{"a.txt"}},
		ChangeRequests: []report.ChangeRequest{{ID: 1, Body: "merge main in", At: at, Open: true, By: report.ByRedpact}},
	}
	states := []any{"none", "queued", "merging", "resolving", "pushing", "merged", "pr_open", "conflict", "failed"}
	reasons := []any{"", "stale", "uncommitted", "conflict", "tests_failed", "target_moved", "target_dirty", "agent_failed", "agent_overreach", "base_not_merged", "remote_diverged", "push_failed", "gh_failed", "pr_closed", "canceled", "internal"}

	result, out := schemaAndOutput(t, "result-output.schema.json", ResultOf(report.NewView("816fc349d3fa", stored, code, report.Facts{}), "LINK", defaultStyle))
	request := result["properties"].(map[string]any)["changeRequests"].(map[string]any)["items"].(map[string]any)
	declares(t, "result change request", request, out["changeRequests"].([]any)[0].(map[string]any))

	status, statusOut := schemaAndOutput(t, "status-output.schema.json", statusOf(runner.Loaded{Root: "/repo"}, nil, storedStatus(stored, code), defaultStyle))
	statusReport := statusOut["report"].(map[string]any)

	for name, c := range map[string]struct {
		schema map[string]any
		got    any
	}{
		"result": {result, out["delivery"]},
		"status": {status, statusReport["delivery"]},
	} {
		def, _ := c.schema["$defs"].(map[string]any)["delivery"].(map[string]any)
		got, _ := c.got.(map[string]any)
		if def == nil || got == nil {
			t.Fatalf("%s: delivery schema %v, output %v", name, def != nil, c.got)
		}
		declares(t, name+" delivery", def, got)
		props := def["properties"].(map[string]any)
		if list := props["state"].(map[string]any)["enum"].([]any); !slices.Equal(list, states) {
			t.Errorf("%s: delivery states = %v, want %v", name, list, states)
		}
		if list := props["reason"].(map[string]any)["enum"].([]any); !slices.Equal(list, reasons) {
			t.Errorf("%s: delivery reasons = %v, want %v", name, list, reasons)
		}
	}
}
