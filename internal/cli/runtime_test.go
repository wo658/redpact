package cli

import (
	"context"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

// fakeClient answers like api.Client: on Ctrl-C it returns the queued run
// with the context's error.
type fakeClient struct {
	run evidence.Run
	err error
}

func (f fakeClient) Test(context.Context, string, []string, config.Scope, []string, func(evidence.Event)) (evidence.Run, error) {
	return f.run, f.err
}

func (f fakeClient) Link(id string) string { return "http://127.0.0.1:1/#/runs/" + id }

func TestTestInRuntime(t *testing.T) {
	queued := evidence.Run{Info: evidence.Info{ID: "20261201-153045-a1b2c3", Status: evidence.Queued}}
	finished := evidence.Run{Info: evidence.Info{ID: "20261201-153045-a1b2c3", Status: evidence.Finished}}
	tests := []struct {
		name     string
		client   fakeClient
		wantRun  string
		wantLink string
		wantErr  error
	}{
		{name: "finished", client: fakeClient{run: finished}, wantRun: finished.ID, wantLink: "http://127.0.0.1:1/#/runs/" + finished.ID},
		{
			name:    "interrupted after the run was queued",
			client:  fakeClient{run: queued, err: context.Canceled},
			wantRun: queued.ID, wantLink: "http://127.0.0.1:1/#/runs/" + queued.ID, wantErr: context.Canceled,
		},
		{name: "refused", client: fakeClient{err: &api.Error{Code: "settings_invalid"}}, wantErr: &api.Error{Code: "settings_invalid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := testInRuntime(context.Background(), tt.client, TestRequest{Dir: "/wt"}, nil)
			if (err == nil) != (tt.wantErr == nil) || (err != nil && err.Error() != tt.wantErr.Error()) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if errors.Is(tt.wantErr, context.Canceled) && !errors.Is(err, context.Canceled) {
				t.Fatalf("err = %v, want it to stay context.Canceled", err)
			}
			if got.Run.ID != tt.wantRun || got.Link != tt.wantLink {
				t.Fatalf("tested = run %q, link %q; want run %q, link %q", got.Run.ID, got.Link, tt.wantRun, tt.wantLink)
			}
		})
	}
}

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
		req      ResultRequest
		err      error
		wantCall string
		wantCode string
		wantLink string
	}{
		{name: "read", req: ResultRequest{Dir: "/repo/sub"}, wantCall: "get 816fc349d3fa", wantLink: "http://127.0.0.1:1/#/reports/816fc349d3fa"},
		{name: "submit", req: ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "<p>s</p>", Format: "html"}, wantCall: "submit /repo html <p>s</p>", wantLink: "http://127.0.0.1:1/#/reports/816fc349d3fa"},
		{name: "a checkout the runtime does not know has no run", req: ResultRequest{Dir: "/repo"}, err: &api.Error{Status: 404, Code: "not_found", Message: "unknown checkout"}, wantCall: "get 816fc349d3fa", wantCode: "not_tested"},
		{name: "other errors pass through", req: ResultRequest{Dir: "/repo", Submit: true, Format: "markdown"}, err: &api.Error{Status: 400, Code: "invalid_request", Message: "empty"}, wantCall: "submit /repo markdown ", wantCode: "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeReportClient{err: tt.err}
			got, err := resultInRuntime(context.Background(), client, "/repo", tt.req)
			if len(client.calls) != 1 || client.calls[0] != tt.wantCall {
				t.Fatalf("calls = %q, want %q", client.calls, tt.wantCall)
			}
			if tt.wantCode != "" {
				var apiErr *api.Error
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
