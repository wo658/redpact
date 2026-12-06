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

	reporting "github.com/wo658/redpact/internal/app/report"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
)

const reportID = "aaaaaaaaaaaa"

// fakeReports answers a fixed report and remembers what it was asked.
type fakeReports struct {
	calls []string
	err   error
}

func (f *fakeReports) answer(call string, id string) (report.View, error) {
	f.calls = append(f.calls, call)
	if f.err != nil {
		return report.View{}, f.err
	}
	if id != reportID {
		return report.View{}, reporting.ErrNotFound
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
		{name: "submit an empty summary", method: "POST", path: "/api/reports", body: `{"dir": "/wt/a", "summary": ""}`, err: fmt.Errorf("%w: empty", reporting.ErrInvalid), want: 400, wantCode: "invalid_request", wantCall: `submit /wt/a "" markdown`},
		{name: "submit for a worktree without a run", method: "POST", path: "/api/reports", body: `{"dir": "/wt/a", "summary": "s"}`, err: fmt.Errorf("%w: /wt/a", reporting.ErrNotTested), want: 422, wantCode: "not_tested", wantCall: `submit /wt/a "s" markdown`},
		{name: "submit outside a worktree", method: "POST", path: "/api/reports", body: `{"dir": "/tmp", "summary": "s"}`, err: fmt.Errorf("%w: /tmp", reporting.ErrNoWorktree), want: 422, wantCode: "no_worktree", wantCall: `submit /tmp "s" markdown`},
		{name: "submit on changes not committed", method: "POST", path: "/api/reports", body: `{"dir": "/wt/a", "summary": "s"}`, err: fmt.Errorf("%w: commit them first", reporting.ErrUncommitted), want: 409, wantCode: "uncommitted", wantCall: `submit /wt/a "s" markdown`},
		{name: "ask for changes", method: "POST", path: "/api/reports/" + reportID + "/change-requests", body: `{"body": "rename it"}`, want: 200, wantCall: "request " + reportID + ` "rename it"`},
		{name: "ask for changes without a body", method: "POST", path: "/api/reports/" + reportID + "/change-requests", body: `{"body": ""}`, err: fmt.Errorf("%w: empty", reporting.ErrInvalid), want: 400, wantCode: "invalid_request", wantCall: "request " + reportID + ` ""`},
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
			// The body is the report as decision 0014 writes it.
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

func (f *fakeReports) Diff(_ context.Context, id string, n int) (report.VersionDiff, error) {
	f.calls = append(f.calls, fmt.Sprintf("diff %s %d", id, n))
	if f.err != nil {
		return report.VersionDiff{}, f.err
	}
	return report.NewDiff(id, report.Step{To: report.Submission{Version: n, Head: "c2"}}, report.Range{}, nil), nil
}

func TestVersionDiffFollowsItsSchema(t *testing.T) {
	step := report.Step{From: report.Submission{Version: 1}, To: report.Submission{Version: 2}}
	rg := report.Range{Files: []report.FileStat{{Path: "a.go"}}}
	d := report.NewDiff(reportID, step, rg, &report.BaseMove{Name: "main"})
	schema, output := schemaAndOutput(t, "version-diff-output.schema.json", d)
	sameKeys(t, "diff", schema, output)
	props := schema["properties"].(map[string]any)
	point := schema["$defs"].(map[string]any)["point"].(map[string]any)
	sameKeys(t, "from", point, output["from"].(map[string]any))
	sameKeys(t, "file", props["files"].(map[string]any)["items"].(map[string]any), output["files"].([]any)[0].(map[string]any))
	base := props["base"].(map[string]any)["oneOf"].([]any)[1].(map[string]any)
	sameKeys(t, "base", base, output["base"].(map[string]any))
}

func TestVersionDiffRoute(t *testing.T) {
	path := "/api/reports/" + reportID + "/versions/2/diff"
	tests := []struct {
		name     string
		path     string
		err      error
		want     int
		wantCode string
		wantCall string
	}{
		{name: "read", path: path, want: 200, wantCall: "diff " + reportID + " 2"},
		{name: "a version that is no number", path: "/api/reports/" + reportID + "/versions/two/diff", want: 400, wantCode: "invalid_request"},
		{name: "an unknown checkout", path: path, err: reporting.ErrNotFound, want: 404, wantCode: "not_found", wantCall: "diff " + reportID + " 2"},
		{name: "a version not on record", path: path, err: reporting.ErrUnknownVersion, want: 404, wantCode: "unknown_version", wantCall: "diff " + reportID + " 2"},
		{name: "the first version", path: "/api/reports/" + reportID + "/versions/1/diff", err: reporting.ErrFirstVersion, want: 422, wantCode: "first_version", wantCall: "diff " + reportID + " 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.reports.err = tt.err
			resp := s.do(t, "GET", tt.path, "", nil)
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
			var got map[string]any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			if tt.wantCode != "" {
				if e, _ := got["error"].(map[string]any); e["code"] != tt.wantCode {
					t.Fatalf("error body = %s, want code %s", body, tt.wantCode)
				}
				return
			}
			for _, key := range []string{"reportId", "version", "from", "to", "rewritten", "commits", "commitsTruncated", "files", "filesTruncated", "totals", "base", "changeRequests"} {
				if _, ok := got[key]; !ok {
					t.Errorf("diff has no %q: %s", key, body)
				}
			}
			if got["reportId"] != reportID || got["version"] != float64(2) {
				t.Fatalf("diff = %s", body)
			}
		})
	}
}
