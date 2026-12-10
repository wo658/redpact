package api

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/guide"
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
	tests := []struct {
		name     string
		delivery evidence.Delivery
		requests []report.ChangeRequest
		now      evidence.SourceState
		want     *Next
	}{
		{name: "queued", delivery: evidence.Delivery{State: evidence.DeliveryStateQueued}, now: code, want: waitHere},
		{name: "merging", delivery: evidence.Delivery{State: evidence.DeliveryStateMerging}, now: code, want: waitHere},
		{name: "resolving", delivery: evidence.Delivery{State: evidence.DeliveryStateResolving}, now: code, want: waitHere},
		{name: "merged", delivery: evidence.Delivery{State: evidence.DeliveryStateMerged, Commit: "m1"}, now: code, want: waitHere},
		{
			name:     "merged, with a request left open",
			delivery: evidence.Delivery{State: evidence.DeliveryStateMerged},
			requests: []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "conflict: the change request says what to do",
			delivery: evidence.Delivery{State: evidence.DeliveryStateConflict, Reason: evidence.DeliveryReasonConflict, Conflicts: []string{"a.txt"}},
			requests: []report.ChangeRequest{{ID: 1, Body: conflictBody, At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     runTests,
		},
		{
			name:     "tests failed on the merged code",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonTestsFailed, Detail: "the verdict on the merged code is blocked, not ready", RunID: "r9"},
			now:      code,
			want:     runTests,
		},
		{
			name:     "the target kept moving",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonTargetMoved, Detail: "main moved while the merge was tested, 3 times in a row"},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "the target has uncommitted changes",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonTargetDirty, Detail: "main is checked out at /repo, which has uncommitted changes"},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "the worktree has uncommitted changes",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonUncommitted, Detail: "d"},
			now:      code,
			want:     runTests,
		},
		{
			name:     "the merge agent failed",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonAgentFailed, Detail: "the merge agent left conflict markers in: a.txt"},
			requests: []report.ChangeRequest{{ID: 1, Body: conflictBody, At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     runTests,
		},
		{
			name:     "the merge agent overreached",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonAgentOverreach, Detail: "the merge agent changed files that did not conflict: b.txt"},
			now:      code,
			want:     runTests,
		},
		{
			name:     "the runtime stopped",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonCanceled, Detail: "the runtime stopped during the delivery"},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "Git failed",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonInternal, Detail: "git: disk full"},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "pushing to a pull request",
			delivery: evidence.Delivery{State: evidence.DeliveryStatePushing, How: evidence.HowPR},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "a pull request queued",
			delivery: evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowPR},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "pull request open",
			delivery: evidence.Delivery{State: evidence.DeliveryStatePROpen, How: evidence.HowPR, URL: "https://github.com/o/r/pull/7"},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "a pull request whose base merge conflicts",
			delivery: evidence.Delivery{State: evidence.DeliveryStateConflict, How: evidence.HowPR, Reason: evidence.DeliveryReasonConflict, Conflicts: []string{"a.txt"}},
			requests: []report.ChangeRequest{{ID: 1, Body: conflictBody, At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     runTests,
		},
		{
			name:     "a pull request from a branch that lacks origin's target",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, How: evidence.HowPR, Reason: evidence.DeliveryReasonBaseNotMerged, Detail: "h1 does not hold origin/main at om"},
			requests: []report.ChangeRequest{{ID: 1, Body: "Merge origin/main into this branch.", At: at, Open: true, By: report.ByRedpact}},
			now:      code,
			want:     runTests,
		},
		{
			name:     "the remote branch diverged",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, How: evidence.HowPR, Reason: evidence.DeliveryReasonRemoteDiverged, Detail: "origin/feat has commits this branch lacks"},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "gh failed",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, How: evidence.HowPR, Reason: evidence.DeliveryReasonGHFailed, Detail: "gh: not signed in"},
			now:      code,
			want:     waitHere,
		},
		{
			name:     "the pull request was closed",
			delivery: evidence.Delivery{State: evidence.DeliveryStateFailed, How: evidence.HowPR, Reason: evidence.DeliveryReasonPRClosed, URL: "https://github.com/o/r/pull/7"},
			now:      code,
			want:     waitHere,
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
			if !reflect.DeepEqual(out.Next, tt.want) {
				t.Fatalf("result: next = %+v, want %+v", out.Next, tt.want)
			}

			status := statusOf(valid, nil, storedStatus(stored, tt.now))
			if !status.OK || status.Report == nil || status.Report.Delivery == nil || status.Report.Delivery.State != tt.delivery.State || status.Report.Delivery.Reason != tt.delivery.Reason {
				t.Fatalf("status: report = %+v, want the %s delivery", status.Report, tt.delivery.State)
			}
			if !reflect.DeepEqual(status.Next, tt.want) {
				t.Fatalf("status: next = %+v, want %+v", status.Next, tt.want)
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
	if out.State != evidence.ReportStateDraft || !reflect.DeepEqual(out.Next, runTests) {
		t.Fatalf("result: state %s, next %+v; want draft and %+v", out.State, out.Next, runTests)
	}

	valid := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]config.Def{"unit": {}}}}
	sameJSON(t, statusOf(valid, nil, storedStatus(stored, moved)), `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]},
		"report":{"state":"draft","version":1,"changeRequests":["rename it","`+body+`"]},
		"next":{"command":"redpact test --full","guide":"Work report"}}`)
}

