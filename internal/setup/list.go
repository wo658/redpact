package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/config"
)

// StackFile is where a repository keeps a saved project list, from its root.
const StackFile = ".redpact/stack.json"

// StackSchema lets editors find the list's JSON Schema.
const StackSchema = "https://redpact.dev/schema/stack.schema.json"

// composeNames are the Compose file names Scan looks for at a repository's
// root, in Compose's own order of preference.
var composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}

// ProjectRepos finds repositories and their remotes.
type ProjectRepos interface {
	Root(ctx context.Context, dir string) (string, error)
	// Remote returns the origin remote's URL, or "" when there is none.
	Remote(ctx context.Context, root string) (string, error)
}

// Compose reads the services of a Compose file.
type Compose interface {
	Read(ctx context.Context, path, root string) (config.ComposeFile, error)
}

// ReadWriteFiles reads and writes files.
type ReadWriteFiles interface {
	ReadFile(path string) ([]byte, error)
	// WriteFile creates missing parent folders and replaces the file.
	WriteFile(path string, data []byte) error
}

// ListStore keeps project lists and their last checks on this machine.
type ListStore interface {
	SaveList(name string, data []byte) error
	// LoadList returns an error matching fs.ErrNotExist when there is none.
	LoadList(name string) ([]byte, error)
	ListNames() ([]string, error)
	ListPath(name string) string
	SaveListCheck(name string, data []byte) error
	LoadListCheck(name string) ([]byte, error)
}

// ProjectClock tells the time.
type ProjectClock interface {
	Now() time.Time
}

// Lists sets projects up: an agent proposes a list, Redpact
// checks it, and only a list that passed is kept, after the user agreed.
// Every field is required.
type Lists struct {
	Repos   ProjectRepos
	Files   ReadWriteFiles
	Compose Compose
	Store   ListStore
	Clock   ProjectClock
}

// Codes of list requests that could not be done.
const (
	ListInvalid        ProjectCode = "list_invalid"
	ProjectNotChecked  ProjectCode = "not_checked"
	ProjectCheckFailed ProjectCode = "check_failed"
	ListExists         ProjectCode = "list_exists"
	NoList             ProjectCode = "no_list"
	NotMember          ProjectCode = "not_member"
	NoRemote           ProjectCode = "no_remote"
	StackExists        ProjectCode = "stack_exists"
)

// ProjectAction is what a write did.
type ProjectAction string

const (
	ProjectCreated  ProjectAction = "created"
	ProjectReplaced ProjectAction = "replaced"
)

// WriteResult is a written list.
type WriteResult struct {
	Path   string
	Action ProjectAction
}

// ScannedRepo is one repository Scan looked at.
type ScannedRepo struct {
	Name string
	Root string
	// Compose lists the Compose files found at its root.
	Compose []string
}

// Candidate is a service a Compose file defines.
type Candidate struct {
	Name  string
	From  string
	Image string
	// Problem says why Redpact cannot use it as it is, empty when it can.
	Problem string
}

// ProjectScanResult is a starting point for the agent's proposal.
type ProjectScanResult struct {
	Repos      []ScannedRepo
	Candidates []Candidate
	// Draft is a list built from the candidates, for the agent to edit.
	Draft    []byte
	Warnings []string
}

// ListState sums up a check.
type ListState string

const (
	ListPassed ListState = "passed"
	ListBroken ListState = "broken"
)

// CheckedRepo is one repository of a checked list.
type CheckedRepo struct {
	Name     string
	Location string
	Problems []string
}

// CheckedService is one service of a checked list.
type CheckedService struct {
	Name     string
	Kind     config.ServiceKind
	Repo     string
	Detail   string
	Problems []string
}

// CheckedTest is a member repository's test that names services.
type CheckedTest struct {
	Repo     string
	Test     string
	Services []string
	Problem  string
}

// ProjectCheckResult is what a check found. Services are not started: that comes
// with the dependency stack.
type ProjectCheckResult struct {
	Name     string
	State    ListState
	Repos    []CheckedRepo
	Services []CheckedService
	Tests    []CheckedTest
}

// Problems lists every problem with where it was found.
func (r ProjectCheckResult) Problems() []string {
	var out []string
	for _, repo := range r.Repos {
		for _, p := range repo.Problems {
			out = append(out, fmt.Sprintf("repos.%s: %s", repo.Name, p))
		}
	}
	for _, s := range r.Services {
		for _, p := range s.Problems {
			out = append(out, fmt.Sprintf("services.%s: %s", s.Name, p))
		}
	}
	for _, t := range r.Tests {
		if t.Problem != "" {
			out = append(out, fmt.Sprintf("tests %s/%s: %s", t.Repo, t.Test, t.Problem))
		}
	}
	return out
}

