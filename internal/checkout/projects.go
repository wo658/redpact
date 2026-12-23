package checkout

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

// Lists reads the projects' service lists kept on this machine.
type Lists interface {
	ListNames() ([]string, error)
	LoadList(name string) ([]byte, error)
}

// Engine tells whether the Docker engine answers.
type Engine interface {
	Reachable(ctx context.Context) bool
}

// Instances reports the services running now for a project.
type Instances interface {
	Instances(project string) []Instance
}

// listed is a list that parsed, with each repository's main worktree.
type listed struct {
	list config.ServiceList
	// roots maps a repository's name in the list to its main worktree.
	roots map[string]string
}

// listsTTL is how long lists read stay in use. Reading them runs git once
// per repository, and the web reads repositories on every event; a list a
// person just saved shows within this time.
const listsTTL = 5 * time.Second

// lists returns every list that parses, read at most once per listsTTL.
func (s *Service) lists(ctx context.Context) []listed {
	s.listsMu.Lock()
	defer s.listsMu.Unlock()
	now := s.now()
	if s.listsAt.IsZero() || now.Sub(s.listsAt) >= listsTTL || now.Before(s.listsAt) {
		s.listsCache, s.listsAt = s.readLists(ctx), now
	}
	return s.listsCache
}

// readLists reads every list that parses. A list that does not is left
// out, so one broken file does not hide every project; `redpact project
// check` reports it. When two lists share a name, the first by file name
// is the project.
func (s *Service) readLists(ctx context.Context) []listed {
	if s.Lists == nil {
		return nil
	}
	names, err := s.Lists.ListNames()
	if err != nil {
		return nil
	}
	var out []listed
	seen := map[string]bool{}
	for _, name := range names {
		data, err := s.Lists.LoadList(name)
		if err != nil {
			continue
		}
		list, err := config.ParseServiceList(data)
		if err != nil || seen[list.Name] {
			continue
		}
		seen[list.Name] = true
		l := listed{list: list, roots: map[string]string{}}
		for repo, loc := range list.Repos {
			// Only a path on this machine is a repository here, as
			// starting services reads it; a remote URL is a committed
			// list's, for teammates.
			if !filepath.IsAbs(loc) {
				continue
			}
			l.roots[repo] = s.root(ctx, loc)
		}
		out = append(out, l)
	}
	return out
}

// root returns the main worktree of the repository at loc, or loc cleaned
// when git cannot tell (a missing folder).
func (s *Service) root(ctx context.Context, loc string) string {
	if repo, _, err := s.git.Checkout(ctx, loc); err == nil && repo != "" {
		return repo
	}
	return filepath.Clean(loc)
}

// ProjectOf returns the project whose list names the repository with main
// worktree repo, or "" when no list does.
func (s *Service) ProjectOf(ctx context.Context, repo string) string {
	return s.owners(ctx)[repo]
}

// owners maps a repository's main worktree to the project whose list names
// it; the first list by name wins when two name one repository.
func (s *Service) owners(ctx context.Context) map[string]string {
	return ownersOf(s.lists(ctx))
}

func ownersOf(lists []listed) map[string]string {
	out := map[string]string{}
	for _, l := range lists {
		for _, root := range l.roots {
			if _, taken := out[root]; !taken {
				out[root] = l.list.Name
			}
		}
	}
	return out
}

// Projects returns the projects kept in lists, by name, then each known
// repository in no list as a project of its own, also by name.
func (s *Service) Projects(ctx context.Context) ([]Project, error) {
	return projectsOf(s.checkouts.List(), s.lists(ctx)), nil
}