// Without a delivery or open requests, next follows the report's state
// and verdict; only a next that submits a report carries how to write it.
func TestReportNext(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	moved := evidence.SourceState{Commit: "c2", Tree: "t2"}
	ready := &evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}
	blocked := &evidence.Verdict{State: evidence.StateBlocked, Reasons: []evidence.Reason{evidence.ReasonNewFailures}}
	reviewed := report.Report{Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at}
	tests := []struct {
		name    string
		stored  report.Report
		now     evidence.SourceState
		verdict *evidence.Verdict
		want    *Next
	}{
		{name: "draft without a full run", now: code, want: runTests},
		{name: "draft, blocked", now: code, verdict: blocked, want: runTests},
		{name: "draft, ready", now: code, verdict: ready, want: submit},
		{name: "in review, ready", stored: reviewed, now: code, verdict: ready, want: waitHere},
		{name: "in review, blocked", stored: reviewed, now: code, verdict: blocked, want: runTests},
		{name: "summary older than the code, ready", stored: reviewed, now: moved, verdict: ready, want: submit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := ResultOf(report.NewView("816fc349d3fa", tt.stored, tt.now, report.Facts{Verdict: tt.verdict}), "LINK", config.Report{Language: "ko"})
			if !reflect.DeepEqual(out.Next, tt.want) {
				t.Fatalf("next = %+v, want %+v", out.Next, tt.want)
			}
			if (out.ReportSettings != nil) != (tt.want == submit) {
				t.Fatalf("reportSettings = %+v with next %+v", out.ReportSettings, out.Next)
			}
			if out.ReportSettings != nil && (out.ReportSettings.Language != "ko" || out.ReportSettings.Format != config.FormatHTML) {
				t.Fatalf("reportSettings = %+v, want ko html", out.ReportSettings)
			}
		})
	}
}

// Every section a next names is a heading of the manual it points at.
func TestGuideSectionsAreHeadings(t *testing.T) {
	for _, section := range GuideSections {
		t.Run(section, func(t *testing.T) {
			path, heading := guide.MainPath, section
			if rest, ok := strings.CutPrefix(section, "setup: "); ok {
				path, heading = guide.SetupPath, rest
			}
			data, err := Manual(guide.FS(), path)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, line := range strings.Split(string(data), "\n") {
				title := strings.TrimLeft(line, "#")
				if title != line && strings.ReplaceAll(strings.TrimSpace(title), "`", "") == heading {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s has no heading %q", path, heading)
			}
		})
	}
}