type listCheck struct {
	Digest    string    `json:"digest"`
	State     ListState `json:"state"`
	CheckedAt time.Time `json:"checkedAt"`
}

// Scan reads the repositories in dirs and proposes a list from their
// Compose files.
func (l Lists) Scan(ctx context.Context, dirs []string) (ProjectScanResult, error) {
	var res ProjectScanResult
	repos := map[string]string{}
	services := map[string]any{}
	named := map[string]bool{}
	type usage struct{ repo, test, name string }
	var uses []usage
	for _, dir := range dirs {
		root, err := l.Repos.Root(ctx, dir)
		if err != nil {
			return ProjectScanResult{}, &ProjectError{Code: ProjectNoWorktree, Err: err}
		}
		if slices.ContainsFunc(res.Repos, func(r ScannedRepo) bool { return r.Root == root }) {
			continue
		}
		name := repoName(root, repos)
		repos[name] = root
		repo := ScannedRepo{Name: name, Root: root}
		for _, file := range composeNames {
			path := filepath.Join(root, file)
			if found, err := l.exists(path); err != nil || !found {
				if err != nil {
					return ProjectScanResult{}, err
				}
				continue
			}
			repo.Compose = append(repo.Compose, file)
			cf, err := l.Compose.Read(ctx, path, root)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s/%s: %v", name, file, err))
				continue
			}
			for _, svc := range sortedKeys(cf.Services) {
				c := Candidate{Name: svc, From: name + "/" + file, Image: cf.Services[svc].Image}
				problems := cf.Warnings
				if err := config.CheckCompose(cf.Services[svc]); err != nil {
					problems = append(slices.Clone(problems), strings.Split(err.Error(), "\n")...)
				}
				c.Problem = strings.Join(problems, "; ")
				res.Candidates = append(res.Candidates, c)
				if c.Problem != "" {
					res.Warnings = append(res.Warnings, fmt.Sprintf("%s in %s is left out of the draft: %s", svc, c.From, c.Problem))
					continue
				}
				if named[svc] {
					res.Warnings = append(res.Warnings, fmt.Sprintf("%q is defined in more than one Compose file; the draft keeps the first, %s", svc, services[svc].(map[string]string)["from"]))
					continue
				}
				named[svc] = true
				services[svc] = map[string]string{"from": c.From}
			}
		}
		settings, found, err := l.settings(root)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %v", name, err))
		}
		if found {
			for _, test := range sortedKeys(settings.Tests) {
				for _, u := range settings.Tests[test].Uses {
					use, _ := config.ParseUse(u)
					uses = append(uses, usage{repo: name, test: test, name: use.Name})
				}
			}
		}
		res.Repos = append(res.Repos, repo)
	}
	for _, u := range uses {
		if !named[u.name] {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s's test %q uses %q, which no Compose file defines: add it to the list as an app or an inline service", u.repo, u.test, u.name))
		}
	}
	slices.SortFunc(res.Candidates, func(a, b Candidate) int {
		return strings.Compare(a.Name+"\x00"+a.From, b.Name+"\x00"+b.From)
	})
	name := "project"
	if len(res.Repos) > 0 {
		name = res.Repos[0].Name
	}
	draft, err := json.MarshalIndent(map[string]any{"$schema": StackSchema, "name": name, "repos": repos, "services": services}, "", "  ")
	if err != nil {
		return ProjectScanResult{}, err
	}
	res.Draft = append(draft, '\n')
	return res, nil
}

