// Package board shapes the work board: each agent checkout seen against its
// base branch, for the web's home and graph screens.
package board

import (
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/history"
)

// AgentState is whether an agent is working in the checkout.
type AgentState string

const (
	Idle AgentState = "idle"
	// Editing: files in the worktree changed within ActiveWindow, most
	// likely the user's own agent at work. Redpact cannot see that agent,
	// so this is a guess from the files.
	Editing AgentState = "editing"
	// Working: an agent Redpact started runs in the checkout.
	Working AgentState = "working"
)

// ActiveWindow is how recent a change must be for Editing.
const ActiveWindow = 2 * time.Minute

// Board is every agent checkout Redpact knows.
type Board struct {
	Repo        string       `json:"repo"`
	Base        string       `json:"base"`
	BaseCommits []BaseCommit `json:"baseCommits"`
	Items       []Item       `json:"items"`
	// Warnings name checkouts left off the board because git could not
	// read them, such as one whose folder was deleted.
	Warnings []string `json:"warnings"`
}

// BaseCommit is one commit of the base branch.
type BaseCommit struct {
	SHA     string    `json:"sha"`
	Message string    `json:"message"`
	At      time.Time `json:"at"`
}

// Item is one checkout on the board.
type Item struct {
	CheckoutID string `json:"checkoutId"`
	// Path is the worktree's folder.
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Base   string `json:"base"`
	// Title is the branch name: work is named by its branch. It stays for
	// clients that still read it.
	Title      string     `json:"title"`
	Agent      string     `json:"agent"`
	AgentState AgentState `json:"agentState"`
	// AgentID is the agent Redpact started that runs in the checkout.
	AgentID string `json:"agentId,omitempty"`
	// Session stays null until agent hooks report one.
	Session *struct{} `json:"session"`
	// Delivery is where the merge manager stands with the work; its state
	// is none when nothing was asked.
	Delivery evidence.Delivery `json:"delivery"`
	// ForkedFrom is the base commit the branch left from, when known.
	ForkedFrom string     `json:"forkedFrom"`
	ForkedAt   *time.Time `json:"forkedAt"`
	Ahead      *int       `json:"ahead"`
	// Landed: the branch's own commits are on its base (history.Landed),
	// merged through Redpact or not.
	Landed        bool                `json:"landed"`
	Behind        *int                `json:"behind"`
	Verdict       *evidence.Verdict   `json:"verdict"`
	Report        *evidence.ReportRef `json:"report"`
	QueuePosition *int                `json:"queuePosition"`
	Files         []ChangedFile       `json:"files"`
	Uncommitted   *Uncommitted        `json:"uncommitted"`
	Activity      []Event             `json:"activity"`
	UpdatedAt     time.Time           `json:"updatedAt"`
}

// ChangedFile is one file the branch changed.
type ChangedFile struct {
	Path       string `json:"path"`
	Insertions int    `json:"insertions"`
	Deletions  int    `json:"deletions"`
}

// Uncommitted sums a worktree's changes that are not committed yet.
type Uncommitted struct {
	Files      int       `json:"files"`
	Insertions int       `json:"insertions"`
	Deletions  int       `json:"deletions"`
	At         time.Time `json:"at"`
}

// Event is one entry of an item's activity.
type Event struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	Label   string    `json:"label"`
	Outcome string    `json:"outcome,omitempty"`
}

// NewItem builds a checkout's item from its commits since the base, newest
// first, and its uncommitted changes.
func NewItem(c evidence.Checkout, base string, commits []history.Commit, working history.Changes) Item {
	it := Item{
		CheckoutID:    c.ID,
		Path:          c.Path,
		Branch:        c.Branch,
		Base:          base,
		Title:         c.Branch,
		AgentState:    Idle,
		Delivery:      evidence.NoDelivery(),
		Ahead:         c.Ahead,
		Behind:        c.Behind,
		Verdict:       c.Verdict,
		Report:        c.Report,
		QueuePosition: c.QueuePosition,
		Files:         []ChangedFile{},
		Activity:      []Event{},
		UpdatedAt:     c.UpdatedAt,
	}
	if c.Delivery != nil {
		it.Delivery = c.Delivery.Whole()
	}
	if len(commits) > 0 {
		first := commits[len(commits)-1]
		if len(first.Parents) > 0 {
			it.ForkedFrom = first.Parents[0]
		}
	}
	if len(working.Files) > 0 {
		// The files say when they changed; a worktree with only deletions
		// falls back to its last run.
		u := Uncommitted{Files: len(working.Files), At: c.UpdatedAt}
		if !working.ChangedAt.IsZero() {
			u.At = working.ChangedAt
		}
		for _, f := range working.Files {
			ins, del := LineStats(f.Old, f.New)
			u.Insertions += ins
			u.Deletions += del
		}
		it.Uncommitted = &u
	}
	return it
}

// LineStats counts the lines only in new as insertions and those only in old
// as deletions. It compares lines as multisets, which ignores moves: enough
// for a summary and linear in the file size, unlike a full diff.
func LineStats(old, new []string) (insertions, deletions int) {
	seen := map[string]int{}
	for _, l := range old {
		seen[l]++
	}
	for _, l := range new {
		if seen[l] > 0 {
			seen[l]--
			continue
		}
		insertions++
	}
	for _, n := range seen {
		deletions += n
	}
	return insertions, deletions
}

// WithAgent fills the item's agent state as of now; agentID is an agent
// Redpact started that runs in the checkout, or empty.
func WithAgent(it Item, now time.Time, agentID string) Item {
	it.AgentID = agentID
	switch {
	case agentID != "":
		it.AgentState = Working
	case it.Uncommitted != nil && now.Sub(it.Uncommitted.At) <= ActiveWindow:
		it.AgentState = Editing
	default:
		it.AgentState = Idle
	}
	return it
}
