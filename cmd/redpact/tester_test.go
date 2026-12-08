package main

import (
	"context"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/infra/daemon"
	"github.com/wo658/redpact/internal/transport/cli"
)

// fakeClient answers like daemon.Client: on Ctrl-C it returns the queued run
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
		{name: "refused", client: fakeClient{err: &daemon.Error{Code: "settings_invalid"}}, wantErr: &daemon.Error{Code: "settings_invalid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := testInRuntime(context.Background(), tt.client, cli.TestRequest{Dir: "/wt"}, nil)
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
