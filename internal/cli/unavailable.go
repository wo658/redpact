package cli

import "context"

// Unavailable stands in for what needs the data folder when there is none:
// every call says why, so status, guide and skills still work.
type Unavailable struct{ Err error }

func (u Unavailable) Set(context.Context, string, string, string) (string, error) { return "", u.Err }

func (u Unavailable) Unset(context.Context, string, string) (string, bool, error) {
	return "", false, u.Err
}

func (u Unavailable) Names(context.Context, string) (string, []string, error) { return "", nil, u.Err }

func (u Unavailable) Test(context.Context, TestRequest) (Tested, error) { return Tested{}, u.Err }

// Run fits Env.Serve and Env.Open.
func (u Unavailable) Run(context.Context) error { return u.Err }
