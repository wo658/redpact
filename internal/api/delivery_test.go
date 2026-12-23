package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

// fakeDeliveries accepts every request and remembers what it was asked.
type fakeDeliveries struct {
	calls []string
	err   error
}

func (f *fakeDeliveries) answer(call, into string) (evidence.Delivery, error) {
	f.calls = append(f.calls, call)
	if f.err != nil {
		return evidence.Delivery{}, f.err
	}
	d := evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowMerge, Into: into, Head: "abc", Version: 2, At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	return d.Whole(), nil
}

func (f *fakeDeliveries) Request(_ context.Context, id string, ask report.Ask) (evidence.Delivery, error) {
	call := fmt.Sprintf("request %s %d %s %s %t", id, ask.Version, ask.How, ask.Into, ask.AutoResolve)
	if ask.Head != "" {
		call += " at " + ask.Head
	}
	if ask.Remote != "" {
		call += " " + ask.Remote
	}
	return f.answer(call, ask.Into)
}

func (f *fakeDeliveries) Options(_ context.Context, id string) (report.Options, error) {
	f.calls = append(f.calls, "options "+id)
	if f.err != nil {
		return report.Options{}, f.err
	}
	return report.Options{How: "pr", PR: report.PROption{Available: true, Remote: "git@github.com:acme/shop.git"}}, nil
}

func (f *fakeDeliveries) Fix(_ context.Context, id string) (evidence.Delivery, error) {
	return f.answer("fix "+id, "main")
}

