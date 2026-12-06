package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/report"
	"github.com/wo658/redpact/internal/infra/daemon"
	"github.com/wo658/redpact/internal/transport/cli"
)

type fakeReportClient struct {
	err   error
	calls []string
}

func (f *fakeReportClient) Report(_ context.Context, id string) (report.View, error) {
	f.calls = append(f.calls, "get "+id)
	return report.View{ID: id, State: report.Draft}, f.err
}

func (f *fakeReportClient) SubmitReport(_ context.Context, dir, summary, format string) (report.View, error) {
	f.calls = append(f.calls, "submit "+dir+" "+format+" "+summary)
	return report.View{ID: "816fc349d3fa", State: report.Review}, f.err
}

func (f *fakeReportClient) ReportLink(id string) string { return "http://127.0.0.1:1/#/reports/" + id }

func TestResultInRuntime(t *testing.T) {
	// "816fc349d3fa" is the checkout ID of "/repo".
	tests := []struct {
		name     string
		req      cli.ResultRequest
		err      error
		wantCall string
		wantCode string
		wantLink string
	}{
		{name: "read", req: cli.ResultRequest{Dir: "/repo/sub"}, wantCall: "get 816fc349d3fa", wantLink: "http://127.0.0.1:1/#/reports/816fc349d3fa"},
		{name: "submit", req: cli.ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "<p>s</p>", Format: "html"}, wantCall: "submit /repo html <p>s</p>", wantLink: "http://127.0.0.1:1/#/reports/816fc349d3fa"},
		{name: "a checkout the runtime does not know has no run", req: cli.ResultRequest{Dir: "/repo"}, err: &daemon.Error{Status: 404, Code: "not_found", Message: "unknown checkout"}, wantCall: "get 816fc349d3fa", wantCode: "not_tested"},
		{name: "other errors pass through", req: cli.ResultRequest{Dir: "/repo", Submit: true, Format: "markdown"}, err: &daemon.Error{Status: 400, Code: "invalid_request", Message: "empty"}, wantCall: "submit /repo markdown ", wantCode: "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeReportClient{err: tt.err}
			got, err := resultInRuntime(context.Background(), client, "/repo", tt.req)
			if len(client.calls) != 1 || client.calls[0] != tt.wantCall {
				t.Fatalf("calls = %q, want %q", client.calls, tt.wantCall)
			}
			if tt.wantCode != "" {
				var apiErr *daemon.Error
				if !errors.As(err, &apiErr) || apiErr.Code != tt.wantCode {
					t.Fatalf("error = %v, want code %s", err, tt.wantCode)
				}
				return
			}
			if err != nil || got.Link != tt.wantLink {
				t.Fatalf("result = %+v, %v; want link %s", got, err, tt.wantLink)
			}
		})
	}
}

