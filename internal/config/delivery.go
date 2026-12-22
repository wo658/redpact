package config

import "fmt"

// How is a way approved work reaches its base branch.
type How string

const (
	HowMerge How = "merge"
	HowPR    How = "pr"
)

// Conflicts is what happens to a merge once a merge agent wrote code for it.
type Conflicts string

const (
	// ConflictsMerge lands the merge when its tests pass.
	ConflictsMerge Conflicts = "merge"
	// ConflictsReview puts the merge on the work's own branch and lands
	// nothing until a person has read it.
	ConflictsReview Conflicts = "review"
)

// Delivery is the delivery key of settings.json and of config.json: which
// way the web UI offers first, and whether a person reads how conflicts were
// resolved. An empty field is not set.
type Delivery struct {
	How       How
	Conflicts Conflicts
}

type fileDelivery struct {
	How       string `json:"how"`
	Conflicts string `json:"conflicts"`
}

func parseDelivery(f *fileDelivery) (Delivery, error) {
	if f == nil {
		return Delivery{}, nil
	}
	d := Delivery{How: How(f.How), Conflicts: Conflicts(f.Conflicts)}
	switch d.How {
	case "", HowMerge, HowPR:
	default:
		return Delivery{}, fmt.Errorf("delivery.how must be merge or pr, not %q", f.How)
	}
	switch d.Conflicts {
	case "", ConflictsMerge, ConflictsReview:
	default:
		return Delivery{}, fmt.Errorf("delivery.conflicts must be merge or review, not %q", f.Conflicts)
	}
	return d, nil
}

// Over returns d with what it leaves unset taken from machine, then from
// the defaults, merge for both: the repository's settings win over the machine's.
func (d Delivery) Over(machine Delivery) Delivery {
	if d.How == "" {
		d.How = machine.How
	}
	if d.How == "" {
		d.How = HowMerge
	}
	if d.Conflicts == "" {
		d.Conflicts = machine.Conflicts
	}
	if d.Conflicts == "" {
		d.Conflicts = ConflictsMerge
	}
	return d
}
