package config

import (
	"fmt"
	"path"
	"strings"
)

// Formats of a work report (decision 0024). FormatAny lets the agent pick
// per report; summaries themselves are only ever html or markdown.
const (
	FormatHTML     = "html"
	FormatMarkdown = "markdown"
	FormatAny      = "any"
)

// Report is how work reports are written: the report key of settings.json
// and of config.json. An empty field is not set.
type Report struct {
	// Language is a BCP 47 tag such as ko; empty leaves it to the agent.
	Language string
	Format   string
	// Style is a .md file in the repository that describes the project's
	// own look for report pages; empty leaves the look to the agent
	// (decision 0028).
	Style string
}

type fileReport struct {
	Language string `json:"language"`
	Format   string `json:"format"`
	Style    string `json:"style"`
}

func parseReport(f *fileReport) (Report, error) {
	if f == nil {
		return Report{}, nil
	}
	switch f.Format {
	case "", FormatHTML, FormatMarkdown, FormatAny:
	default:
		return Report{}, fmt.Errorf("report.format must be html, markdown or any, not %q", f.Format)
	}
	if f.Language != "" && !languageTag(f.Language) {
		return Report{}, fmt.Errorf("report.language must be a language tag such as ko or en, not %q", f.Language)
	}
	if f.Style != "" && !validStyle(f.Style) {
		return Report{}, fmt.Errorf("report.style must be a .md file in the repository, not %q", f.Style)
	}
	return Report{Language: f.Language, Format: f.Format, Style: f.Style}, nil
}

// validStyle reports whether s names a Markdown file inside the
// repository: relative, and not climbing out of it.
func validStyle(s string) bool {
	if !strings.HasSuffix(s, ".md") || path.IsAbs(s) || strings.Contains(s, "\\") {
		return false
	}
	clean := path.Clean(s)
	return clean != ".." && !strings.HasPrefix(clean, "../")
}

// languageTag reports whether s has the shape of a BCP 47 tag: a lowercase
// primary subtag of two or three letters (or x for a private tag), then
// subtags of letters and digits.
func languageTag(s string) bool {
	parts := strings.Split(s, "-")
	primary := parts[0]
	if primary != "x" && (len(primary) < 2 || len(primary) > 3 || strings.ToLower(primary) != primary) {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 8 {
			return false
		}
		for _, c := range p {
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
				return false
			}
		}
	}
	return true
}

// Over returns r with the keys it leaves unset taken from machine, then
// from the defaults: the repository's settings win over the machine's.
func (r Report) Over(machine Report) Report {
	if r.Language == "" {
		r.Language = machine.Language
	}
	if r.Format == "" {
		r.Format = machine.Format
	}
	if r.Style == "" {
		r.Style = machine.Style
	}
	if r.Format == "" {
		r.Format = FormatHTML
	}
	return r
}

// languageNames name the tags agents are most often asked for; any other
// tag is quoted as it is.
var languageNames = map[string]string{
	"de": "German", "en": "English", "es": "Spanish", "fr": "French",
	"it": "Italian", "ja": "Japanese", "ko": "Korean", "pt": "Portuguese",
	"ru": "Russian", "vi": "Vietnamese", "zh": "Chinese",
}

// Instruction is the sentence that tells an agent how to write the report.
func (r Report) Instruction() string {
	var file string
	switch r.Format {
	case FormatMarkdown:
		file = "one Markdown file"
	case FormatAny:
		file = "one HTML page that helps a person understand the work, or one Markdown file; a page " + r.pageClause()
	default:
		// A page made the way a Claude artifact is: decision 0028.
		file = "one HTML page that helps a person understand the work, " + r.pageClause()
	}
	return r.lead() + file + "."
}

func (r Report) lead() string {
	if r.Language == "" {
		return "Write the report as "
	}
	primary, _, _ := strings.Cut(r.Language, "-")
	if name, ok := languageNames[primary]; ok {
		return fmt.Sprintf("Write the report in %s (%s), as ", name, r.Language)
	}
	return fmt.Sprintf("Write the report in the language tagged %s, as ", r.Language)
}

// pageClause says how an HTML page is made: the guide, and the project's
// style file when one is set. No style is forced on a page.
func (r Report) pageClause() string {
	clause := "made as `redpact guide report` says"
	if r.Style == "" {
		return clause
	}
	return clause + ", in the style " + r.Style + " describes"
}

// Accepts reports whether a summary in format meets the setting; an unset
// format is the default, html.
func (r Report) Accepts(format string) bool {
	switch r.Format {
	case FormatAny:
		return format == FormatHTML || format == FormatMarkdown
	case "":
		return format == FormatHTML
	}
	return format == r.Format
}
