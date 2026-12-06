package main

import (
	"context"
	"errors"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/domain/report"
	"github.com/wo658/redpact/internal/infra/daemon"
	"github.com/wo658/redpact/internal/infra/git"
	"github.com/wo658/redpact/internal/infra/store"
	"github.com/wo658/redpact/internal/transport/cli"
)

// remoteReporter reads and submits work reports through the runtime,
// starting it when needed (decision 0014).
type remoteReporter struct {
	home string
}

func (r remoteReporter) Result(ctx context.Context, req cli.ResultRequest) (cli.Reported, error) {
	// Finding the worktree here reports a wrong folder without a runtime,
	// and names the checkout whose report is asked for.
	root, err := git.CLI{}.Root(ctx, req.Dir)
	if err != nil {
		var missing *git.MissingError
		if errors.As(err, &missing) {
			return cli.Reported{}, err
		}
		return cli.Reported{}, &runner.Error{Code: runner.NoWorktree, Err: err}
	}
	client, err := runtimeConnector(r.home).Connect(ctx)
	if err != nil {
		return cli.Reported{}, err
	}
	return resultInRuntime(ctx, client, root, req)
}

// reportClient is the part of daemon.Client that reaches reports.
type reportClient interface {
	Report(ctx context.Context, checkoutID string) (report.View, error)
	SubmitReport(ctx context.Context, dir, summary, format string) (report.View, error)
	ReportLink(id string) string
}

func resultInRuntime(ctx context.Context, client reportClient, root string, req cli.ResultRequest) (cli.Reported, error) {
	var view report.View
	var err error
	if req.Submit {
		view, err = client.SubmitReport(ctx, root, req.Summary, req.Format)
	} else {
		view, err = client.Report(ctx, ident.Checkout(root))
	}
	if err != nil {
		// A checkout the runtime does not know has no run yet.
		var apiErr *daemon.Error
		if errors.As(err, &apiErr) && apiErr.Code == "not_found" {
			return cli.Reported{}, &daemon.Error{Status: apiErr.Status, Code: "not_tested", Message: "this worktree has no run yet: " + root}
		}
		return cli.Reported{}, err
	}
	return cli.Reported{Report: view, Link: client.ReportLink(view.ID)}, nil
}

// storedReports reads reports from the data folder for `redpact status`,
// which never contacts the runtime.
type storedReports struct {
	store store.Store
}

func (s storedReports) Report(ctx context.Context, root string) (*cli.StatusReport, error) {
	stored, found, err := s.store.LoadReport(ident.Checkout(root))
	if err != nil || !found {
		return nil, err
	}
	// A worktree that cannot be read is a zero state: a failed delivery
	// then reads as no longer standing, which is the careful answer.
	now, _ := git.CLI{}.Source(ctx, root)
	return cli.NewStatusReport(stored, now), nil
}
