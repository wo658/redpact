package checkout

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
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

// Dialer opens and closes one TCP connection.
type Dialer interface {
	Dial(ctx context.Context, host string, port int) error
}

// dialed is whether an address accepted a connection, and when that was.
type dialed struct {
	at time.Time
	ok bool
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
// per repository, and the web reads repositories on every event; one
// redpact kept is read at once (Heard), one edited by hand within this time.
const listsTTL = 5 * time.Second

// dialTTL is how long an address's answer stays in use: the web reads the
// stack on every event and from every tab.
const dialTTL = 5 * time.Second

// lists returns every list that parses, read at most once per listsTTL.
func (s *Service) lists(ctx context.Context) []listed {
	lists, _ := s.listsAndOwners(ctx)
	return lists
}

// listsAndOwners returns the lists with the owners they name, built once
// per read: the registry asks for a repository's project per checkout.
func (s *Service) listsAndOwners(ctx context.Context) ([]listed, map[string]string) {
	s.listsMu.Lock()
	defer s.listsMu.Unlock()
	now := s.now()
	if s.listsAt.IsZero() || now.Sub(s.listsAt) >= listsTTL || now.Before(s.listsAt) {
		s.listsCache, s.listsAt = s.readLists(ctx), now
		s.ownersCache = ownersOf(s.listsCache)
	}
	return s.listsCache, s.ownersCache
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
// it; the first list by name wins when two name one repository. The map is
// shared, so callers only read it.
func (s *Service) owners(ctx context.Context) map[string]string {
	_, owners := s.listsAndOwners(ctx)
	return owners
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
	return projectsOf(s.checkouts.Known(), s.lists(ctx)), nil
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
		p := Project{ID: l.list.Name, Name: l.list.Name, Listed: true, Repos: []ProjectRepo{}}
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
		}
		projects = append(projects, p)
	}
	for _, path := range order {
		if _, ok := owners[path]; ok {
			continue
		}
		r := known[path]
		projects = append(projects, Project{ID: r.ID, Name: r.Name, Repos: []ProjectRepo{r}})
	}
	return projects
}

// Stack returns a project's services and the instances of them running
// now. A repository in no list has no services.
func (s *Service) Stack(ctx context.Context, projectID string) (Stack, error) {
	lists := s.lists(ctx)
	projects := projectsOf(s.checkouts.Known(), lists)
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
	s.addAddresses(ctx, list, out.Services)
	return out, nil
}

// addAddresses fills in where external services are and whether each
// address answers. They are tried at once, so one that is away does not
// hold up the others.
func (s *Service) addAddresses(ctx context.Context, list config.ServiceList, services []StackService) {
	if s.Dialer == nil {
		return
	}
	var wg sync.WaitGroup
	for i := range services {
		addresses := config.Addresses(list.Services[services[i].Name])
		if len(addresses) == 0 {
			continue
		}
		shown := make([]ServiceAddress, len(addresses))
		services[i].Addresses = shown
		for j, a := range addresses {
			wg.Go(func() {
				shown[j] = ServiceAddress{Variant: a.Variant, URL: a.URL, Reachable: s.answers(ctx, a.Host, a.Port)}
			})
		}
	}
	wg.Wait()
}

// answers reports whether an address accepts a connection, trying it at
// most once per dialTTL.
func (s *Service) answers(ctx context.Context, host string, port int) bool {
	key := net.JoinHostPort(host, strconv.Itoa(port))
	now := s.now()
	s.dialsMu.Lock()
	last, tried := s.dials[key]
	s.dialsMu.Unlock()
	if tried && now.Sub(last.at) < dialTTL && !now.Before(last.at) {
		return last.ok
	}
	ok := s.Dialer.Dial(ctx, host, port) == nil
	if !ok && ctx.Err() != nil {
		// The reader left; that says nothing about the address.
		return false
	}
	s.dialsMu.Lock()
	defer s.dialsMu.Unlock()
	if s.dials == nil {
		s.dials = map[string]dialed{}
	}
	s.dials[key] = dialed{at: now, ok: ok}
	return ok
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
