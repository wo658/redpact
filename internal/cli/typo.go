package cli

import (
	"fmt"
	"io"
	"strings"
)

var commandNames = []string{
	"connect", "doctor", "env", "explore", "guide", "help", "open", "project",
	"release", "result", "schema", "serve", "setup", "skills", "status", "test", "update", "version",
}

func argumentError(w io.Writer, command, kind, value string, names ...string) int {
	fmt.Fprintf(w, "%s: %s %q\n", command, kind, value)
	name, _, _ := strings.Cut(value, "=")
	if suggestion := closestName(name, names); suggestion != "" {
		fmt.Fprintf(w, "did you mean %q?\n", suggestion)
	}
	fmt.Fprintln(w, "Run \"redpact help\" for usage.")
	return ExitInput
}

func closestName(input string, names []string) string {
	letters := []rune(input)
	best, suggestion := 3, ""
	for _, name := range names {
		limit := 1
		if len(strings.TrimLeft(name, "-")) >= 5 {
			limit = 2
		}
		candidate := []rune(name)
		if delta := len(letters) - len(candidate); delta > limit || delta < -limit {
			continue
		}
		distance := editDistance(letters, candidate)
		if distance > 0 && distance <= limit && distance < best {
			best, suggestion = distance, name
		}
	}
	return suggestion
}

// editDistance counts insertions, deletions, replacements and adjacent swaps.
func editDistance(input, candidate []rune) int {
	older := make([]int, len(candidate)+1)
	previous := make([]int, len(candidate)+1)
	current := make([]int, len(candidate)+1)
	for i := range previous {
		previous[i] = i
	}
	for i, letter := range input {
		current[0] = i + 1
		for j, want := range candidate {
			cost := 0
			if letter != want {
				cost = 1
			}
			current[j+1] = min(current[j]+1, previous[j+1]+1, previous[j]+cost)
			if i > 0 && j > 0 && letter == candidate[j-1] && input[i-1] == want {
				current[j+1] = min(current[j+1], older[j-1]+1)
			}
		}
		older, previous, current = previous, current, older
	}
	return previous[len(candidate)]
}
