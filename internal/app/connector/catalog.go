package connector

import (
	"context"
	"errors"
	"fmt"

	"github.com/wo658/redpact/internal/domain/history"
)

const (
	// NotFound is a project or repository Redpact does not know.
	NotFound Code = "not_found"
	// Invalid is a request whose fields do not fit together.
	Invalid Code = "invalid_request"
)

// Projects lists the projects whose repositories can hold the skill.
type Projects interface {
	Projects(ctx context.Context) ([]history.Project, error)
}

// Catalog lists and installs the connector skill for every target the
// runtime knows: the user's home and each repository of a project. Every
// field is required.
type Catalog struct {
	Service  Service
	Projects Projects
	Home     string
	// Content is the embedded connector skill.
	Content []byte
}

// Place is one install target and what it holds. RepoID and RepoName are
// set in repo scope; Path is empty when Redpact cannot install there.
type Place struct {
	Scope    Scope  `json:"scope"`
	RepoID   string `json:"repoId,omitempty"`
	RepoName string `json:"repoName,omitempty"`
	Path     string `json:"path,omitempty"`
	State    State  `json:"state"`
}

// Group is one coding agent's targets.
type Group struct {
	Target Target  `json:"target"`
	Places []Place `json:"places"`
}

// InstallRequest names one target. Repo is a repository ID, required in
// repo scope and refused in user scope.
type InstallRequest struct {
	Target Target
	Scope  Scope
	Repo   string
}

// List reports each agent in user scope and in every project repository. An empty projectID
// lists user scope only.
func (c Catalog) List(ctx context.Context, projectID string) ([]Group, error) {
	var repos []history.ProjectRepo
	if projectID != "" {
		p, err := c.project(ctx, projectID)
		if err != nil {
			return nil, err
		}
		repos = p.Repos
	}
	groups := make([]Group, 0, 2)
	for _, target := range []Target{Claude, Codex} {
		places, err := c.places(ctx, target, repos)
		if err != nil {
			return nil, err
		}
		groups = append(groups, Group{Target: target, Places: places})
	}
	return groups, nil
}

func (c Catalog) places(ctx context.Context, target Target, repos []history.ProjectRepo) ([]Place, error) {
	user, err := c.Service.Status(ctx, c.request(target, User, ""))
	if err != nil {
		return nil, err
	}
	places := []Place{{Scope: User, Path: user.Path, State: user.State}}
	for _, r := range repos {
		place := Place{Scope: Repo, RepoID: r.ID, RepoName: r.Name}
		st, err := c.Service.Status(ctx, c.request(target, Repo, r.Path))
		var cerr *Error
		switch {
		case errors.As(err, &cerr) && cerr.Code == NoWorktree:
			place.State = Missing
		case err != nil:
			return nil, err
		default:
			place.Path, place.State = st.Path, st.State
		}
		places = append(places, place)
	}
	return places, nil
}

// Install runs the same install as `redpact skills install` for one target.
// Like it, it never replaces a file Redpact did not write.
func (c Catalog) Install(ctx context.Context, req InstallRequest) (Result, error) {
	if req.Scope == User && req.Repo != "" {
		return Result{}, &Error{Code: Invalid, Err: errors.New("user scope takes no repository")}
	}
	if req.Scope != Repo {
		return c.Service.Install(ctx, c.request(req.Target, req.Scope, ""))
	}
	if req.Repo == "" {
		return Result{}, &Error{Code: Invalid, Err: errors.New("repo scope needs a repository")}
	}
	dir, err := c.repoPath(ctx, req.Repo)
	if err != nil {
		return Result{}, err
	}
	return c.Service.Install(ctx, c.request(req.Target, Repo, dir))
}

func (c Catalog) request(target Target, scope Scope, dir string) Request {
	return Request{Target: target, Scope: scope, Dir: dir, Home: c.Home, Content: c.Content}
}

func (c Catalog) project(ctx context.Context, id string) (history.Project, error) {
	all, err := c.Projects.Projects(ctx)
	if err != nil {
		return history.Project{}, err
	}
	for _, p := range all {
		if p.ID == id {
			return p, nil
		}
	}
	return history.Project{}, &Error{Code: NotFound, Err: fmt.Errorf("unknown project %q", id)}
}

func (c Catalog) repoPath(ctx context.Context, id string) (string, error) {
	all, err := c.Projects.Projects(ctx)
	if err != nil {
		return "", err
	}
	for _, p := range all {
		for _, r := range p.Repos {
			if r.ID == id {
				return r.Path, nil
			}
		}
	}
	return "", &Error{Code: NotFound, Err: fmt.Errorf("unknown repository %q", id)}
}
