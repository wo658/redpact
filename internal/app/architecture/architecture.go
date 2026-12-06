// Package architecture keeps the architecture diagram an agent draws for a
// project and hands to Redpact (decision 0022).
package architecture

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/wo658/redpact/internal/domain/diagram"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
)

var (
	// ErrNotFound: the project has no diagram.
	ErrNotFound = errors.New("this project has no diagram")
	// ErrNoWorktree: the folder is not inside a git worktree.
	ErrNoWorktree = errors.New("not inside a git worktree")
)

// Git finds the repository of a folder.
type Git interface {
	// Checkout returns the main worktree of the repository holding dir.
	Checkout(ctx context.Context, dir string) (repo, branch string, err error)
}

// Store keeps each project's page and its record.
type Store interface {
	SaveDiagram(d diagram.Diagram, page []byte) error
	LoadDiagram(projectID string) (d diagram.Diagram, found bool, err error)
	// DiagramPage fails with fs.ErrNotExist when there is no page.
	DiagramPage(projectID string) ([]byte, error)
}

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// Publisher receives diagram events.
type Publisher interface {
	Publish(e evidence.Event)
}

// Deps are what the service works with. Every field is required but
// Events.
type Deps struct {
	Git Git
	// ProjectOf names the project whose list has the repository, "" for a
	// repository in no list (decision 0019).
	ProjectOf func(ctx context.Context, repo string) string
	Store     Store
	Clock     Clock
	Events    Publisher
}

// Service keeps diagrams.
type Service struct {
	deps Deps
}

// New returns a service.
func New(deps Deps) *Service {
	return &Service{deps: deps}
}

// Submit keeps page as the diagram of the project of the repository that
// holds dir, replacing the one before. Only the page's size is checked.
func (s *Service) Submit(ctx context.Context, dir string, page []byte) (diagram.Diagram, error) {
	repo, _, err := s.deps.Git.Checkout(ctx, dir)
	if err != nil {
		return diagram.Diagram{}, fmt.Errorf("%w: %v", ErrNoWorktree, err)
	}
	// As the registry does: a repository in no list is a project of its
	// own, named by its ID.
	project := s.deps.ProjectOf(ctx, repo)
	if project == "" {
		project = ident.Repo(repo)
	}
	d, err := diagram.New(project, page, s.deps.Clock.Now())
	if err != nil {
		return diagram.Diagram{}, err
	}
	if err := s.deps.Store.SaveDiagram(d, page); err != nil {
		return diagram.Diagram{}, err
	}
	if s.deps.Events != nil {
		s.deps.Events.Publish(evidence.Event{Type: evidence.DiagramUpdated, At: d.UpdatedAt, ProjectID: project})
	}
	return d, nil
}

// Get returns a project's diagram record.
func (s *Service) Get(projectID string) (diagram.Diagram, error) {
	d, found, err := s.deps.Store.LoadDiagram(projectID)
	if err != nil {
		return diagram.Diagram{}, err
	}
	if !found {
		return diagram.Diagram{}, ErrNotFound
	}
	return d, nil
}

// Page returns a project's page.
func (s *Service) Page(projectID string) ([]byte, error) {
	page, err := s.deps.Store.DiagramPage(projectID)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return page, err
}
