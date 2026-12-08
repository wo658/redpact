package cli

import "context"

// Unavailable stands in for what needs the data folder when there is none:
// every call says why, so status, guide and skills still work.
type Unavailable struct{ Err error }

func (u Unavailable) Test(context.Context, TestRequest) (Tested, error) { return Tested{}, u.Err }

// Run fits Env.Serve and Env.Open.
func (u Unavailable) Run(context.Context) error { return u.Err }
