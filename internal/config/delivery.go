package config

import "fmt"

// How is a way approved work reaches its base branch.
type How string

const (
	HowMerge How = "merge"
	HowPR    How = "pr"
)

// Delivery is the delivery key of settings.json and of config.json: which
// way the web UI offers first. An empty field is not set.
type Delivery struct {
	How How
}

type fileDelivery struct {
	How string `json:"how"`
}

func parseDelivery(f *fileDelivery) (Delivery, error) {
	if f == nil {
		return Delivery{}, nil
	}
	switch how := How(f.How); how {
	case "", HowMerge, HowPR:
		return Delivery{How: how}, nil
	}
	return Delivery{}, fmt.Errorf("delivery.how must be merge or pr, not %q", f.How)
}

// Over returns d with what it leaves unset taken from machine, then from
// the default, merge: the repository's settings win over the machine's.
func (d Delivery) Over(machine Delivery) Delivery {
	if d.How == "" {
		d.How = machine.How
	}
	if d.How == "" {
		d.How = HowMerge
	}
	return d
}
