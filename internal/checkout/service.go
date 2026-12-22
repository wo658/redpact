package checkout

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

// Errors the API maps to not_found and invalid_request.
var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid request")
)

// BoardGit reads repositories and worktrees.
type BoardGit interface {
	Base(ctx context.Context, repo string) (string, error)
	Graph(ctx context.Context, repo string, limit int) ([]git.Commit, []git.Branch, bool, error)
	HasCommit(ctx context.Context, repo, sha string) (bool, error)
	CommitChanges(ctx context.Context, repo, sha string, limit int) (git.Changes, error)
	// ResolutionChanges returns what a merge commit changed over what Git
	// merges by itself; git.ErrNotMerge for any other commit.
	ResolutionChanges(ctx context.Context, repo, sha string, limit int) (git.Changes, error)
	Tree(ctx context.Context, repo, sha string, limit int) (git.Tree, error)
	File(ctx context.Context, repo, sha, path string) ([]string, bool, error)
	Image(ctx context.Context, repo, blob string) ([]byte, bool, error)
	Log(ctx context.Context, dir, base string, limit int) ([]git.Commit, error)
	WorkingChanges(ctx context.Context, dir string, limit int) (git.Changes, error)
	// BranchChanges returns what the branch in dir committed since it left
	// base, compared with that fork point.
	BranchChanges(ctx context.Context, dir, base string, limit int) (git.Changes, error)
	// BranchFiles lists the files the branch in dir changed since it left
	// base, committed changes only.
	BranchFiles(ctx context.Context, dir, base string, limit int) ([]git.FileStat, error)
	WorkingTree(ctx context.Context, dir string, limit int) (git.Tree, error)
	WorkingFile(ctx context.Context, dir, path string) ([]string, bool, error)
	// Checkout returns the main worktree of the repository dir is in.
	Checkout(ctx context.Context, dir string) (repo, branch string, err error)
	// Start returns the commit the branch in dir was made at, "" when not
	// known, and the commit at HEAD.
	Start(ctx context.Context, dir string) (start, tip string, err error)
}

// Files reads a repository's settings file.
type Files interface {
	ReadFile(name string) ([]byte, error)
}

// settingsPath is where a repository keeps its settings.
const settingsPath = ".redpact/settings.json"

// Checkouts lists the known checkouts, most recently updated first.
type Checkouts interface {
	List() []evidence.Checkout
	Locate(id string) (evidence.Checkout, bool)
}

// Service is safe for concurrent use once its optional fields are set.
type Service struct {
	git       BoardGit
	files     Files
	checkouts Checkouts
	// Lists are the projects' service lists; nil makes every repository a
	// project of its own.
	Lists Lists
	// Instances are the services running now; nil reports none.
	Instances Instances
	// Engine tells whether Docker answers; nil takes it as answering.
	Engine Engine
	// Runs reads run records for the inbox; nil leaves runs out.
	Runs RunReader
	// Agents tells which agent Redpact started runs in a checkout; nil
	// reports none.
	Agents Agents
	// Bases reads and sets the base branch people pick; nil leaves every
	// base inferred.
	Bases BaseGit
	// Now tells the time for agent states; nil reads the clock.
	Now func() time.Time

	// boardReads keeps git's answers about checkouts for boards; nil
	// keeps none.
	boardReads *Cache

	listsMu    sync.Mutex
	listsCache []listed
	listsAt    time.Time
}

// Agents finds the agent Redpact started that runs in a checkout.
type Agents interface {
	Running(checkout string) string
}

// NewService returns a service.
func NewService(git BoardGit, files Files, checkouts Checkouts) *Service {
	return &Service{git: git, files: files, checkouts: checkouts}
}

