package repos

import (
	"context"
	"fmt"
	"slices"

	"github.com/wo658/redpact/internal/domain/board"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/history"
	"github.com/wo658/redpact/internal/domain/inbox"
)

// RunReader reads run records.
type RunReader interface {
	Run(id string) (evidence.Run, error)
}

// Inbox returns a project's work across its repositories, sorted by what it
// needs from a person. Only repositories with a known checkout have work. It
// reads the checkouts once, since each listing costs Git reads per checkout,
// and leaves out a repository it cannot read with a warning.
func (s *Service) Inbox(ctx context.Context, projectID string) (inbox.Inbox, error) {
	all := s.checkouts.List()
	lists := s.lists(ctx)
	projects := projectsOf(all, lists)
	i := slices.IndexFunc(projects, func(p history.Project) bool { return p.ID == projectID })
	if i < 0 {
		return inbox.Inbox{}, fmt.Errorf("%w: unknown project", ErrNotFound)
	}
	byID := map[string]evidence.Checkout{}
	for _, c := range all {
		byID[c.ID] = c
	}
	owners := ownersOf(lists)
	var rows []inbox.Row
	var warnings []string
	for _, pr := range projects[i].Repos {
		if !pr.Known {
			continue
		}
		at := slices.IndexFunc(all, func(c evidence.Checkout) bool { return c.Repo != "" && c.RepoID == pr.ID })
		if at < 0 {
			continue
		}
		repo, err := s.describe(ctx, all[at], owners)
		if err == nil {
			var b board.Board
			b, err = s.work(ctx, repo, all)
			for _, it := range b.Items {
				last, full := s.runsOf(byID[it.CheckoutID])
				row := inbox.Classify(it, last, full)
				row.RepoID, row.Repo = pr.ID, pr.Name
				rows = append(rows, row)
			}
			for _, w := range b.Warnings {
				warnings = append(warnings, fmt.Sprintf("%s: %s", pr.Name, w))
			}
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: cannot read its work: %v", pr.Name, err))
		}
	}
	// Newest first within each group, across repositories.
	slices.SortStableFunc(rows, func(a, b inbox.Row) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	in := inbox.New(projectID, rows)
	in.Warnings = append(in.Warnings, warnings...)
	return in, nil
}

// runsOf reads a checkout's latest run and the run its verdict comes from;
// a record that cannot be read is left out rather than failing the inbox.
func (s *Service) runsOf(c evidence.Checkout) (last, full *evidence.Run) {
	if s.Runs == nil {
		return nil, nil
	}
	read := func(id *string) *evidence.Run {
		if id == nil || *id == "" {
			return nil
		}
		r, err := s.Runs.Run(*id)
		if err != nil {
			return nil
		}
		return &r
	}
	return read(c.LastRunID), read(c.LastFullRunID)
}
