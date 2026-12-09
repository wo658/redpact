package setup

// State sums up a check.
type State string

const (
	// StatePassed means every test exited 0.
	StatePassed State = "passed"
	// StateFailing means every command ran but some exited non-zero, which may be
	// a real failure on this branch. Applying it needs the user's consent.
	StateFailing State = "failing"
	// StateBroken means a command could not run: not found, not executable,
	// timed out or canceled. Such settings are never applied.
	StateBroken State = "broken"
)
