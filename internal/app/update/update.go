// Package update replaces the running redpact binary with the newest
// published build.
//
// Redpact publishes no stable releases yet: every push to main is built
// and published as the rolling `edge` prerelease, and that is what a
// published binary follows. A stable channel can be added once releases
// are cut.
package update

import (
	"context"
	"errors"
)

// ErrFromSource is returned for a binary built from a checkout: the
// checkout, not Redpact, decides what it runs.
var ErrFromSource = errors.New("this redpact was built from source; pull and rebuild the checkout, or install a published build with install.sh")

// Source is where published builds are.
type Source interface {
	// Latest returns the version of the newest build.
	Latest(ctx context.Context) (string, error)
	// Fetch downloads the newest build for this system, checked against
	// its published checksum, and returns the redpact binary.
	Fetch(ctx context.Context) ([]byte, error)
}

// Binary is the redpact executable this process runs from.
type Binary interface {
	Replace(data []byte) error
}

// Service checks for and installs a newer build.
type Service struct {
	Current string
	// FromSource marks a build made from a checkout rather than published.
	FromSource bool
	Source     Source
	Binary     Binary
}

// Status compares the running version with the newest one.
type Status struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Updated   bool   `json:"updated"`
}

// Check reports whether a newer build is published.
func (s Service) Check(ctx context.Context) (Status, error) {
	if s.FromSource {
		return Status{}, ErrFromSource
	}
	latest, err := s.Source.Latest(ctx)
	if err != nil {
		return Status{}, err
	}
	// Builds are named after their commit, so any other name is newer:
	// main only moves forward.
	return Status{Current: s.Current, Latest: latest, Available: latest != s.Current}, nil
}

// Apply installs the newest build when it differs from the running one.
func (s Service) Apply(ctx context.Context) (Status, error) {
	st, err := s.Check(ctx)
	if err != nil || !st.Available {
		return st, err
	}
	data, err := s.Source.Fetch(ctx)
	if err != nil {
		return Status{}, err
	}
	if err := s.Binary.Replace(data); err != nil {
		return Status{}, err
	}
	st.Updated = true
	return st, nil
}