func TestDeliveryRoutes(t *testing.T) {
	const id = "aaaaaaaaaaaa"
	refused := func(code report.MergeCode) error {
		return &report.MergeError{Code: code, Err: errors.New("why")}
	}
	tests := []struct {
		name     string
		path     string
		body     string
		err      error
		want     int
		wantCode string
		wantCall string
	}{
		{name: "deliver", path: ":deliver", body: `{"version": 2, "how": "merge", "into": "main"}`, want: 202, wantCall: "request " + id + " 2 merge main true"},
		{name: "deliver and stop on a conflict", path: ":deliver", body: `{"version": 2, "how": "merge", "into": "main", "autoResolve": false}`, want: 202, wantCall: "request " + id + " 2 merge main false"},
		{name: "deliver and resolve conflicts", path: ":deliver", body: `{"version": 2, "how": "merge", "into": "main", "autoResolve": true}`, want: 202, wantCall: "request " + id + " 2 merge main true"},
		{name: "deliver without JSON", path: ":deliver", body: `nope`, want: 400, wantCode: "invalid_request"},
		{name: "deliver work without a report", path: ":deliver", body: `{"version": 0, "head": "abc", "how": "merge", "into": "main"}`, want: 202, wantCall: "request " + id + " 0 merge main true at abc"},
		{name: "deliver into nothing", path: ":deliver", body: `{"version": 2, "how": "merge"}`, err: refused(report.MergeInvalid), want: 400, wantCode: "invalid_request", wantCall: "request " + id + " 2 merge  true"},
		{name: "deliver as a pull request", path: ":deliver", body: `{"version": 2, "how": "pr", "into": "main", "remote": "git@github.com:acme/shop.git"}`, want: 202, wantCall: "request " + id + " 2 pr main true git@github.com:acme/shop.git"},
		{name: "a pull request without gh", path: ":deliver", body: `{"version": 2, "how": "pr", "into": "main", "remote": "r"}`, err: refused(report.PRUnavailable), want: 409, wantCode: "pr_unavailable", wantCall: "request " + id + " 2 pr main true r"},
		{name: "a pull request to a changed origin", path: ":deliver", body: `{"version": 2, "how": "pr", "into": "main", "remote": "r"}`, err: refused(report.RemoteChanged), want: 409, wantCode: "remote_changed", wantCall: "request " + id + " 2 pr main true r"},
		{name: "deliver an unknown checkout", path: ":deliver", body: `{"version": 2, "how": "merge", "into": "main"}`, err: refused(report.MergeNotFound), want: 404, wantCode: "not_found", wantCall: "request " + id + " 2 merge main true"},
		{name: "deliver without a version", path: ":deliver", body: `{"how": "merge", "into": "main"}`, want: 400, wantCode: "invalid_request"},
		{name: "deliver what is not in review", path: ":deliver", body: `{"version": 2, "how": "merge", "into": "main"}`, err: refused(report.NotReviewable), want: 409, wantCode: "not_reviewable", wantCall: "request " + id + " 2 merge main true"},
		{name: "deliver another version", path: ":deliver", body: `{"version": 1, "how": "merge", "into": "main"}`, err: refused(report.VersionMismatch), want: 409, wantCode: "version_mismatch", wantCall: "request " + id + " 1 merge main true"},
		{name: "deliver twice", path: ":deliver", body: `{"version": 2, "how": "merge", "into": "main"}`, err: refused(report.Delivering), want: 409, wantCode: "already_delivering", wantCall: "request " + id + " 2 merge main true"},
		{name: "deliver while stopping", path: ":deliver", body: `{"version": 2, "how": "merge", "into": "main"}`, err: refused(report.MergeClosed), want: 503, wantCode: "shutting_down", wantCall: "request " + id + " 2 merge main true"},
		{name: "deliver with a broken store", path: ":deliver", body: `{"version": 2, "how": "merge", "into": "main"}`, err: errors.New("disk on fire"), want: 500, wantCode: "internal", wantCall: "request " + id + " 2 merge main true"},
		{name: "fix", path: ":fix", body: `{}`, want: 202, wantCall: "fix " + id},
		{name: "fix without a body", path: ":fix", body: ``, want: 202, wantCall: "fix " + id},
		{name: "fix without a conflict", path: ":fix", body: `{}`, err: refused(report.NoConflict), want: 409, wantCode: "no_conflict", wantCall: "fix " + id},
		// A refused agent start keeps the launch code.
		{name: "fix while an agent runs", path: ":fix", body: `{}`, err: refused("agent_running"), want: 409, wantCode: "agent_running", wantCall: "fix " + id},
		{name: "fix with a CLI that cannot be sandboxed", path: ":fix", body: `{}`, err: refused(report.MergeCode(agent.NotSupported)), want: 501, wantCode: "not_supported", wantCall: "fix " + id},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.deliveries.err = tt.err
			resp := s.do(t, "POST", "/api/v1/checkouts/"+id+tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(s.deliveries.calls, wantCalls) {
				t.Fatalf("service calls = %q, want %q", s.deliveries.calls, wantCalls)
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
			// The body is the delivery as the merge manager writes it.
			var got map[string]any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{
				"state": "queued", "how": "merge", "into": "main", "head": "abc", "commit": "", "runId": "",
				"reason": "", "detail": "", "conflicts": []any{}, "agentId": "", "url": "", "version": float64(2), "at": "2026-12-01T10:00:00Z",
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("delivery = %s\nwant %v", body, want)
			}
		})
	}
}

func TestDeliveryOptions(t *testing.T) {
	const id = "aaaaaaaaaaaa"
	s := newServer(t, nil)
	resp := s.do(t, "GET", "/api/v1/checkouts/"+id+"/deliveryOptions", "", nil)
	body := readBody(t, resp)
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"how": "pr", "pr": map[string]any{"available": true, "reason": "", "remote": "git@github.com:acme/shop.git"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %s\nwant %v", body, want)
	}

	s = newServer(t, nil)
	s.deliveries.err = &report.MergeError{Code: report.MergeNotFound, Err: errors.New("unknown checkout")}
	if resp := s.do(t, "GET", "/api/v1/checkouts/"+id+"/deliveryOptions", "", nil); resp.StatusCode != 404 {
		t.Fatalf("unknown checkout: status = %d, want 404", resp.StatusCode)
	}
}
