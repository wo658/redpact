package report

import (
	"fmt"
	"html"
	"strings"
)

// PullRequestBody is the description of the pull request that delivers r:
// the summary, then which version a person asked for. An
// HTML summary goes in as its text, since GitHub shows Markdown.
func PullRequestBody(r Report) string {
	var b strings.Builder
	if r.Summary != nil {
		text, format := r.Summary.Text, r.Summary.Format
		if format == "" {
			// Stored before formats were kept.
			format = FormatOf("", text)
		}
		if format == FormatHTML {
			text = htmlText(text)
		}
		b.WriteString(strings.TrimSpace(text))
		b.WriteString("\n\n---\n\n")
	}
	for _, one := range resolutions(r) {
		fmt.Fprintf(&b, "Redpact's merge agent wrote code to merge %s in %s", one.Into, shortSHA(one.Commit))
		if len(one.Conflicts) > 0 {
			fmt.Fprintf(&b, ", resolving conflicts in: %s", strings.Join(one.Conflicts, ", "))
		}
		b.WriteString(".\n\n")
	}
	if r.Version == 0 {
		b.WriteString("Delivered by Redpact at a person's request, without a work report.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "Report version %d. Delivered by Redpact at a person's request.\n", r.Version)
	return b.String()
}

// htmlText is the text of an HTML page: tags dropped, scripts and styles
// with their content, each block on its own paragraph.
func htmlText(page string) string {
	var out strings.Builder
	rest := page
	for rest != "" {
		start := strings.IndexByte(rest, '<')
		if start < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:start])
		end := strings.IndexByte(rest[start:], '>')
		if end < 0 {
			break
		}
		tag := strings.ToLower(strings.Trim(rest[start+1:start+end], "/ "))
		name, _, _ := strings.Cut(tag, " ")
		rest = rest[start+end+1:]
		switch name {
		case "script", "style", "head":
			// Their content is not text: skip to the closing tag.
			if close := strings.Index(strings.ToLower(rest), "</"+name); close >= 0 {
				rest = rest[close:]
				if gt := strings.IndexByte(rest, '>'); gt >= 0 {
					rest = rest[gt+1:]
				}
			}
		case "p", "div", "br", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "table", "section", "article", "pre", "blockquote":
			out.WriteString("\n\n")
		}
	}
	var paragraphs []string
	for _, p := range strings.Split(html.UnescapeString(out.String()), "\n") {
		if p = strings.Join(strings.Fields(p), " "); p != "" {
			paragraphs = append(paragraphs, p)
		}
	}
	return strings.Join(paragraphs, "\n\n")
}
