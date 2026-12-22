package git

// Limits on what a listing returns. They live outside commits.go, whose
// types tygo writes for the web, so it does not turn them into a union.
const (
	// MaxCommits caps a commit graph or list, newest first.
	MaxCommits = 500
	// MaxFiles caps file lists.
	MaxFiles = 1000
	// MaxFileBytes is the largest file whose lines are returned.
	MaxFileBytes = 1 << 20
	// MaxImageBytes is the largest picture whose bytes are returned.
	MaxImageBytes = 32 << 20
	// binarySniff is how much of a file Git checks for a NUL byte.
	binarySniff = 8000
)
