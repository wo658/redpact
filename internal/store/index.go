package store

import (
	"slices"
	"sync"

	"github.com/wo658/redpact/internal/evidence"
)

// Index is a Store that keeps every run's brief in memory, so listing runs
// costs the length of the list rather than a read of every run.json. The
// records stay the source of truth: Load rebuilds the index from them, and
// nothing of it is written to disk, so there is nothing to go stale or to
// delete. Only runs saved through the index update it.
type Index struct {
	Store

	mu   sync.Mutex
	runs map[string]evidence.Run
	// ids and byCheckout hold run IDs in ascending order, which is start
	// time order.
	ids        []string
	byCheckout map[string][]string
}

// NewIndex returns an empty index over s. Call Load before listing.
func NewIndex(s Store) *Index {
	return &Index{Store: s, runs: map[string]evidence.Run{}, byCheckout: map[string][]string{}}
}

// Load reads every record once, replaces the index with them and returns
// them newest first.
func (x *Index) Load() ([]evidence.Run, error) {
	runs, err := x.ListRuns()
	if err != nil {
		return nil, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.runs = map[string]evidence.Run{}
	x.ids = nil
	x.byCheckout = map[string][]string{}
	for _, r := range runs {
		x.put(r)
	}
	return runs, nil
}

// SaveRun writes the record and, once it is written, updates the index.
func (x *Index) SaveRun(run evidence.Run) error {
	if err := x.Store.SaveRun(run); err != nil {
		return err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.put(run)
	return nil
}

// LoadRun answers a run the index holds from memory, and reads any other
// from its record: the inbox asks for two runs per row.
func (x *Index) LoadRun(id string) (evidence.Run, error) {
	x.mu.Lock()
	run, ok := x.runs[id]
	x.mu.Unlock()
	if ok {
		return run, nil
	}
	return x.Store.LoadRun(id)
}

// Latest lists runs newest first, optionally for one checkout and at most
// limit (0 means all).
func (x *Index) Latest(checkout string, limit int) []evidence.Run {
	x.mu.Lock()
	defer x.mu.Unlock()
	ids := x.ids
	if checkout != "" {
		ids = x.byCheckout[checkout]
	}
	n := len(ids)
	if limit > 0 {
		n = min(n, limit)
	}
	out := make([]evidence.Run, 0, n)
	for i := len(ids) - 1; len(out) < n; i-- {
		out = append(out, x.runs[ids[i]])
	}
	return out
}

// put adds or replaces a brief. x.mu must be held.
func (x *Index) put(b evidence.Run) {
	if old, ok := x.runs[b.ID]; ok && old.CheckoutID != b.CheckoutID {
		x.byCheckout[old.CheckoutID] = remove(x.byCheckout[old.CheckoutID], b.ID)
	}
	x.runs[b.ID] = b
	x.ids = insert(x.ids, b.ID)
	x.byCheckout[b.CheckoutID] = insert(x.byCheckout[b.CheckoutID], b.ID)
}

func insert(ids []string, id string) []string {
	i, found := slices.BinarySearch(ids, id)
	if found {
		return ids
	}
	return slices.Insert(ids, i, id)
}

func remove(ids []string, id string) []string {
	i, found := slices.BinarySearch(ids, id)
	if !found {
		return ids
	}
	return slices.Delete(ids, i, i+1)
}
