package environ

import (
	"bytes"
	"cmp"
	"slices"
)

// MinMasked is the shortest value a Masker hides; masking shorter values
// such as "1" or "dev" would ruin every log (decision 0017).
const MinMasked = 4

// Mask replaces a hidden value in output.
const Mask = "***"

// Masker hides values in output that arrives in pieces. It holds back only
// a tail that could still become a value, so output streams with little
// delay. It is not safe for concurrent use.
type Masker struct {
	values [][]byte
	held   []byte
}

// NewMasker hides the values of MinMasked bytes or more.
func NewMasker(values []string) *Masker {
	m := &Masker{}
	for _, v := range values {
		if len(v) >= MinMasked {
			m.values = append(m.values, []byte(v))
		}
	}
	// Longer values first, so one that contains another is hidden whole.
	slices.SortFunc(m.values, func(a, b []byte) int { return cmp.Compare(len(b), len(a)) })
	return m
}

// Write returns the part of the output seen so far that is safe to show.
func (m *Masker) Write(p []byte) []byte {
	if len(m.values) == 0 {
		return p
	}
	buf := append(m.held, p...)
	m.held = nil
	return m.scan(buf, false)
}

// Flush returns what was held back, once the output has ended.
func (m *Masker) Flush() []byte {
	buf := m.held
	m.held = nil
	return m.scan(buf, true)
}

func (m *Masker) scan(buf []byte, final bool) []byte {
	var out []byte
	for i := 0; i < len(buf); {
		rest := buf[i:]
		if !final && m.couldStart(rest) {
			m.held = slices.Clone(rest)
			break
		}
		if n := m.match(rest); n > 0 {
			out = append(out, Mask...)
			i += n
			continue
		}
		out = append(out, buf[i])
		i++
	}
	return out
}

// couldStart reports whether rest is the start of a value but not all of
// it, so more output may complete it.
func (m *Masker) couldStart(rest []byte) bool {
	for _, v := range m.values {
		if len(rest) < len(v) && bytes.HasPrefix(v, rest) {
			return true
		}
	}
	return false
}

// match returns the length of the longest value rest starts with, or 0.
func (m *Masker) match(rest []byte) int {
	for _, v := range m.values {
		if bytes.HasPrefix(rest, v) {
			return len(v)
		}
	}
	return 0
}

// ValidName reports whether name can be an environment variable:
// [A-Za-z_][A-Za-z0-9_]*.
func ValidName(name string) bool {
	if name == "" {
		return false
	}
	for i, c := range name {
		switch {
		case c == '_', c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}
