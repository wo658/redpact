// Package baseline runs commands on a repository's base branch, in a
// worktree Redpact keeps for that purpose, so a failure in a checkout can be
// told from one the base branch already has (decision 0013).
package baseline

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/domain/scope"
	"github.com/wo658/redpact/internal/domain/testdef"
)

// Git reads a repository's base branch and keeps a worktree at a commit.
type Git interface {
	Checkout(ctx context.Context, dir string) (repo, branch string, err error)
	Base(ctx context.Context, repo string) (string, error)
	Resolve(ctx context.Context, dir, rev string) (string, error)
	Detached(ctx context.Context, repo, path, commit string) error
	// Conflicts lists the paths that conflict when head is merged into
	// base, without touching the worktree.
	Conflicts(ctx context.Context, dir, base, head string) ([]string, error)
}

// Runner runs test definitions in a folder. vars are set on top of each
// command's environment.
type Runner interface {
	Run(ctx context.Context, root string, defs []testdef.Def, env []string, vars map[string]string, obs runner.Observer) []runner.TestRun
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

// Service is safe for concurrent use.
type Service struct {
	git    Git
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
	done map[key]runner.TestRun
}

type key struct {
	repo, commit, name, dir, command string
	// results is how the command's cases are read, since a run read
	// another way names other cases.
	results testdef.Results
}

// New returns a service that keeps its worktrees under dir.
func New(git Git, r Runner, dir string) *Service {
	return &Service{git: git, runner: r, dir: dir, busy: map[string]*sync.Mutex{}, done: map[key]runner.TestRun{}}
}

// Ref returns the base branch of the repository that root is a worktree of.
// Branch is empty when the repository has no base branch or it has no
// commit yet.
func (s *Service) Ref(ctx context.Context, root string) (Ref, error) {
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
// commit and returns the paths that conflict (decision 0014). The base
// branch's own checkout and a repository without a base have nothing to
// merge into, so they are not checked.
func (s *Service) Conflicts(ctx context.Context, root string, ref Ref) ([]string, error) {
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
func (s *Service) Path(repo string) string {
	return filepath.Join(s.dir, ident.Repo(repo))
}

// Run runs defs on ref's commit and returns one result per def, in order.
// Commands that ran to their end on that commit before are not run again,
// and obs hears nothing of them. The error is set when the worktree cannot
// be made.
func (s *Service) Run(ctx context.Context, ref Ref, defs []testdef.Def, env []string, obs runner.Observer) ([]runner.TestRun, error) {
	lock := s.lock(ref.Repo)
	lock.Lock()
	defer lock.Unlock()

	out := make([]runner.TestRun, len(defs))
	var todo []testdef.Def
	var at []int
	s.mu.Lock()
	for i, def := range defs {
		if run, ok := s.done[keyOf(ref, def)]; ok {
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
	// The base branch runs whole commands only (decision 0016).
	runs := s.runner.Run(ctx, path, todo, env, runner.Vars(scope.Full, "", ""), obs)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, run := range runs {
		out[at[i]] = run
		// A command that did not run to its end may do so next time.
		if run.Status != runner.RunnerFailed {
			s.done[keyOf(ref, todo[i])] = remembered(run)
		}
	}
	return out, nil
}

func keyOf(ref Ref, def testdef.Def) key {
	k := key{repo: ref.Repo, commit: ref.Commit, name: def.Name, dir: def.Dir, command: def.Command}
	if def.Results != nil {
		k.results = *def.Results
	}
	return k
}

// remembered is run with its cases cut down to the failed ones' names.
func remembered(run runner.TestRun) runner.TestRun {
	var failed []evidence.Case
	for _, c := range run.Cases {
		if c.Status == evidence.CaseFailed {
			failed = append(failed, evidence.Case{Suite: c.Suite, Name: c.Name, Status: c.Status})
		}
	}
	run.Cases = failed
	return run
}

func (s *Service) lock(repo string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.busy[repo]
	if !ok {
		l = &sync.Mutex{}
		s.busy[repo] = l
	}
	return l
}
