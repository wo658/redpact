package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// ErrUpdating is returned while an update is already installed and the
// runtime is waiting to restart.
var ErrUpdating = errors.New("an update is already installed; the runtime restarts once its runs end")

// Memory keeps the last check across restarts, so a runtime that restarts
// often still asks once a day.
type Memory interface {
	// Load returns the zero time when nothing was checked yet.
	Load() (latest string, at time.Time, err error)
	Save(latest string, at time.Time) error
}

// View is what the dashboard shows of updates.
type View struct {
	Current    string     `json:"current"`
	Latest     string     `json:"latest,omitempty"`
	Available  bool       `json:"available"`
	CheckedAt  *time.Time `json:"checkedAt,omitempty"`
	FromSource bool       `json:"fromSource"`
	// Updating means the new binary is in place and the runtime restarts
	// on it once its runs end.
	Updating bool `json:"updating"`
}

// UpdateCheckEvery is how often the runtime asks whether a new day began;
// the check itself runs once a local day.
const UpdateCheckEvery = time.Hour

// Watch asks for the newest release once a local day and installs it when a
// person asks the runtime to.
type Watch struct {
	Service UpdateService `tstype:"-"`
	Memory  Memory
	// Now is the clock; its location decides where a day starts.
	Now func() time.Time
	// Restart asks the runtime to restart on the new binary after its
	// current runs.
	Restart func()

	mu       sync.Mutex
	loaded   bool
	latest   string
	at       time.Time
	updating bool
}

// View reports the running build and the last check.
func (w *Watch) View() View {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.load()
	v := View{Current: w.Service.Current, FromSource: w.Service.FromSource, Updating: w.updating}
	if w.Service.FromSource || w.at.IsZero() {
		return v
	}
	at := w.at
	v.Latest, v.CheckedAt = w.latest, &at
	v.Available = Newer(w.latest, w.Service.Current)
	return v
}

// Tick checks for a newer build unless it already did today. A failed
// check is tried again on the next tick.
func (w *Watch) Tick(ctx context.Context) error {
	if w.Service.FromSource {
		return nil
	}
	now := w.Now()
	w.mu.Lock()
	w.load()
	due := !sameDay(w.at, now)
	w.mu.Unlock()
	if !due {
		return nil
	}
	return w.ask(ctx, now)
}

// Check asks for the newest release now, even when today's check is done:
// a release published later in the day would otherwise wait for tomorrow.
func (w *Watch) Check(ctx context.Context) (View, error) {
	if w.Service.FromSource {
		return w.View(), ErrFromSource
	}
	err := w.ask(ctx, w.Now())
	return w.View(), err
}

func (w *Watch) ask(ctx context.Context, now time.Time) error {
	latest, err := w.Service.Source.Latest(ctx)
	if err != nil {
		return err
	}
	w.remember(latest, now)
	return nil
}

// Run checks at the start and on every tick until ctx ends; a failed
// check is logged and tried again on the next tick.
func (w *Watch) Run(ctx context.Context, every <-chan time.Time, log io.Writer) {
	for {
		if err := w.Tick(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(log, "redpact: update check: %v\n", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-every:
		}
	}
}

// Apply installs the newest build and asks the runtime to restart on it.
func (w *Watch) Apply(ctx context.Context) (View, error) {
	w.mu.Lock()
	busy := w.updating
	w.mu.Unlock()
	if busy {
		return w.View(), ErrUpdating
	}
	st, err := w.Service.Check(ctx)
	if err != nil {
		return w.View(), err
	}
	w.remember(st.Latest, w.Now())
	if !st.Available {
		return w.View(), nil
	}
	if _, err := w.Service.Apply(ctx); err != nil {
		return w.View(), err
	}
	w.mu.Lock()
	w.updating = true
	w.mu.Unlock()
	if w.Restart != nil {
		w.Restart()
	}
	return w.View(), nil
}

func (w *Watch) remember(latest string, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.loaded, w.latest, w.at = true, latest, at
	// Losing the record only means one more check.
	_ = w.Memory.Save(latest, at)
}

// load reads the remembered check once; w.mu is held.
func (w *Watch) load() {
	if w.loaded {
		return
	}
	w.loaded = true
	// A check from before the person changed channels says nothing about
	// this one.
	if latest, at, err := w.Memory.Load(); err == nil && isEdge(latest) == isEdge(w.Service.Current) {
		w.latest, w.at = latest, at
	}
}

// sameDay tells whether at falls on now's calendar day where now is.
func sameDay(at, now time.Time) bool {
	if at.IsZero() {
		return false
	}
	y1, m1, d1 := at.In(now.Location()).Date()
	y2, m2, d2 := now.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}
