package setup

import (
	"context"
	"errors"
	"fmt"

	"github.com/wo658/redpact/internal/checkout"
)

const (
	// NotFound is a project or repository Redpact does not know.
	NotFound ConnectorCode = "not_found"
)

// Projects lists the projects whose repositories can hold the skill.
type Projects interface {
	Projects(ctx context.Context) ([]checkout.Project, error)
}

// Catalog lists where the entry skill is for every target the runtime
// knows: the user's home and each repository of a project, with the command
// that installs it. Every field is required.
type Catalog struct {
	Service  ConnectorService
	Projects Projects
	Home     string
}

// Place is one install target and what it holds. RepoID and RepoName are
// set in repo scope; Path is empty when the repository's folder is gone.
// Install is the command a person runs there (in repo scope, inside the
// repository) to install the skill.
type Place struct {
	Scope    Scope          `json:"scope"`
	RepoID   string         `json:"repoId,omitempty"`
	RepoName string         `json:"repoName,omitempty"`
	Path     string         `json:"path,omitempty"`
	State    ConnectorState `json:"state"`
	Install  string         `json:"install"`
}

// Group is one coding agent's targets.
type Group struct {
	Target Target  `json:"target"`
	Places []Place `json:"places"`
}

// List reports each agent in user scope and in every project repository. An empty projectID
// lists user scope only.
func (c Catalog) List(ctx context.Context, projectID string) ([]Group, error) {
	var repos []checkout.ProjectRepo
	if projectID != "" {
		p, err := c.project(ctx, projectID)
		if err != nil {
			return nil, err
		}
		repos = p.Repos
	}
	groups := make([]Group, 0, 2)
	for _, target := range []Target{TargetClaude, TargetCodex} {
		places, err := c.places(ctx, target, repos)
		if err != nil {
			return nil, err
		}
		groups = append(groups, Group{Target: target, Places: places})
	}
	return groups, nil
}

func (c Catalog) places(ctx context.Context, target Target, repos []checkout.ProjectRepo) ([]Place, error) {
	user, err := c.Service.Status(ctx, c.request(target, ScopeUser, ""))
	if err != nil {
		return nil, err
	}
	places := []Place{{Scope: ScopeUser, Path: user.Path, State: user.State, Install: InstallCommand(target, ScopeUser)}}
	for _, r := range repos {
		place := Place{Scope: ScopeRepo, RepoID: r.ID, RepoName: r.Name, Install: InstallCommand(target, ScopeRepo)}
		st, err := c.Service.Status(ctx, c.request(target, ScopeRepo, r.Path))
		var cerr *ConnectorError
		switch {
		case errors.As(err, &cerr) && cerr.Code == ConnectorNoWorktree:
			place.State = ConnectorStateNoWorktree
		case err != nil:
			return nil, err
		default:
			place.Path, place.State = st.Path, st.State
		}
		places = append(places, place)
	}
	return places, nil
}

func (c Catalog) request(target Target, scope Scope, dir string) ConnectorRequest {
	return ConnectorRequest{Target: target, Scope: scope, Dir: dir, Home: c.Home}
}

func (c Catalog) project(ctx context.Context, id string) (checkout.Project, error) {
	all, err := c.Projects.Projects(ctx)
	if err != nil {
		return checkout.Project{}, err
	}
	for _, p := range all {
		if p.ID == id {
			return p, nil
		}
	}
	return checkout.Project{}, &ConnectorError{Code: NotFound, Err: fmt.Errorf("unknown project %q", id)}
}