// List returns the known repositories, the most recently used first.
func (s *Service) List(ctx context.Context) ([]Repo, error) {
	list := []Repo{}
	seen := map[string]bool{}
	owners := s.owners(ctx)
	for _, c := range s.checkouts.List() {
		if c.Repo == "" || seen[c.RepoID] {
			continue
		}
		seen[c.RepoID] = true
		r, err := s.describe(ctx, c, owners)
		if err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, nil
}

func (s *Service) repoFrom(ctx context.Context, id string, all []evidence.Checkout) (Repo, error) {
	c, err := findCheckout(id, all)
	if err != nil {
		return Repo{}, err
	}
	return s.describe(ctx, c, s.owners(ctx))
}

func (s *Service) describe(ctx context.Context, c evidence.Checkout, owners map[string]string) (Repo, error) {
	base, err := s.git.Base(ctx, c.Repo)
	if err != nil {
		return Repo{}, err
	}
	project := c.ProjectID
	if name, ok := owners[c.Repo]; ok {
		project = name
	}
	return Repo{ID: c.RepoID, ProjectID: project, Name: filepath.Base(c.Repo), Path: c.Repo, Base: base}, nil
}

// anyCheckout finds a checkout of repository id; only a repository with a
// known checkout may be read.
func (s *Service) anyCheckout(id string) (evidence.Checkout, error) {
	return findCheckout(id, s.checkouts.List())
}

func findCheckout(id string, all []evidence.Checkout) (evidence.Checkout, error) {
	for _, c := range all {
		if c.Repo != "" && c.RepoID == id {
			return c, nil
		}
	}
	return evidence.Checkout{}, fmt.Errorf("%w: unknown repository", ErrNotFound)
}

// Graph returns the repository's commit graph, newest first, marking the
// branches Redpact knows a checkout on.
func (s *Service) Graph(ctx context.Context, id string) (git.Graph, error) {
	return s.graph(ctx, id, nil)
}

func (s *Service) graph(ctx context.Context, id string, verdicts *Verdicts) (git.Graph, error) {
	all := s.checkouts.List()
	repo, err := s.repoFrom(ctx, id, all)
	if err != nil {
		return git.Graph{}, err
	}
	commits, branches, truncated, err := s.git.Graph(ctx, repo.Path, git.MaxCommits)
	if err != nil {
		return git.Graph{}, err
	}
	// The list is newest first, so a stale entry for a reused branch loses.
	onBranch := map[string]string{}
	for _, c := range all {
		if c.RepoID != id || c.Branch == "" {
			continue
		}
		if _, ok := onBranch[c.Branch]; !ok {
			onBranch[c.Branch] = c.ID
		}
	}
	for i, b := range branches {
		if checkout, ok := onBranch[b.Name]; ok && !b.Remote {
			branches[i].CheckoutID = &checkout
		}
	}
	if verdicts != nil {
		verdicts.Fill(ctx, repo.Path, commits)
	}
	return git.Graph{RepoID: id, Repo: repo.Name, Base: repo.Base, Commits: commits, Branches: branches, Truncated: truncated}, nil
}

// commit resolves a repository and checks that sha is one of its commits.
func (s *Service) commit(ctx context.Context, id, sha string) (string, error) {
	if !git.ValidSHA(sha) {
		return "", fmt.Errorf("%w: a commit must be a full 40-character lowercase ID", ErrInvalid)
	}
	c, err := s.anyCheckout(id)
	if err != nil {
		return "", err
	}
	ok, err := s.git.HasCommit(ctx, c.Repo, sha)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%w: unknown commit", ErrNotFound)
	}
	return c.Repo, nil
}

// CommitChanges returns what a commit changed against its first parent.
func (s *Service) CommitChanges(ctx context.Context, id, sha string) (git.Changes, error) {
	repo, err := s.commit(ctx, id, sha)
	if err != nil {
		return git.Changes{}, err
	}
	return s.git.CommitChanges(ctx, repo, sha, git.MaxFiles)
}

