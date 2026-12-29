package runner

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

// BaselineGit reads a repository's base branch and keeps a worktree at a commit.
type BaselineGit interface {
	Checkout(ctx context.Context, dir string) (repo, branch string, err error)
	Base(ctx context.Context, repo string) (string, error)
	Resolve(ctx context.Context, dir, rev string) (string, error)
	Detached(ctx context.Context, repo, path, commit string) error
	// Conflicts lists the paths that conflict when head is merged into
	// base, without touching the worktree.
	Conflicts(ctx context.Context, dir, base, head string) ([]string, error)
}

// Runner reads a folder's workspace settings and runs test definitions in
// it. ws is the container to run in, nil for the host. vars are set on top
// of each command's environment.
type Runner interface {
	Workspace(root, repo string) (*config.Workspace, error)
	// Conditions is a digest of what decides def's result in the worktree at
	// root besides the code, the command and the workspace; contained is
	// whether it runs in a workspace container.
	Conditions(ctx context.Context, root string, def config.Def, contained bool, env []string) string
	RunIn(ctx context.Context, root string, defs []config.Def, ws *config.Workspace, env []string, vars map[string]string, obs Observer) []TestRun
}

// Ref is a repository's base branch at one moment.
type Ref struct {
	// Repo is the main worktree's path.
	Repo   string
	Branch string
	Commit string
	// Tree is the commit's tree, to tell whether a worktree holds the same
	// code.
	Tree string
}

// Baseline is safe for concurrent use.
type Baseline struct {
	git    BaselineGit
	runner Runner
	// dir holds one worktree per repository, named by its repo ID.
	dir string

	mu sync.Mutex
	// busy has one lock per repository: its base worktree runs one command
	// at a time, like any worktree.
	busy map[string]*sync.Mutex
	// done remembers results, since a commit's code never changes. Their
	// cases are kept only as the failed ones' names, all a comparison
	// needs, so a large suite does not stay in memory.
	done map[key]TestRun
}

type key struct {
	repo, commit, name, dir, command string
	// conditions is what else decides the result: the same command in
	// another environment is another test.
	conditions string
	// results is how the command's cases are read, since a run read
	// another way names other cases.
	results config.Results
	// contained keeps a result from answering a run in the other kind of
	// place: the base commit may only be compared in its own.
	contained bool
	// local is the workspace the main worktree's settings name. Settings
	// kept out of Git change without a commit.
	local string
}

// NewBaseline returns a service that keeps its worktrees under dir.
func NewBaseline(git BaselineGit, r Runner, dir string) *Baseline {
	return &Baseline{git: git, runner: r, dir: dir, busy: map[string]*sync.Mutex{}, done: map[key]TestRun{}}
}

// Ref returns the base branch of the repository that root is a worktree of.
// Branch is empty when the repository has no base branch or it has no
// commit yet.
func (s *Baseline) Ref(ctx context.Context, root string) (Ref, error) {
	repo, _, err := s.git.Checkout(ctx, root)
	if err != nil {
		return Ref{}, err
	}
	branch, err := s.git.Base(ctx, repo)
	if err != nil || branch == "" {
		return Ref{}, err
	}
	commit, err := s.git.Resolve(ctx, repo, branch+"^{commit}")
	if err != nil || commit == "" {
		return Ref{}, err
	}
	tree, err := s.git.Resolve(ctx, repo, commit+"^{tree}")
	if err != nil {
		return Ref{}, err
	}
	return Ref{Repo: repo, Branch: branch, Commit: commit, Tree: tree}, nil
}

// Conflicts previews merging the HEAD of the worktree at root into ref's
// commit and returns the paths that conflict. The base
// branch's own checkout and a repository without a base have nothing to
// merge into, so they are not checked.
func (s *Baseline) Conflicts(ctx context.Context, root string, ref Ref) ([]string, error) {
	if ref.Commit == "" {
		return nil, nil
	}
	_, branch, err := s.git.Checkout(ctx, root)
	if err != nil {
		return nil, err
	}
	if branch == ref.Branch {
		return nil, nil
	}
	return s.git.Conflicts(ctx, root, ref.Commit, "HEAD")
}

