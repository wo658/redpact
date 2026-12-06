package report

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/verdict"
)

// MaxFailureRequest bounds the text FailureRequest writes.
const MaxFailureRequest = 16 << 10

// excerptLines is how many lines of a case's log a request quotes.
const excerptLines = 20

// Failure is a failed case chosen for a change request (decision 0020).
type Failure struct {
	Test string
	Case evidence.Case
	// Log is the case's lines of the test's log; empty when it has none.
	Log string
}

// FailureRequest writes a change request that asks to fix failed cases:
// each case's test and name, what it means next to the base branch, its
// message and the start of its log lines.
func FailureRequest(base string, failures []Failure) string {
	var b strings.Builder
	b.WriteString("Fix these failing test cases:\n\n")
	// Room for the line that says what was left out.
	const tail = 64
	for i, f := range failures {
		entry := failureEntry(i+1, base, f)
		if b.Len()+len(entry) > MaxFailureRequest-tail {
			fmt.Fprintf(&b, "\n%d more failed cases left out.\n", len(failures)-i)
			break
		}
		b.WriteString(entry)
	}
	return b.String()
}

// maxLine bounds one quoted line, so a single long line cannot fill the
// request.
const maxLine = 200

func failureEntry(n int, base string, f Failure) string {
	var b strings.Builder
	name := f.Case.Name
	if f.Case.Suite != "" {
		name = f.Case.Suite + " > " + name
	}
	fmt.Fprintf(&b, "%d. %s: %s", n, f.Test, name)
	switch f.Case.State {
	case verdict.NewFailure:
		fmt.Fprintf(&b, " (new failure; passes on %s)", base)
	case verdict.BrokenOnBase:
		fmt.Fprintf(&b, " (fails on %s too)", base)
	}
	b.WriteString("\n")
	for line := range strings.Lines(f.Case.Message) {
		b.WriteString("   " + clip(strings.TrimRight(line, "\n")) + "\n")
	}
	var quoted []string
	for line := range strings.Lines(f.Log) {
		// Redpact's own header repeats the name above.
		if strings.HasPrefix(line, "[redpact] failed case ") {
			continue
		}
		quoted = append(quoted, clip(strings.TrimRight(line, "\n")))
	}
	if len(quoted) == 0 {
		return b.String()
	}
	b.WriteString("   ```\n")
	for i, line := range quoted {
		if i == excerptLines {
			fmt.Fprintf(&b, "   [%d more lines in the log]\n", len(quoted)-i)
			break
		}
		b.WriteString("   " + line + "\n")
	}
	b.WriteString("   ```\n")
	return b.String()
}

func clip(line string) string {
	if len(line) <= maxLine {
		return line
	}
	cut := maxLine
	for cut > 0 && !utf8.RuneStart(line[cut]) {
		cut--
	}
	return line[:cut] + "…"
}