// Check validates a proposed list against this machine: the repositories,
// the Compose services it reads and the services each member's tests name.
// It records the outcome for Apply and starts nothing.
func (l Lists) Check(ctx context.Context, content []byte) (ProjectCheckResult, error) {
	list, err := config.ParseServiceList(content)
	if err != nil {
		return ProjectCheckResult{}, &ProjectError{Code: ListInvalid, Err: err}
	}
	res := ProjectCheckResult{Name: list.Name, State: ListPassed}
	usable := map[string]bool{}
	others, err := l.otherProjects(list.Name)
	if err != nil {
		return ProjectCheckResult{}, err
	}
	for _, name := range sortedKeys(list.Repos) {
		repo := CheckedRepo{Name: name, Location: list.Repos[name]}
		repo.Problems = l.checkRepo(ctx, repo.Location)
		if other, ok := others[repo.Location]; ok {
			repo.Problems = append(repo.Problems, fmt.Sprintf("already in project %q; a repository belongs to one project", other))
		}
		usable[name] = len(repo.Problems) == 0
		res.Repos = append(res.Repos, repo)
	}

	files := map[string]config.ComposeFile{}
	fileErr := map[string]error{}
	for _, name := range sortedKeys(list.Services) {
		svc := list.Services[name]
		c := CheckedService{Name: name, Kind: svc.Kind, Repo: svc.Repo}
		switch svc.Kind {
		case config.KindCompose:
			c.Detail = svc.Repo + "/" + svc.Path
			if !usable[svc.Repo] {
				c.Problems = append(c.Problems, fmt.Sprintf("cannot read %s: repository %q has problems", svc.Path, svc.Repo))
				break
			}
			key := svc.Repo + "/" + svc.Path
			if _, ok := files[key]; !ok && fileErr[key] == nil {
				root := list.Repos[svc.Repo]
				files[key], fileErr[key] = l.Compose.Read(ctx, filepath.Join(root, svc.Path), root)
			}
			if fileErr[key] != nil {
				c.Problems = append(c.Problems, fileErr[key].Error())
				break
			}
			cs, ok := files[key].Services[svc.ComposeService]
			if !ok {
				c.Problems = append(c.Problems, fmt.Sprintf("%s has no service %q", svc.Path, svc.ComposeService))
				break
			}
			c.Problems = append(c.Problems, files[key].Warnings...)
			if err := config.CheckCompose(cs); err != nil {
				c.Problems = append(c.Problems, strings.Split(err.Error(), "\n")...)
			}
		case config.KindApp:
			c.Detail = svc.Repo + " app, " + string(svc.Source.Kind)
			if svc.Source.Kind == config.SourcePin {
				c.Detail += " " + svc.Source.Rev
			}
		case config.KindExternal:
			c.Detail = "external"
		default:
			c.Detail = svc.Provider + " " + svc.Image + svc.Command
		}
		res.Services = append(res.Services, c)
	}

	for _, name := range sortedKeys(list.Repos) {
		if !usable[name] {
			continue
		}
		settings, found, err := l.settings(list.Repos[name])
		if err != nil {
			i := slices.IndexFunc(res.Repos, func(r CheckedRepo) bool { return r.Name == name })
			res.Repos[i].Problems = append(res.Repos[i].Problems, err.Error())
			continue
		}
		if !found {
			continue
		}
		for _, test := range sortedKeys(settings.Tests) {
			def := settings.Tests[test]
			if len(def.Uses) == 0 {
				continue
			}
			t := CheckedTest{Repo: name, Test: test, Services: []string{}}
			var uses []config.Use
			for _, u := range def.Uses {
				use, _ := config.ParseUse(u)
				uses = append(uses, use)
			}
			resolved, err := config.Resolve(list, uses, name)
			if err != nil {
				t.Problem = err.Error()
			}
			for _, r := range resolved {
				t.Services = append(t.Services, r.String())
			}
			res.Tests = append(res.Tests, t)
		}
	}
	if len(res.Problems()) > 0 {
		res.State = ListBroken
	}
	rec, err := json.Marshal(listCheck{Digest: projectDigest(content), State: res.State, CheckedAt: l.Clock.Now().UTC()})
	if err != nil {
		return ProjectCheckResult{}, err
	}
	if err := l.Store.SaveListCheck(list.Name, rec); err != nil {
		return ProjectCheckResult{}, err
	}
	return res, nil
}

// Apply keeps a list on this machine when it is exactly what the last
// check passed.
func (l Lists) Apply(_ context.Context, content []byte, replace bool) (WriteResult, error) {
	list, err := config.ParseServiceList(content)
	if err != nil {
		return WriteResult{}, &ProjectError{Code: ListInvalid, Err: err}
	}
	data, err := l.Store.LoadListCheck(list.Name)
	if errors.Is(err, fs.ErrNotExist) {
		return WriteResult{}, &ProjectError{Code: ProjectNotChecked, Err: fmt.Errorf("no `redpact project check` ran for project %q", list.Name)}
	}
	if err != nil {
		return WriteResult{}, err
	}
	var rec listCheck
	if err := json.Unmarshal(data, &rec); err != nil || rec.Digest != projectDigest(content) {
		return WriteResult{}, &ProjectError{Code: ProjectNotChecked, Err: errors.New("this list differs from the last one `redpact project check` ran")}
	}
	if rec.State != ListPassed {
		return WriteResult{}, &ProjectError{Code: ProjectCheckFailed, Err: errors.New("the last check found problems")}
	}
	res := WriteResult{Path: l.Store.ListPath(list.Name), Action: ProjectCreated}
	_, err = l.Store.LoadList(list.Name)
	switch {
	case err == nil && !replace:
		return WriteResult{}, &ProjectError{Code: ListExists, Err: fmt.Errorf("project %q already exists on this machine", list.Name)}
	case err == nil:
		res.Action = ProjectReplaced
	case !errors.Is(err, fs.ErrNotExist):
		return WriteResult{}, err
	}
	if err := l.Store.SaveList(list.Name, content); err != nil {
		return WriteResult{}, err
	}
	return res, nil
}

