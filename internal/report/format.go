package report

import (
	"errors"
	"path/filepath"
	"strings"
)

// Format is how a summary is written. FormatText is how summaries stored
// before formats were kept read.
type Format string

const (
	FormatHTML     Format = "html"
	FormatMarkdown Format = "markdown"
	FormatText     Format = "text"
)

// ErrFormat: a summary is neither html nor markdown.
var ErrFormat = errors.New("the summary format must be html or markdown")

// FormatOf tells a summary's format from the name of the file it came from,
// "" for text passed inline, and else from the text itself.
func FormatOf(file, text string) Format {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".html", ".htm":
		return FormatHTML
	case ".md", ".markdown", ".txt":
		return FormatMarkdown
	}
	if strings.HasPrefix(strings.TrimSpace(text), "<") {
		return FormatHTML
	}
	return FormatMarkdown
}
