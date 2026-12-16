package checkout

import (
	"time"

	"github.com/wo658/redpact/internal/config"
)

// The repository, project and stack views. They describe what Redpact knows
// about repositories and their services, not Git history, so they live with
// the board rather than with the Git-shaped types in history.

// Repo is a repository Redpact knows through one of its checkouts.
type Repo struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	// Name is the main worktree's folder name.
	Name string `json:"name"`
	// Path is the main worktree's path.
	Path string `json:"path"`
	// Base is the branch work is merged into, or "" when it has none.
	Base string `json:"base"`
}

// BaseChoice is a repository's base branch and the branches it can be.
type BaseChoice struct {
	RepoID string `json:"repoId"`
	// Base is the branch work is merged into, or "" when it has none.
	Base string `json:"base"`
	// Chosen is true when a person picked Base, false when Redpact
	// inferred it. A chosen branch that is gone stays the base.
	Chosen bool `json:"chosen"`
	// Branches are the local branches, then the remote-tracking ones.
	Branches []string `json:"branches"`
}

// Project is the repositories that share one service list. A repository in no
// list is a project of its own.
type Project struct {
	// ID is the list's name, or the repository's ID for a repository in no
	// list.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Listed is true for a project kept in a service list.
	Listed bool `json:"listed"`
	// StackRepoID is the project's first repository with a known checkout,
	// or its first repository; the web reads it until it reads Repos.
	StackRepoID string        `json:"stackRepoId"`
	RepoIDs     []string      `json:"repoIds"`
	Repos       []ProjectRepo `json:"repos"`
}

// ProjectRepo is one repository of a project.
type ProjectRepo struct {
	ID string `json:"id"`
	// Name is the repository's name in the list, or its folder's name.
	Name string `json:"name"`
	Path string `json:"path"`
	// Known is true when Redpact has seen a checkout of it; only a known
	// repository can be read through the repository API.
	Known bool `json:"known"`
}

// Stack is a project's services and the
// instances of them that are running now.
type Stack struct {
	ProjectID string         `json:"projectId"`
	Services  []StackService `json:"services"`
}

// StackService is one service of a project's list.
type StackService struct {
	Name     string             `json:"name"`
	Kind     config.ServiceKind `json:"kind"`
	Provider string             `json:"provider,omitempty"`
	// Repo is the repository a Compose file or an app belongs to.
	Repo string `json:"repo,omitempty"`
	// RepoID is an app's repository, by the ID the repository API reads
	// it at.
	RepoID string `json:"repoId,omitempty"`
	Image  string `json:"image,omitempty"`
	// Path and ComposeService locate a Compose service.
	Path           string `json:"path,omitempty"`
	ComposeService string `json:"composeService,omitempty"`
	// Source is which code of its repository an app runs for other
	// repositories' tests: base or pin:<rev>.
	Source string `json:"source,omitempty"`
	// Detail says why when the state is not ready.
	State     config.State `json:"state"`
	Detail    string       `json:"detail"`
	Variants  []string     `json:"variants"`
	Uses      []string     `json:"uses"`
	Instances []Instance   `json:"instances"`
}

// InstanceState is where a running copy of a service stands.
type InstanceState string

const (
	InstanceStateStarting InstanceState = "starting"
	InstanceStateRunning  InstanceState = "running"
	InstanceStateFailed   InstanceState = "failed"
)

// Instance is one running copy of a service, started for a test run.
type Instance struct {
	Service string `json:"service"`
	// CheckoutID is the checkout whose run started it.
	CheckoutID string `json:"checkoutId"`
	Worktree   string `json:"worktree"`
	// Base is true for the base branch's worktree Redpact keeps to compare
	// failures; CheckoutID then names no known checkout.
	Base  bool          `json:"base,omitempty"`
	State InstanceState `json:"state"`
	Host  string        `json:"host,omitempty"`
	// Ports maps a container port, or 0 for an app, to its host port.
	Ports map[int]int `json:"ports,omitempty"`
	// Commit is the code an app runs, for another repository's app.
	Commit    string    `json:"commit,omitempty"`
	Detail    string    `json:"detail,omitempty"`
	StartedAt time.Time `json:"startedAt"`
}