func projectsOf(all []evidence.Checkout, lists []listed) []Project {
	known := map[string]ProjectRepo{}
	var order []string
	for _, c := range all {
		if c.Repo == "" {
			continue
		}
		if _, ok := known[c.Repo]; ok {
			continue
		}
		known[c.Repo] = ProjectRepo{ID: c.RepoID, Name: filepath.Base(c.Repo), Path: c.Repo, Known: true}
		order = append(order, c.Repo)
	}
	// Checkouts come most recently updated first; keeping that order would
	// reshuffle the projects on every commit and merge.
	slices.SortFunc(order, func(a, b string) int {
		return cmp.Or(cmp.Compare(known[a].Name, known[b].Name), cmp.Compare(a, b))
	})
	owners := ownersOf(lists)
	projects := []Project{}
	for _, l := range lists {
		p := Project{ID: l.list.Name, Name: l.list.Name, Listed: true, RepoIDs: []string{}, Repos: []ProjectRepo{}}
		names := make([]string, 0, len(l.roots))
		for name := range l.roots {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			root := l.roots[name]
			if owners[root] != l.list.Name {
				continue
			}
			r := ProjectRepo{ID: evidence.RepoID(root), Name: name, Path: root}
			if k, ok := known[root]; ok {
				r.ID, r.Known = k.ID, true
			}
			p.Repos = append(p.Repos, r)
			p.RepoIDs = append(p.RepoIDs, r.ID)
		}
		p.StackRepoID = stackRepo(p.Repos)
		projects = append(projects, p)
	}
	for _, path := range order {
		if _, ok := owners[path]; ok {
			continue
		}
		r := known[path]
		projects = append(projects, Project{ID: r.ID, Name: r.Name, StackRepoID: r.ID, RepoIDs: []string{r.ID}, Repos: []ProjectRepo{r}})
	}
	return projects
}

// stackRepo picks the repository the web opens for a project: the first
// known one, since only known repositories can be read.
func stackRepo(repos []ProjectRepo) string {
	for _, r := range repos {
		if r.Known {
			return r.ID
		}
	}
	if len(repos) > 0 {
		return repos[0].ID
	}
	return ""
}

// Stack returns a project's services and the instances of them running
// now. A repository in no list has no services.
func (s *Service) Stack(ctx context.Context, projectID string) (Stack, error) {
	lists := s.lists(ctx)
	projects := projectsOf(s.checkouts.List(), lists)
	i := slices.IndexFunc(projects, func(p Project) bool { return p.ID == projectID })
	if i < 0 {
		return Stack{}, fmt.Errorf("%w: unknown project", ErrNotFound)
	}
	out := Stack{ProjectID: projectID, Services: []StackService{}}
	if !projects[i].Listed {
		return out, nil
	}
	var list config.ServiceList
	for _, l := range lists {
		if l.list.Name == projectID {
			list = l.list
		}
	}
	var running []Instance
	if s.Instances != nil {
		running = s.Instances.Instances(projectID)
	}
	engineUp := s.Engine == nil || s.Engine.Reachable(ctx)
	names := make([]string, 0, len(list.Services))
	for name := range list.Services {
		names = append(names, name)
	}
	slices.Sort(names)
	repoIDs := map[string]string{}
	for _, r := range projects[i].Repos {
		repoIDs[r.Name] = r.ID
	}
	for _, name := range names {
		svc := describeService(list.Services[name], running, engineUp)
		if svc.Kind == config.ServiceKindApp {
			svc.RepoID = repoIDs[svc.Repo]
		}
		out.Services = append(out.Services, svc)
	}
	return out, nil
}

func describeService(svc config.Service, running []Instance, engineUp bool) StackService {
	out := StackService{
		Name: svc.Name, Kind: svc.Kind, Provider: svc.Provider, Repo: svc.Repo, Image: svc.Image,
		Path: svc.Path, ComposeService: svc.ComposeService,
		Variants: []string{}, Uses: []string{}, Instances: []Instance{},
	}
	if svc.Kind == config.ServiceKindApp {
		out.Source = string(svc.Source.Kind)
		if svc.Source.Kind == config.SourcePin {
			out.Source += ":" + svc.Source.Rev
		}
	}
	out.Variants = append(out.Variants, svc.VariantOrder...)
	for _, u := range svc.Uses {
		out.Uses = append(out.Uses, u.String())
	}
	starting := 0
	for _, in := range running {
		if in.Service != svc.Name {
			continue
		}
		out.Instances = append(out.Instances, in)
		if in.State == InstanceStateStarting {
			starting++
		}
	}
	h := config.HealthOf(svc, engineUp, starting)
	out.State, out.Detail = h.State, h.Detail
	return out
}
