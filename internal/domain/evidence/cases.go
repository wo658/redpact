package evidence

import (
	"unicode/utf8"

	"github.com/wo658/redpact/internal/domain/verdict"
)

// CaseStatus is how one test case ended, as its result file says.
type CaseStatus string

const (
	CasePassed  CaseStatus = "passed"
	CaseFailed  CaseStatus = "failed"
	CaseSkipped CaseStatus = "skipped"
)

// LineRange is a 1-based, inclusive range of lines in a kept log.
type LineRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// Case is one test case a command's result files or output name
// (decision 0020). It refines a failed command; the exit code still
// decides the command.
type Case struct {
	Suite      string     `json:"suite,omitempty"`
	Name       string     `json:"name"`
	Status     CaseStatus `json:"status"`
	DurationMs int64      `json:"durationMs,omitempty"`
	// Message is the failure's first words, such as an assertion message.
	Message string `json:"message,omitempty"`
	// Log is where the case's output is in the test's log; nil when it was
	// not written there.
	Log *LineRange `json:"log,omitempty"`
	// State is new_failure or broken_on_base once the failure was compared
	// with the base branch; empty when it was not.
	State verdict.TestState `json:"state,omitempty"`
	// Output is what the case printed, written into the log, not stored.
	Output string `json:"-"`
}

// CaseCounts counts a command's cases by status.
type CaseCounts struct {
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}

// MaxCases is how many failed cases a test keeps; the counts cover all.
const MaxCases = 100

// MaxMessage is how many bytes of a case's message a test keeps.
const MaxMessage = 2 << 10

// Failures counts cases by status and returns the failed ones, at most
// MaxCases, with their messages clipped. A run keeps only failures, since a
// large suite's passing cases would make every record heavy.
func Failures(all []Case) ([]Case, CaseCounts) {
	var counts CaseCounts
	var failed []Case
	for _, c := range all {
		switch c.Status {
		case CasePassed:
			counts.Passed++
		case CaseSkipped:
			counts.Skipped++
		case CaseFailed:
			counts.Failed++
			if len(failed) < MaxCases {
				c.Message = clipHead(c.Message, MaxMessage)
				failed = append(failed, c)
			}
		}
	}
	return failed, counts
}

// key identifies a case across runs of the same command.
func (c Case) key() string { return c.Suite + "\x00" + c.Name }

// MarkCases marks each failed case of a command as a new failure or one
// the base branch has too, matching cases by suite and name. base are the
// same command's cases on the base branch; a case the base branch did not
// fail, or did not have, is new. cases is left unchanged.
func MarkCases(cases, base []Case) (marked []Case, newFailures, baseFailures int) {
	failing := map[string]bool{}
	for _, c := range base {
		if c.Status == CaseFailed {
			failing[c.key()] = true
		}
	}
	marked = make([]Case, len(cases))
	for i, c := range cases {
		marked[i] = c
		if c.Status != CaseFailed {
			continue
		}
		if failing[c.key()] {
			marked[i].State = verdict.BrokenOnBase
			baseFailures++
			continue
		}
		marked[i].State = verdict.NewFailure
		newFailures++
	}
	return marked, newFailures, baseFailures
}

// Lines returns lines r of log with their line ends, clipped to its end.
func Lines(log []byte, r LineRange) []byte {
	line, start := 1, -1
	for i := 0; i < len(log); i++ {
		if line == r.From && start < 0 {
			start = i
		}
		if log[i] != '\n' {
			continue
		}
		if line == r.To {
			return log[start : i+1]
		}
		line++
	}
	if start < 0 {
		return nil
	}
	return log[start:]
}

// clipHead keeps the start of s, where a message says what failed, in at
// most n bytes, never splitting a UTF-8 sequence.
func clipHead(s string, n int) string {
	const marker = "…"
	if len(s) <= n {
		return s
	}
	cut := n - len(marker)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + marker
}
