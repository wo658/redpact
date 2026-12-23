package checkout

import "time"

// BaseAppState is where a repository's base branch app stands.
type BaseAppState string

const (
	BaseAppStateStarting BaseAppState = "starting"
	BaseAppStateRunning  BaseAppState = "running"
	BaseAppStateFailed   BaseAppState = "failed"
	BaseAppStateStopped  BaseAppState = "stopped"
)

// BaseApp is a repository's app running in a container at the tip of its
// base branch, kept up for people and agents to look at.
type BaseApp struct {
	RepoID string `json:"repoId"`
	// Repo is the repository's main worktree.
	Repo   string `json:"repo"`
	Branch string `json:"branch,omitempty"`
	// State is running while an app answers at URL, even when a newer
	// commit is being prepared in Update.
	State BaseAppState `json:"state"`
	// Commit is the code that runs, or the code being prepared or that
	// failed when nothing runs.
	Commit    string     `json:"commit,omitempty"`
	URL       string     `json:"url,omitempty"`
	StartedAt *time.Time `json:"startedAt,omitempty"`
	// Detail says why the app failed.
	Detail string `json:"detail,omitempty"`
	// Update is a newer base commit being prepared, or the last one that
	// failed, while the app above keeps running.
	Update *BaseAppUpdate `json:"update,omitempty"`
}

// BaseAppUpdate is one commit of the base branch being prepared.
type BaseAppUpdate struct {
	Commit string       `json:"commit"`
	State  BaseAppState `json:"state"`
	Detail string       `json:"detail,omitempty"`
}

// WorktreeApp is a repository's app running in a container from one
// worktree's own files, for a person to try the change.
type WorktreeApp struct {
	// Declared: the worktree's settings say how to run an app in a
	// container, so it can be started.
	Declared  bool         `json:"declared"`
	State     BaseAppState `json:"state"`
	URL       string       `json:"url,omitempty"`
	StartedAt *time.Time   `json:"startedAt,omitempty"`
	// Detail says why the app failed.
	Detail string `json:"detail,omitempty"`
}