// Path is where a repository's base worktree is kept.
func (s *Baseline) Path(repo string) string {
	return filepath.Join(s.dir, evidence.RepoID(repo))
}

// Run runs defs on ref's commit and returns one result per def, in order.
// Commands that ran to their end on that commit before are not run again,
// and obs hears nothing of them. The error is set when the worktree cannot
// be made, or when the commit's settings cannot be read or do not run tests
// where the worktree ran them, in a container or on the host.
//
// The container is the commit's own, not the one the worktree's run was
// planned with: a workspace a branch adds or changes is part of what is
// being compared, so its own faults must not show up as the base's.
func (s *Baseline) Run(ctx context.Context, ref Ref, defs []config.Def, contained bool, env []string, obs Observer) ([]TestRun, error) {
	lock := s.lock(ref.Repo)
	lock.Lock()
	defer lock.Unlock()

	local := s.local(ref)
	keys := make([]key, len(defs))
	for i, def := range defs {
		keys[i] = keyOf(ref, def, contained, local, s.runner.Conditions(ctx, ref.Repo, def, contained, env))
	}
	out := make([]TestRun, len(defs))
	var todo []config.Def
	var at []int
	s.mu.Lock()
	for i, def := range defs {
		if run, ok := s.done[keys[i]]; ok {
			out[i] = run
			continue
		}
		todo = append(todo, def)
		at = append(at, i)
	}
	s.mu.Unlock()
	if len(todo) == 0 {
		return out, nil
	}

	path := s.Path(ref.Repo)
	if err := s.git.Detached(ctx, ref.Repo, path, ref.Commit); err != nil {
		return nil, err
	}
	ws, err := s.workspace(path, ref, contained)
	if err != nil {
		return nil, err
	}
	// The base branch runs whole commands only.
	runs := s.runner.RunIn(ctx, path, todo, ws, env, Vars(config.ScopeFull, "", ""), obs)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, run := range runs {
		out[at[i]] = run
		// A command that did not run to its end may do so next time.
		if run.Status != RunnerFailed {
			s.done[keys[at[i]]] = remembered(run)
		}
	}
	return out, nil
}

// local describes the workspace in the settings of ref's main worktree, empty
// when there is none. Settings that cannot be read matter only to a run that
// needs them, which reports them itself.
func (s *Baseline) local(ref Ref) string {
	ws, err := s.runner.Workspace(ref.Repo, ref.Repo)
	if err != nil || ws == nil {
		return ""
	}
	return fmt.Sprintf("%+v", *ws)
}

// workspace returns the workspace the settings at path, ref's commit, name.
func (s *Baseline) workspace(path string, ref Ref, contained bool) (*config.Workspace, error) {
	ws, err := s.runner.Workspace(path, ref.Repo)
	if err != nil {
		return nil, fmt.Errorf("cannot read the settings on %s: %w", ref.Branch, err)
	}
	switch {
	case contained && ws == nil:
		return nil, fmt.Errorf("the tests ran in a container here, but %s has no workspace", ref.Branch)
	case !contained && ws != nil:
		return nil, fmt.Errorf("the tests ran on the host here, but %s runs them in a container", ref.Branch)
	}
	return ws, nil
}

func keyOf(ref Ref, def config.Def, contained bool, local, conditions string) key {
	k := key{repo: ref.Repo, commit: ref.Commit, name: def.Name, dir: def.Dir, command: def.Command, conditions: conditions, contained: contained, local: local}
	if def.Results != nil {
		k.results = *def.Results
	}
	return k
}

// remembered is run with its cases cut down to the failed ones' names.
func remembered(run TestRun) TestRun {
	var failed []evidence.Case
	for _, c := range run.Cases {
		if c.Status == evidence.CaseStatusFailed {
			failed = append(failed, evidence.Case{Suite: c.Suite, Name: c.Name, Status: c.Status})
		}
	}
	run.Cases = failed
	return run
}

func (s *Baseline) lock(repo string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.busy[repo]
	if !ok {
		l = &sync.Mutex{}
		s.busy[repo] = l
	}
	return l
}
