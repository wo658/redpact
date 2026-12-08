package evidence

import "time"

// Clock tells the time. The shell passes one in, so the rules here never
// read the time themselves and tests can fix it.
type Clock interface {
	Now() time.Time
}

// Publisher receives runtime events: runs, tests, reports, merges,
// agents and diagrams.
type Publisher interface {
	Publish(e Event)
}
