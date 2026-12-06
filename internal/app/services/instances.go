package services

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/domain/history"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/domain/stack"
)

// Instance states.
const (
	StateStarting = "starting"
	StateRunning  = "running"
	StateFailed   = "failed"
)

// MaxFailures caps the failures kept per project, oldest dropped first:
// worktrees that are gone never start again to clear theirs.
const MaxFailures = 20

// instances remembers what this runtime started and has not stopped, and
// the last failure per worktree, so the web can show a project's services
// (decision 0008, API). It forgets everything when the runtime stops, like
// the services themselves.
type instances struct {
	mu   sync.Mutex
	next int
	all  map[int]*instance
}

type instance struct {
	project string
	history.Instance
}

func (l *instances) add(project, service, worktree string, base bool, at time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.all == nil {
		l.all = map[int]*instance{}
	}
	l.next++
	l.all[l.next] = &instance{project: project, Instance: history.Instance{
		Service: service, CheckoutID: ident.Checkout(worktree), Worktree: worktree, Base: base, State: StateStarting, StartedAt: at,
	}}
	return l.next
}

func (l *instances) run(id int, ep stack.Endpoint, commit string) {
	l.update(id, func(in *instance) {
		in.State, in.Host, in.Commit = StateRunning, ep.Host, commit
		in.Ports = map[int]int{}
		for k, v := range ep.Ports {
			in.Ports[k] = v
		}
		if ep.Port != 0 {
			in.Ports[0] = ep.Port
		}
	})
}

func (l *instances) fail(id int, detail string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	in, ok := l.all[id]
	if !ok {
		return
	}
	in.State, in.Detail = StateFailed, detail
	var failed []int
	for other, o := range l.all {
		if o.project == in.project && o.State == StateFailed {
			failed = append(failed, other)
		}
	}
	slices.Sort(failed)
	for len(failed) > MaxFailures {
		delete(l.all, failed[0])
		failed = failed[1:]
	}
}

func (l *instances) update(id int, f func(*instance)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if in, ok := l.all[id]; ok {
		f(in)
	}
}

// remove drops a stopped instance; a failed one stays to say why until the
// worktree starts its services again.
func (l *instances) remove(id int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if in, ok := l.all[id]; ok && in.State != StateFailed {
		delete(l.all, id)
	}
}

// forget drops a worktree's failures before it starts again.
func (l *instances) forget(project, worktree string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, in := range l.all {
		if in.project == project && in.Worktree == worktree && in.State == StateFailed {
			delete(l.all, id)
		}
	}
}

func (l *instances) list(project string) []history.Instance {
	l.mu.Lock()
	defer l.mu.Unlock()
	ids := make([]int, 0, len(l.all))
	for id, in := range l.all {
		if in.project == project {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	out := make([]history.Instance, 0, len(ids))
	for _, id := range ids {
		in := l.all[id].Instance
		if in.Ports != nil {
			in.Ports = maps.Clone(in.Ports)
		}
		out = append(out, in)
	}
	return out
}

// Instances returns a project's services started by this runtime that are
// starting or running, and the last failure of each worktree, oldest first.
func (s *Service) Instances(project string) []history.Instance {
	return s.live.list(project)
}

func (s *Service) changed(project string) {
	if s.OnChange != nil {
		s.OnChange(project)
	}
}

// inBase reports whether root is one of the base branch's worktrees.
func (s *Service) inBase(root string) bool {
	if s.BaseDir == "" {
		return false
	}
	rel, err := filepath.Rel(s.BaseDir, root)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// now stamps an instance. It reads the wall clock, not s.Now, which paces
// readiness checks.
func (s *Service) now() time.Time {
	return time.Now().UTC()
}
