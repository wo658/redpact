package cli

import (
	"context"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/evidence"
)

// Connect reaches the background runtime, starting it when needed.
type Connect func(ctx context.Context) (api.Client, error)

// RuntimeTester hands the run to the runtime, which checks the settings
// and writes the answer.
type RuntimeTester struct {
	Connect Connect
	// Env is this shell's environment. The client sends only the
	// variables the runtime says the selected tests list.
	Env []string
}

func (r RuntimeTester) Test(ctx context.Context, req api.TestRequest, progress func(evidence.Event)) (api.TestOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.TestOutput{}, err
	}
	return client.Test(ctx, req, r.Env, progress)
}