// ResolutionChanges returns what a merge commit changed over what Git merges
// by itself: how its conflicts were resolved.
func (s *Service) ResolutionChanges(ctx context.Context, id, sha string) (git.Changes, error) {
	repo, err := s.commit(ctx, id, sha)
	if err != nil {
		return git.Changes{}, err
	}
	changes, err := s.git.ResolutionChanges(ctx, repo, sha, git.MaxFiles)
	if errors.Is(err, git.ErrNotMerge) {
		return git.Changes{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return changes, err
}

// Tree returns the file paths at a commit.
func (s *Service) Tree(ctx context.Context, id, sha string) (git.Tree, error) {
	repo, err := s.commit(ctx, id, sha)
	if err != nil {
		return git.Tree{}, err
	}
	return s.git.Tree(ctx, repo, sha, git.MaxFiles)
}

// File returns one file's lines at a commit.
func (s *Service) File(ctx context.Context, id, sha, path string) (git.File, error) {
	if !git.ValidPath(path) {
		return git.File{}, fmt.Errorf("%w: path must be relative and slash-separated, without empty, . or .. segments", ErrInvalid)
	}
	repo, err := s.commit(ctx, id, sha)
	if err != nil {
		return git.File{}, err
	}
	lines, found, err := s.git.File(ctx, repo, sha, path)
	if err != nil {
		return git.File{}, err
	}
	if !found {
		return git.File{}, fmt.Errorf("%w: no such file at that commit", ErrNotFound)
	}
	return git.File{Path: path, Lines: lines}, nil
}

// Image returns the bytes of a picture stored in a repository, named by its
// Git blob as Changes lists it.
func (s *Service) Image(ctx context.Context, id, blob string) ([]byte, error) {
	if !git.ValidSHA(blob) {
		return nil, fmt.Errorf("%w: an image must be a full 40-character lowercase ID", ErrInvalid)
	}
	c, err := s.anyCheckout(id)
	if err != nil {
		return nil, err
	}
	data, found, err := s.git.Image(ctx, c.Repo, blob)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%w: no such image", ErrNotFound)
	}
	return data, nil
}

func (s *Service) checkout(id string) (evidence.Checkout, error) {
	c, ok := s.checkouts.Locate(id)
	if !ok || c.Repo == "" {
		return evidence.Checkout{}, fmt.Errorf("%w: unknown checkout", ErrNotFound)
	}
	return c, nil
}

// CheckoutChanges returns what the worktree's branch committed since it left
// the base, compared with that fork point, as a merge would bring it. Changes
// not committed are not part of it: they are not merged. Without a base there
// is nothing to compare with.
func (s *Service) CheckoutChanges(ctx context.Context, id string) (git.Changes, error) {
	c, err := s.checkout(id)
	if err != nil {
		return git.Changes{}, err
	}
	base, err := s.git.Base(ctx, c.Repo)
	if err != nil {
		return git.Changes{}, err
	}
	if base == "" {
		return git.Changes{Files: []git.FileChange{}}, nil
	}
	return s.git.BranchChanges(ctx, c.Path, base, git.MaxFiles)
}

// CheckoutTree returns the file paths in the worktree as it is now.
func (s *Service) CheckoutTree(ctx context.Context, id string) (git.Tree, error) {
	c, err := s.checkout(id)
	if err != nil {
		return git.Tree{}, err
	}
	return s.git.WorkingTree(ctx, c.Path, git.MaxFiles)
}

// CheckoutFile returns one file's lines in the worktree as it is now.
func (s *Service) CheckoutFile(ctx context.Context, id, path string) (git.File, error) {
	if !git.ValidPath(path) {
		return git.File{}, fmt.Errorf("%w: path must be relative and slash-separated, without empty, . or .. segments", ErrInvalid)
	}
	c, err := s.checkout(id)
	if err != nil {
		return git.File{}, err
	}
	lines, found, err := s.git.WorkingFile(ctx, c.Path, path)
	if err != nil {
		return git.File{}, err
	}
	if !found {
		return git.File{}, fmt.Errorf("%w: no such file in the worktree", ErrNotFound)
	}
	return git.File{Path: path, Lines: lines}, nil
}

// Tests returns the tests a repository declares, read from the settings in
// its main worktree as `redpact status` reads them there.
func (s *Service) Tests(_ context.Context, id string) (config.Listing, error) {
	c, err := s.anyCheckout(id)
	if err != nil {
		return config.Listing{}, err
	}
	data, err := s.files.ReadFile(filepath.Join(c.Repo, settingsPath))
	if errors.Is(err, fs.ErrNotExist) {
		return config.Missing(), nil
	}
	if err != nil {
		return config.Listing{}, err
	}
	return config.List(data), nil
}

// Work returns a repository's work board: its checkouts that are off the
// base branch, the most recently updated first.
func (s *Service) Work(ctx context.Context, id string) (Board, error) {
	all := s.checkouts.List()
	repo, err := s.repoFrom(ctx, id, all)
	if err != nil {
		return Board{}, err
	}
	return s.work(ctx, repo, all)
}

// work builds a repository's board from a list of checkouts already read.
// A checkout git cannot read, such as one whose folder was deleted, is
// left off with a warning, so one bad checkout does not empty the board.
func (s *Service) work(ctx context.Context, repo Repo, all []evidence.Checkout) (Board, error) {
	b := Board{Repo: repo.Name, Base: repo.Base, Items: []Item{}, Warnings: []string{}}
	if repo.Base == "" {
		return b, nil
	}
	var off []evidence.Checkout
	for _, c := range all {
		if c.RepoID == repo.ID && c.Repo == "" && c.Report != nil && c.Report.State == evidence.ReportStateMerged {
			b.Items = append(b.Items, NewItem(c, repo.Base, nil, git.Changes{}))
			continue
		}
		if c.RepoID != repo.ID || c.Repo == "" || c.Branch == "" || c.Branch == repo.Base {
			continue
		}
		off = append(off, c)
	}
	for i, r := range s.items(ctx, off, repo.Base) {
		if r.err != nil {
			if c := off[i]; c.Report != nil && c.Report.State == evidence.ReportStateMerged {
				c.Ahead, c.Behind = nil, nil
				b.Items = append(b.Items, NewItem(c, repo.Base, nil, git.Changes{}))
			}
			b.Warnings = append(b.Warnings, fmt.Sprintf("cannot read the checkout at %s: %v", off[i].Path, r.err))
			continue
		}
		b.Items = append(b.Items, r.item)
	}
	return b, nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