// Save writes a kept list into one of its repositories, naming every
// repository by its origin remote, so the list can be committed and
// reviewed. The local list stays as this machine's map to the paths.
func (l Lists) Save(ctx context.Context, name, dir string, replace bool) (WriteResult, error) {
	content, err := l.Store.LoadList(name)
	if errors.Is(err, fs.ErrNotExist) {
		return WriteResult{}, &ProjectError{Code: NoList, Err: fmt.Errorf("no project %q on this machine", name)}
	}
	if err != nil {
		return WriteResult{}, err
	}
	list, err := config.ParseServiceList(content)
	if err != nil {
		return WriteResult{}, &ProjectError{Code: ListInvalid, Err: err}
	}
	root, err := l.Repos.Root(ctx, dir)
	if err != nil {
		return WriteResult{}, &ProjectError{Code: ProjectNoWorktree, Err: err}
	}
	member := false
	urls := map[string]string{}
	var missing []string
	for _, repo := range sortedKeys(list.Repos) {
		loc := list.Repos[repo]
		member = member || loc == root
		url, err := l.Repos.Remote(ctx, loc)
		if err != nil {
			return WriteResult{}, err
		}
		if url == "" {
			missing = append(missing, repo)
		}
		urls[repo] = url
	}
	if !member {
		return WriteResult{}, &ProjectError{Code: NotMember, Err: fmt.Errorf("%s is not a repository of project %q", root, name)}
	}
	if len(missing) > 0 {
		return WriteResult{}, &ProjectError{Code: NoRemote, Err: fmt.Errorf("these repositories have no origin remote: %s", strings.Join(missing, ", "))}
	}
	var raw map[string]any
	if err := json.Unmarshal(content, &raw); err != nil {
		return WriteResult{}, &ProjectError{Code: ListInvalid, Err: err}
	}
	raw["$schema"], raw["repos"] = StackSchema, urls
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return WriteResult{}, err
	}
	res := WriteResult{Path: filepath.Join(root, StackFile), Action: ProjectCreated}
	found, err := l.exists(res.Path)
	if err != nil {
		return WriteResult{}, err
	}
	if found {
		if !replace {
			return WriteResult{}, &ProjectError{Code: StackExists, Err: fmt.Errorf("%s already exists", res.Path)}
		}
		res.Action = ProjectReplaced
	}
	if err := l.Files.WriteFile(res.Path, append(out, '\n')); err != nil {
		return WriteResult{}, err
	}
	return res, nil
}

func (l Lists) checkRepo(ctx context.Context, loc string) []string {
	if !filepath.IsAbs(loc) {
		return []string{"location must be a path on this machine; a local list names repositories by path"}
	}
	root, err := l.Repos.Root(ctx, loc)
	if err != nil {
		return []string{"not a git repository: " + err.Error()}
	}
	if root != loc {
		return []string{fmt.Sprintf("is inside the repository at %s; name its root", root)}
	}
	return nil
}

// otherProjects maps each repository location of the other kept lists to
// its project.
func (l Lists) otherProjects(self string) (map[string]string, error) {
	names, err := l.Store.ListNames()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, name := range names {
		if name == self {
			continue
		}
		data, err := l.Store.LoadList(name)
		if err != nil {
			return nil, err
		}
		other, err := config.ParseServiceList(data)
		if err != nil {
			continue
		}
		for _, loc := range other.Repos {
			out[loc] = name
		}
	}
	return out, nil
}

func (l Lists) settings(root string) (config.Settings, bool, error) {
	data, err := l.Files.ReadFile(filepath.Join(root, ProjectSettingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return config.Settings{}, false, nil
	}
	if err != nil {
		return config.Settings{}, false, err
	}
	settings, _, err := config.Parse(data)
	if err != nil {
		return config.Settings{}, false, fmt.Errorf("settings: %w", err)
	}
	return settings, true, nil
}

func (l Lists) exists(path string) (bool, error) {
	_, err := l.Files.ReadFile(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}

// repoName names a repository after its folder, in the list's name shape,
// and keeps names unique.
func repoName(root string, taken map[string]string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(filepath.Base(root)) {
		switch {
		case (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9'):
			b.WriteRune(c)
		case b.Len() > 0:
			b.WriteRune('-')
		}
	}
	base := strings.TrimRight(b.String(), "-")
	if base == "" {
		base = "repo"
	}
	name := base
	for i := 2; taken[name] != ""; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

func projectDigest(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
