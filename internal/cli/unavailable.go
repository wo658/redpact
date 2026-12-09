package cli

import (
	"context"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/evidence"
)

// Unavailable stands in for what needs the data folder when there is none:
// every call says why, so status, guide and skills still work.
type Unavailable struct{ Err error }

func (u Unavailable) Test(context.Context, api.TestRequest, func(evidence.Event)) (api.TestOutput, error) {
	return api.TestOutput{}, u.Err
}

// Run fits Env.Serve and Env.Open.
func (u Unavailable) Run(context.Context) error { return u.Err }
