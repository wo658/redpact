package api

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
	"github.com/wo658/redpact/internal/domain/verdict"
)

// casesRun has a failed unit test with two cases, the second without lines
// in the log.
var casesRun = evidence.Run{Info: evidence.Info{ID: "r1", CheckoutID: "aaaaaaaaaaaa", Base: &evidence.BaseRef{Branch: "main", Commit: "b1"}},
	Tests: []evidence.Test{{Name: "unit", Result: "failed", NewFailures: 1, BaseFailures: 1, Cases: []evidence.Case{
		{Suite: "p", Name: "TestA", Status: evidence.CaseFailed, Message: "want 2", State: verdict.NewFailure, Log: &evidence.LineRange{From: 3, To: 4}},
		{Suite: "p", Name: "TestB", Status: evidence.CaseFailed, Message: "boom", State: verdict.BrokenOnBase},
	}}}}

const casesLog = "one\ntwo\n[redpact] failed case 1 of 2: p > TestA\n    want 2\n"

func TestLogRanges(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantStatus int
		wantBody   string
	}{
		{name: "whole log", query: "", wantStatus: 200, wantBody: casesLog},
		{name: "a case", query: "?case=0", wantStatus: 200, wantBody: "[redpact] failed case 1 of 2: p > TestA\n    want 2\n"},
		{name: "lines", query: "?from=2&to=3", wantStatus: 200, wantBody: "two\n[redpact] failed case 1 of 2: p > TestA\n"},
		{name: "lines past the end", query: "?from=4&to=100", wantStatus: 200, wantBody: "    want 2\n"},
		{name: "case without lines", query: "?case=1", wantStatus: 404},
		{name: "unknown case", query: "?case=2", wantStatus: 404},
		{name: "case is not a number", query: "?case=x", wantStatus: 400},
		{name: "negative case", query: "?case=-1", wantStatus: 400},
		{name: "from without to", query: "?from=2", wantStatus: 400},
		{name: "from after to", query: "?from=3&to=2", wantStatus: 400},
		{name: "line zero", query: "?from=0&to=2", wantStatus: 400},
		{name: "case and lines", query: "?case=0&from=1&to=2", wantStatus: 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			run := casesRun
			s.runs.run = &run
			s.runs.log = []byte(casesLog)
			resp := s.do(t, "GET", "/api/runs/r1/logs/unit"+tt.query, "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d (%s), want %d", resp.StatusCode, body, tt.wantStatus)
			}
			if tt.wantStatus == 200 && body != tt.wantBody {
				t.Fatalf("body = %q, want %q", body, tt.wantBody)
			}
		})
	}
}

func TestLogRangesOfAnUnknownTest(t *testing.T) {
	s := newServer(t, nil)
	run := casesRun
	s.runs.run = &run
	if resp := s.do(t, "GET", "/api/runs/r1/logs/lint?case=0", "", nil); resp.StatusCode != 404 {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}

func TestChangeRequestFromFailures(t *testing.T) {
	chosen := report.FailureRequest("main", []report.Failure{
		{Test: "unit", Case: casesRun.Tests[0].Cases[0], Log: "[redpact] failed case 1 of 2: p > TestA\n    want 2\n"},
		{Test: "unit", Case: casesRun.Tests[0].Cases[1]},
	})
	path := "/api/reports/" + reportID + "/change-requests"
	tests := []struct {
		name     string
		path     string
		body     string
		want     int
		wantCall string
	}{
		{name: "a note and chosen failures", path: path, body: `{"body": "rename it", "failures": {"run": "r1", "test": "unit", "cases": [0, 1, 0]}}`,
			want: 200, wantCall: fmt.Sprintf("request %s %q", reportID, "rename it\n\n"+chosen)},
		{name: "failures alone", path: path, body: `{"failures": {"run": "r1", "test": "unit", "cases": [0, 1]}}`,
			want: 200, wantCall: fmt.Sprintf("request %s %q", reportID, chosen)},
		{name: "no cases", path: path, body: `{"failures": {"run": "r1", "test": "unit", "cases": []}}`, want: 400},
		{name: "an unknown case", path: path, body: `{"failures": {"run": "r1", "test": "unit", "cases": [5]}}`, want: 400},
		{name: "a negative case", path: path, body: `{"failures": {"run": "r1", "test": "unit", "cases": [-1]}}`, want: 400},
		{name: "an unknown test", path: path, body: `{"failures": {"run": "r1", "test": "lint", "cases": [0]}}`, want: 400},
		{name: "an unknown run", path: path, body: `{"failures": {"run": "r9", "test": "unit", "cases": [0]}}`, want: 404},
		{name: "another checkout's run", path: "/api/reports/bbbbbbbbbbbb/change-requests", body: `{"failures": {"run": "r1", "test": "unit", "cases": [0]}}`, want: 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			run := casesRun
			s.runs.run = &run
			s.runs.log = []byte(casesLog)
			resp := s.do(t, "POST", tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d (%s), want %d", resp.StatusCode, body, tt.want)
			}
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(s.reports.calls, wantCalls) {
				t.Fatalf("calls = %q, want %q", s.reports.calls, wantCalls)
			}
		})
	}
}
