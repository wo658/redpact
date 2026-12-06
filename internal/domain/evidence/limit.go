package evidence

import (
	"fmt"
	"unicode/utf8"
)

// MaxText is how many bytes of a test's detail a run keeps (decision 0001).
// Every copy of the run (record, list, CLI output) carries it.
const MaxText = 16 << 10

// Clip keeps the last MaxText bytes of s, where the error usually is, and
// says how many bytes it dropped. It never splits a UTF-8 sequence.
func Clip(s string) string {
	if len(s) <= MaxText {
		return s
	}
	cut := len(s) - MaxText
	for cut < len(s) && !utf8.RuneStart(s[cut]) {
		cut++
	}
	return fmt.Sprintf("…truncated %d bytes…\n", cut) + s[cut:]
}

// Limit clips a test's detail, leaving t unchanged.
func Limit(t Test) Test {
	t.Detail = Clip(t.Detail)
	return t
}
