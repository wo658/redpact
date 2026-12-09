package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

const reportID = "aaaaaaaaaaaa"

// fakeReports answers a fixed report and remembers what it was asked.
type fakeReports struct {
	calls []string
	err   error
	// stored are the reports status reads, by checkout ID.
	stored    map[string]report.Report
	storedErr error
	// all answers for every checkout, not only reportID.
	all bool
}

func (f *fakeReports) Stored(_ context.Context, id string) (report.Report, evidence.SourceState, error) {
	if f.storedErr != nil {
		return report.Report{}, evidence.SourceState{}, f.storedErr
	}
	return f.stored[id], evidence.SourceState{Commit: "c1", Tree: "t1"}, nil
}

func (f *fakeReports) answer(call string, id string) (report.View, error) {
	f.calls = append(f.calls, call)
	if f.err != nil {
		return report.View{}, f.err
	}
	if id != reportID && !f.all {
		return report.View{}, report.ErrNotFound
	}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	return report.NewView(id, report.Report{Version: 2, Summary: &report.Summary{Text: "s", At: at}, SubmittedAt: at, UpdatedAt: at}, evidence.SourceState{}, report.Facts{Branch: "feature"}), nil
}

func (f *fakeReports) Get(_ context.Context, id string) (report.View, error) {
	return f.answer("get "+id, id)
}

func (f *fakeReports) Submit(_ context.Context, dir, summary, format string) (report.View, error) {
	return f.answer(fmt.Sprintf("submit %s %q %s", dir, summary, format), reportID)
}

func (f *fakeReports) RequestChanges(_ context.Context, id, body string) (report.View, error) {
	return f.answer(fmt.Sprintf("request %s %q", id, body), id)
}

func TestReportRoutes(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		err      error
		want     int
		wantCode string
		wantCall string
	}{
		{name: "read", method: "GET", path: "/api/reports/" + reportID, want: 200, wantCall: "get " + reportID},
		{name: "read an unknown checkout", method: "GET", path: "/api/reports/bbbbbbbbbbbb", want: 404, wantCode: "not_found", wantCall: "get bbbbbbbbbbbb"},
		{name: "submit", method: "POST", path: "/api/reports", body: `{"dir": "/wt/a", "summary": "what and why"}`, want: 200, wantCall: `submit /wt/a "what and why" markdown`},
		{name: "submit html", method: "POST", path: "/api/reports", body: `{"dir": "/wt/a", "summary": "<h1>Done</h1>", "format": "html"}`, want: 200, wantCall: `submit /wt/a "<h1>Done</h1>" html`},
		{name: "submit html without a format", method: "POST", path: "/api/reports", body: `{"dir": "/wt/a", "summary": "<h1>Done</h1>"}`, want: 200, wantCall: `submit /wt/a "<h1>Done</h1>" html`},
		{name: "submit with a relative dir", method: "POST", path: "/api/reports", body: `{"dir": "wt", "summary": "s"}`, want: 400, wantCode: "invalid_request"},
		{name: "submit without JSON", method: "POST", path: "/api/reports", body: `nope`, want: 400, wantCode: "invalid_request"},
		{name: "submit an empty summary", method: "POST", path: "/api/reports", body: `{"dir": "/wt/a", "summary": ""}`, err: fmt.Errorf("%w: empty", report.ErrInvalid), want: 400, wantCode: "invalid_request", wantCall: `submit /wt/a "" markdown`},
		{name: "submit for a worktree without a run", method: "POST", path: "/api/reports", body: `{"dir": "/wt/a", "summary": "s"}`, err: fmt.Errorf("%w: /wt/a", report.ErrNotTested), want: 422, wantCode: "not_tested", wantCall: `submit /wt/a "s" markdown`},
		{name: "submit outside a worktree", method: "POST", path: "/api/reports", body: `{"dir": "/tmp", "summary": "s"}`, err: fmt.Errorf("%w: /tmp", report.ErrNoWorktree), want: 422, wantCode: "no_worktree", wantCall: `submit /tmp "s" markdown`},
		{name: "submit on changes not committed", method: "POST", path: "/api/reports", body: `{"dir": "/wt/a", "summary": "s"}`, err: fmt.Errorf("%w: commit them first", report.ErrUncommitted), want: 409, wantCode: "uncommitted", wantCall: `submit /wt/a "s" markdown`},
		{name: "ask for changes", method: "POST", path: "/api/reports/" + reportID + "/change-requests", body: `{"body": "rename it"}`, want: 200, wantCall: "request " + reportID + ` "rename it"`},
		{name: "ask for changes without a body", method: "POST", path: "/api/reports/" + reportID + "/change-requests", body: `{"body": ""}`, err: fmt.Errorf("%w: empty", report.ErrInvalid), want: 400, wantCode: "invalid_request", wantCall: "request " + reportID + ` ""`},
		{name: "a broken store", method: "GET", path: "/api/reports/" + reportID, err: errors.New("disk on fire"), want: 500, wantCode: "internal", wantCall: "get " + reportID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.reports.err = tt.err
			resp := s.do(t, tt.method, tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(s.reports.calls, wantCalls) {
				t.Fatalf("service calls = %q, want %q", s.reports.calls, wantCalls)
			}
			if tt.wantCode != "" {
				var out struct {
					Error struct{ Code, Message string }
				}
				if err := json.Unmarshal([]byte(body), &out); err != nil || out.Error.Code != tt.wantCode || out.Error.Message == "" {
					t.Fatalf("error body = %s, want code %s with a message", body, tt.wantCode)
				}
				return
			}
			// The body is the report as the store writes it.
			var got map[string]any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"id", "checkoutId", "version", "state", "summary", "facts", "changeRequests", "versions", "submittedAt", "updatedAt"} {
				if _, ok := got[key]; !ok {
					t.Errorf("report has no %q: %s", key, body)
				}
			}
			if got["id"] != reportID || got["state"] != "review" || got["version"] != float64(2) {
				t.Fatalf("report = %s", body)
			}
			if summary, _ := got["summary"].(map[string]any); !reflect.DeepEqual(summary, map[string]any{"text": "s", "format": "text", "at": "2026-12-01T10:00:00Z", "stale": false}) {
				t.Fatalf("summary = %v", got["summary"])
			}
			facts, _ := got["facts"].(map[string]any)
			wantFacts := map[string]any{
				"branch": "feature", "base": "", "head": "", "ahead": float64(0), "behind": float64(0),
				"commits": []any{}, "files": map[string]any{"changed": float64(0), "insertions": float64(0), "deletions": float64(0)},
				"uncommitted": false, "verdict": nil, "runId": nil, "newFailures": []any{}, "conflicts": []any{},
			}
			if !reflect.DeepEqual(facts, wantFacts) {
				t.Fatalf("facts = %v\nwant %v", facts, wantFacts)
			}
		})
	}
}

func TestReportRoutesNeedToken(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, "GET", "/api/reports/"+reportID, "", map[string]string{"Authorization": ""})
	if resp.StatusCode != http.StatusUnauthorized || len(s.reports.calls) != 0 {
		t.Fatalf("status = %d after %d service calls, want 401 and none", resp.StatusCode, len(s.reports.calls))
	}
}
