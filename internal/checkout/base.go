package checkout

import (
	"context"
	"fmt"
	"slices"

	"github.com/wo658/redpact/internal/evidence"
)

// BaseGit reads and keeps the base branch a person picks for a repository;
// git.CLI and git.Tracked are ones.
type BaseGit interface {
	ChosenBase(ctx context.Context, dir string) (string, error)
	// SetBase picks branch, or clears the choice when it is "".
	SetBase(ctx context.Context, dir, branch string) error
	Branches(ctx context.Context, dir string) ([]string, error)
}

// Base returns repository id's base branch and whether it was chosen.
func (s *Service) Base(ctx context.Context, id string) (BaseChoice, error) {
	c, err := s.baseCheckout(id)
	if err != nil {
		return BaseChoice{}, err
	}
	return s.baseChoice(ctx, c.RepoID, c.Repo)
}

// SetBase picks branch as repository id's base for this machine, or clears
// the choice when branch is "". Only an existing branch can be picked.
func (s *Service) SetBase(ctx context.Context, id, branch string) (BaseChoice, error) {
	c, err := s.baseCheckout(id)
	if err != nil {
		return BaseChoice{}, err
	}
	if branch != "" {
		branches, err := s.Bases.Branches(ctx, c.Repo)
		if err != nil {
			return BaseChoice{}, err
		}
		if !slices.Contains(branches, branch) {
			return BaseChoice{}, fmt.Errorf("%w: no branch %q", ErrInvalid, branch)
		}
	}
	if err := s.Bases.SetBase(ctx, c.Repo, branch); err != nil {
		return BaseChoice{}, err
	}
	if s.boardReads != nil {
		s.boardReads.Forget()
	}
	return s.baseChoice(ctx, c.RepoID, c.Repo)
}

func (s *Service) baseCheckout(id string) (c evidence.Checkout, err error) {
	if s.Bases == nil {
		return c, fmt.Errorf("%w: base branches cannot be picked here", ErrNotFound)
	}
	return s.anyCheckout(id)
}

func (s *Service) baseChoice(ctx context.Context, id, repo string) (BaseChoice, error) {
	base, err := s.git.Base(ctx, repo)
	if err != nil {
		return BaseChoice{}, err
	}
	chosen, err := s.Bases.ChosenBase(ctx, repo)
	if err != nil {
		return BaseChoice{}, err
	}
	branches, err := s.Bases.Branches(ctx, repo)
	if err != nil {
		return BaseChoice{}, err
	}
	return BaseChoice{RepoID: id, Base: base, Chosen: chosen != "" && chosen == base, Branches: branches}, nil
}
