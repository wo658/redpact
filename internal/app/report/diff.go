package report

import (
	"context"

	"github.com/wo658/redpact/internal/domain/evidence"
	domain "github.com/wo658/redpact/internal/domain/report"
)

// Diff returns what changed between version n-1 and version n of a known
// checkout's report: the commits and files between the two heads, how far
// the base moved since n came in, and the requests n answered.
func (s *Service) Diff(ctx context.Context, id string, n int) (domain.VersionDiff, error) {
	c, err := s.checkout(id)
	if err != nil {
		return domain.VersionDiff{}, err
	}
	s.mu.Lock()
	r, err := s.load(id)
	s.mu.Unlock()
	if err != nil {
		return domain.VersionDiff{}, err
	}
	step, err := domain.StepTo(r, n)
	if err != nil {
		return domain.VersionDiff{}, err
	}

	from, to := step.From.Head, step.To.Head
	// One more than shown tells a capped list from a full one.
	commits, err := s.deps.Git.Range(ctx, c.Path, from, to, domain.MaxCommits+1)
	if err != nil {
		return domain.VersionDiff{}, err
	}
	var rg domain.Range
	if len(commits) > domain.MaxCommits {
		commits, rg.Truncated = commits[:domain.MaxCommits], true
	}
	s.deps.Verdicts.Fill(ctx, c.Path, commits)
	for _, k := range commits {
		rg.Commits = append(rg.Commits, domain.Commit{SHA: k.SHA, Message: k.Message, Author: k.Author, At: k.At, Verdict: k.Verdict})
	}
	if rg.Files, err = s.deps.Git.RangeStat(ctx, c.Path, from, to); err != nil {
		return domain.VersionDiff{}, err
	}
	kept, err := s.deps.Git.IsAncestor(ctx, c.Path, from, to)
	if err != nil {
		return domain.VersionDiff{}, err
	}
	rg.Rewritten = !kept
	return domain.NewDiff(id, step, rg, s.baseMove(ctx, c, step.To.Base)), nil
}

// baseMove is how far c's base branch moved since it was at from; nil when
// that cannot be told.
func (s *Service) baseMove(ctx context.Context, c evidence.Checkout, from string) *domain.BaseMove {
	if c.Base == nil || from == "" {
		return nil
	}
	tip := s.baseTip(ctx, c)
	if tip == "" {
		return nil
	}
	n, err := s.deps.Git.Count(ctx, c.Path, from, tip)
	if err != nil {
		return nil
	}
	return &domain.BaseMove{Name: *c.Base, From: from, To: tip, Commits: n}
}

// baseTip is the commit c's base branch is at now, "" when it has none or
// it cannot be read: a missing base only leaves the record shorter.
func (s *Service) baseTip(ctx context.Context, c evidence.Checkout) string {
	if c.Base == nil || *c.Base == "" {
		return ""
	}
	tip, err := s.deps.Git.Resolve(ctx, c.Path, *c.Base+"^{commit}")
	if err != nil {
		return ""
	}
	return tip
}
