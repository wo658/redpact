package runner

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

type xmlSuite struct {
	Name   string     `xml:"name,attr"`
	Suites []xmlSuite `xml:"testsuite"`
	Cases  []xmlCase  `xml:"testcase"`
}

type xmlCase struct {
	Name      string      `xml:"name,attr"`
	Classname string      `xml:"classname,attr"`
	Time      string      `xml:"time,attr"`
	Failures  []xmlFailed `xml:"failure"`
	Errors    []xmlFailed `xml:"error"`
	Skipped   *struct{}   `xml:"skipped"`
	SystemOut string      `xml:"system-out"`
	SystemErr string      `xml:"system-err"`
}

type xmlFailed struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

// JUnit parses one JUnit XML document, with <testsuites> or <testsuite> at
// its root. A case with a failure or an error failed.
func JUnit(r io.Reader) ([]evidence.Case, error) {
	dec := xml.NewDecoder(r)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("not JUnit XML: the document is empty")
		}
		if err != nil {
			return nil, fmt.Errorf("invalid XML: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if start.Name.Local != "testsuites" && start.Name.Local != "testsuite" {
			return nil, fmt.Errorf("not JUnit XML: the root element is <%s>", start.Name.Local)
		}
		var root xmlSuite
		if err := dec.DecodeElement(&root, &start); err != nil {
			return nil, fmt.Errorf("invalid XML: %w", err)
		}
		return cases(root, ""), nil
	}
}

func cases(s xmlSuite, parent string) []evidence.Case {
	name := s.Name
	if name == "" {
		name = parent
	}
	var out []evidence.Case
	for _, c := range s.Cases {
		out = append(out, caseOf(c, name))
	}
	for _, child := range s.Suites {
		out = append(out, cases(child, name)...)
	}
	return out
}

func caseOf(c xmlCase, suite string) evidence.Case {
	out := evidence.Case{Suite: c.Classname, Name: c.Name, Status: evidence.CaseStatusPassed}
	if out.Suite == "" {
		out.Suite = suite
	}
	// Some tools write thousands separators.
	if sec, err := strconv.ParseFloat(strings.ReplaceAll(c.Time, ",", ""), 64); err == nil {
		out.DurationMs = millis(sec)
	}
	failed := append(append([]xmlFailed{}, c.Failures...), c.Errors...)
	switch {
	case len(failed) > 0:
		out.Status = evidence.CaseStatusFailed
	case c.Skipped != nil:
		out.Status = evidence.CaseStatusSkipped
		return out
	default:
		return out
	}
	var parts []string
	for _, f := range failed {
		text := strings.TrimSpace(f.Text)
		if out.Message == "" {
			out.Message = strings.TrimSpace(f.Message)
		}
		if out.Message == "" {
			out.Message = firstLine(text)
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	for _, s := range []string{c.SystemOut, c.SystemErr} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	out.Output = strings.Join(parts, "\n")
	return out
}