// reportFlow walks a checkout's work report through its states against a
// real runtime (decision 0014). The folder is the checkout's worktree,
// whose default tests passed once.
func reportFlow(t *testing.T, info daemon.Info, checkoutID string) {
	t.Helper()
	type view struct {
		OK      bool
		ID      string
		State   string
		Version int
		Summary *struct {
			Text   string
			Format string
			Stale  bool
		}
		Facts struct {
			Head    string
			Verdict *struct{ State string }
			RunID   string
		}
		ChangeRequests []struct {
			ID   int
			Body string
			Open bool
		}
		Next  string
		Link  string
		Error struct{ Code string }
	}
	result := func(wantExit int, args ...string) view {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := run(append([]string{"result"}, args...), &stdout, &stderr)
		var out view
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatalf("result %v: stdout is not JSON: %v\n%s", args, err, stdout.String())
		}
		if code != wantExit {
			t.Fatalf("result %v: exit code = %d, want %d\n%s\n%s", args, code, wantExit, stdout.String(), stderr.String())
		}
		return out
	}

	// Before any summary the report is a draft made of facts alone.
	draft := result(0)
	if !draft.OK || draft.ID != checkoutID || draft.State != "draft" || draft.Version != 0 || draft.Summary != nil {
		t.Fatalf("first result = %+v, want a draft at version 0", draft)
	}
	if draft.Facts.Verdict == nil || draft.Facts.Verdict.State != "ready" || draft.Facts.RunID == "" || draft.Facts.Head == "" {
		t.Fatalf("facts = %+v, want the ready verdict of the run", draft.Facts)
	}
	if !strings.HasPrefix(draft.Next, "Submit your summary with") || draft.Link != "http://"+info.Addr+"/#/reports/"+checkoutID {
		t.Fatalf("next %q, link %q", draft.Next, draft.Link)
	}
	if empty := result(2, "--summary", "  "); empty.Error.Code != "invalid_request" {
		t.Fatalf("empty summary: %+v, want invalid_request", empty)
	}

	// Without report settings reports are HTML (decision 0024).
	if markdown := result(2, "--summary", "Added the env test."); markdown.Error.Code != "invalid_request" || !strings.Contains(markdown.Next, "one HTML page that helps a person understand the work") {
		t.Fatalf("markdown summary: %+v, want invalid_request asking for HTML", markdown)
	}
	submitted := result(0, "--summary", "<p>Added the env test, because secrets must not reach tests.</p>")
	if submitted.State != "review" || submitted.Version != 1 || submitted.Summary == nil || submitted.Summary.Format != "html" || submitted.Summary.Stale || !strings.Contains(submitted.Next, "waiting for a person") {
		t.Fatalf("after the summary: %+v", submitted)
	}
	var checkout struct {
		Report *struct{ ID, State, SubmittedAt string }
	}
	apiGet(t, info, "/api/checkouts/"+checkoutID, &checkout)
	if checkout.Report == nil || checkout.Report.ID != checkoutID || checkout.Report.State != "review" || checkout.Report.SubmittedAt == "" {
		t.Fatalf("checkout report = %+v, want the report in review", checkout.Report)
	}
	// The commit the run tested carries the run's verdict.
	var repos []struct{ ID string }
	apiGet(t, info, "/api/repos", &repos)
	var graph struct {
		Commits []struct{ Verdict *string }
	}
	apiGet(t, info, "/api/repos/"+repos[0].ID+"/graph", &graph)
	if len(graph.Commits) != 1 || graph.Commits[0].Verdict == nil || *graph.Commits[0].Verdict != "ready" {
		t.Fatalf("graph commits = %+v, want the tested commit ready", graph.Commits)
	}

	var got view
	// An edit not committed leaves the summary standing: only commits are
	// merged.
	writeFile(t, ".", "notes.txt", "an edit after the summary\n")
	if after := result(0); after.State != "review" || after.Summary.Stale {
		t.Fatalf("after an edit not committed: %+v, want it still in review", after)
	}
	// A report covers committed work only.
	if dirty := result(2, "--summary", "<p>With notes.</p>"); dirty.Error.Code != "uncommitted" || !strings.HasPrefix(dirty.Next, "Commit the tested changes") {
		t.Fatalf("summary on changes not committed: %+v, want uncommitted", dirty)
	}
	// A commit after the summary leaves it in review, marked stale.
	if out, err := exec.Command("git", "add", "notes.txt").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	if out, err := exec.Command("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "notes").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
	if after := result(0); after.State != "review" || !after.Summary.Stale {
		t.Fatalf("after a commit: %+v, want review with a stale summary", after)
	}
	if status := apiPost(t, info, "/api/reports/"+checkoutID+"/change-requests", `{"body": "Explain the env test."}`, &got); status != 200 || got.State != "draft" || len(got.ChangeRequests) != 1 || !got.ChangeRequests[0].Open {
		t.Fatalf("change request: status %d, %+v", status, got)
	}

	// The agent finds the request in status, without the runtime.
	var stdout, stderr bytes.Buffer
	if code := run([]string{"status"}, &stdout, &stderr); code != 0 {
		t.Fatalf("status: exit code %d\n%s", code, stdout.String())
	}
	var status struct {
		Report *struct {
			State          string
			Version        int
			ChangeRequests []string
		}
		Next string
	}
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Report == nil || status.Report.State != "draft" || status.Report.Version != 1 || len(status.Report.ChangeRequests) != 1 || status.Report.ChangeRequests[0] != "Explain the env test." {
		t.Fatalf("status report = %+v", status.Report)
	}
	if !strings.HasPrefix(status.Next, `A person asked for changes: "Explain the env test."`) {
		t.Fatalf("status next = %q, want the change request first", status.Next)
	}
	// A new summary closes it.
	if again := result(0, "--summary", "<p>Explained.</p>"); again.State != "review" || again.Version != 2 || again.ChangeRequests[0].Open {
		t.Fatalf("after the second summary: %+v", again)
	}

	// A worktree without a run has no report.
	other := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", other).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	t.Chdir(other)
	if untested := result(2); untested.OK || untested.Error.Code != "not_tested" || !strings.Contains(untested.Next, "redpact test") {
		t.Fatalf("result without a run = %+v, want not_tested", untested)
	}
}

// apiPost posts JSON and decodes a 200 answer into out; it returns the
// status.
func apiPost(t *testing.T, info daemon.Info, path, body string, out any) int {
	t.Helper()
	req, _ := http.NewRequest("POST", "http://"+info.Addr+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+info.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 200 {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode
}
