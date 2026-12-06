package config

import "fmt"

// Ways approved work reaches its base branch (decision 0025).
const (
	DeliverMerge = "merge"
	DeliverPR    = "pr"
)

// Delivery is the delivery key of settings.json and of config.json: which
// way the web UI offers first. An empty field is not set.
type Delivery struct {
	How string
}

type fileDelivery struct {
	How string `json:"how"`
}

func parseDelivery(f *fileDelivery) (Delivery, error) {
	if f == nil {
		return Delivery{}, nil
	}
	switch f.How {
	case "", DeliverMerge, DeliverPR:
		return Delivery{How: f.How}, nil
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
		d.How = DeliverMerge
	}
	return d
}
