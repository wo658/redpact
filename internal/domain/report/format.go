package report

import (
	"errors"
	"path/filepath"
	"strings"
)

// Formats of a summary (decision 0024). Text is how summaries stored
// before formats were kept read.
const (
	HTML     = "html"
	Markdown = "markdown"
	Text     = "text"
)

// ErrFormat: a summary is neither html nor markdown.
var ErrFormat = errors.New("the summary format must be html or markdown")

// FormatOf tells a summary's format from the name of the file it came from,
// "" for text passed inline, and else from the text itself.
func FormatOf(file, text string) string {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".html", ".htm":
		return HTML
	case ".md", ".markdown", ".txt":
		return Markdown
	}
	if strings.HasPrefix(strings.TrimSpace(text), "<") {
		return HTML
	}
	return Markdown
}
