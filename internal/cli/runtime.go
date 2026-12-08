package cli

import (
	"context"
	"errors"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
)

// Connect reaches the background runtime, starting it when needed.
type Connect func(ctx context.Context) (api.Client, error)

// RuntimeTester hands the run to the runtime.
type RuntimeTester struct {
	Connect Connect
	// Runner checks the settings here, without a runtime.
	Runner runner.Service
	// Env is this shell's environment; tests get only what they list.
	Env []string
}

func (r RuntimeTester) Test(ctx context.Context, req TestRequest) (Tested, error) {
	// Checking here reports settings problems without a runtime and names
	// the variables the tests may take from this shell. Without the changes
	// port it plans every default test, so passthrough covers any selection.
	plan, err := r.Runner.Check(ctx, runner.Request{Dir: req.Dir, Names: req.Names, Scope: req.Scope})
	if err != nil {
		return Tested{}, err
	}
	var passthrough []string
	for _, def := range plan.Tests {
		passthrough = append(passthrough, def.Env.Passthrough...)
	}
	client, err := r.Connect(ctx)
	if err != nil {
		return Tested{}, err
	}
	return testInRuntime(ctx, client, req, evidence.FilterEnv(r.Env, passthrough))
}

// runtimeClient is the part of api.Client that runs tests.
type runtimeClient interface {
	Test(ctx context.Context, dir string, names []string, sc config.Scope, env []string, progress func(evidence.Event)) (evidence.Run, error)
	Link(id string) string
}

func testInRuntime(ctx context.Context, client runtimeClient, req TestRequest, env []string) (Tested, error) {
	run, err := client.Test(ctx, req.Dir, req.Names, req.Scope, env, req.Progress)
	if run.ID == "" {
		return Tested{}, err
	}
	// Once queued, the run is the runtime's: even when waiting for it fails
	// or is interrupted, the CLI can still point at it.
	return Tested{Run: run, Link: client.Link(run.ID)}, err
}

// LocalTester runs and records tests in this process.
type LocalTester struct {
	Recorder runner.Recorder
	Env      []string
}

func (l LocalTester) Test(ctx context.Context, req TestRequest) (Tested, error) {
	rec := l.Recorder
	if req.Progress != nil {
		rec.Events = publishFunc(req.Progress)
	}
	run, err := rec.Test(ctx, runner.RecordRequest{Dir: req.Dir, Names: req.Names, Scope: req.Scope, Env: l.Env})
	return Tested{Run: run}, err
}

// publishFunc turns a progress callback into an evidence.Publisher.
type publishFunc func(evidence.Event)

func (f publishFunc) Publish(e evidence.Event) { f(e) }

// RuntimeReporter reads and submits work reports through the runtime.
type RuntimeReporter struct {
	Connect Connect
}

func (r RuntimeReporter) Result(ctx context.Context, req ResultRequest) (Reported, error) {
	// Finding the worktree here reports a wrong folder without a runtime,
	// and names the checkout whose report is asked for.
	root, err := worktreeRoot(ctx, req.Dir)
	if err != nil {
		return Reported{}, err
	}
	client, err := r.Connect(ctx)
	if err != nil {
		return Reported{}, err
	}
	return resultInRuntime(ctx, client, root, req)
}

// reportClient is the part of api.Client that reaches reports.
type reportClient interface {
	Report(ctx context.Context, checkoutID string) (report.View, error)
	SubmitReport(ctx context.Context, dir, summary, format string) (report.View, error)
	ReportLink(id string) string
}

func resultInRuntime(ctx context.Context, client reportClient, root string, req ResultRequest) (Reported, error) {
	var view report.View
	var err error
	if req.Submit {
		view, err = client.SubmitReport(ctx, root, req.Summary, req.Format)
	} else {
		view, err = client.Report(ctx, evidence.CheckoutID(root))
	}
	if err != nil {
		// A checkout the runtime does not know has no run yet.
		var apiErr *api.Error
		if errors.As(err, &apiErr) && apiErr.Code == "not_found" {
			return Reported{}, &api.Error{Status: apiErr.Status, Code: "not_tested", Message: "this worktree has no run yet: " + root}
		}
		return Reported{}, err
	}
	return Reported{Report: view, Link: client.ReportLink(view.ID)}, nil
}

// RuntimeDiagrams hands architecture diagrams to the runtime, which alone
// writes them.
type RuntimeDiagrams struct {
	Connect Connect
}

func (r RuntimeDiagrams) SubmitDiagram(ctx context.Context, dir string, page []byte) (SubmittedDiagram, error) {
	// Finding the worktree here reports a wrong folder without starting a
	// runtime.
	root, err := worktreeRoot(ctx, dir)
	if err != nil {
		return SubmittedDiagram{}, err
	}
	client, err := r.Connect(ctx)
	if err != nil {
		return SubmittedDiagram{}, err
	}
	d, err := client.SubmitDiagram(ctx, root, page)
	if err != nil {
		return SubmittedDiagram{}, err
	}
	return SubmittedDiagram{Diagram: d.Diagram, Link: d.Link}, nil
}

// worktreeRoot finds the worktree holding dir. A missing git keeps its own
// error; any other failure means dir is no worktree.
func worktreeRoot(ctx context.Context, dir string) (string, error) {
	root, err := git.CLI{}.Root(ctx, dir)
	if err == nil {
		return root, nil
	}
	var missing *git.MissingError
	if errors.As(err, &missing) {
		return "", err
	}
	return "", &runner.Error{Code: runner.NoWorktree, Err: err}
}

// StoredReports reads reports from the data folder for `redpact status`,
// which never contacts the runtime.
type StoredReports struct {
	Files report.Files
}

func (s StoredReports) Report(ctx context.Context, root string) (*StatusReport, error) {
	stored, found, err := s.Files.LoadReport(evidence.CheckoutID(root))
	if err != nil || !found {
		return nil, err
	}
	// A worktree that cannot be read is a zero state: a failed delivery
	// then reads as no longer standing, which is the careful answer.
	now, _ := git.CLI{}.Source(ctx, root)
	return NewStatusReport(stored, now), nil
}
