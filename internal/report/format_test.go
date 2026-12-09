package report

import (
	"errors"
	"testing"
)

func TestSubmitKeepsTheFormat(t *testing.T) {
	r, err := Submit(Report{}, "<h1>Done</h1>", FormatHTML, codeA, "", t1)
	if err != nil {
		t.Fatal(err)
	}
	if r.Summary.Format != FormatHTML {
		t.Fatalf("format = %q, want html", r.Summary.Format)
	}
	if v := NewView("c", r, codeA, Facts{}); v.Summary.Format != FormatHTML {
		t.Fatalf("view format = %q, want html", v.Summary.Format)
	}
	for _, format := range []Format{"", "pdf", "any"} {
		if _, err := Submit(Report{}, "x", format, codeA, "", t1); !errors.Is(err, ErrFormat) {
			t.Errorf("Submit(format %q) error = %v, want ErrFormat", format, err)
		}
	}
}

func TestViewOfAnOlderSummaryIsText(t *testing.T) {
	r := Report{Version: 1, Summary: &Summary{Text: "done", At: t1, Source: codeA}}
	if v := NewView("c", r, codeA, Facts{}); v.Summary.Format != FormatText {
		t.Fatalf("format = %q, want text", v.Summary.Format)
	}
}

func TestFormatOf(t *testing.T) {
	tests := []struct {
		name, file, text string
		want             Format
	}{
		{name: "html file", file: "report.html", text: "# not read", want: FormatHTML},
		{name: "htm file", file: "/tmp/R.HTM", text: "", want: FormatHTML},
		{name: "markdown file", file: "report.md", text: "<div>x</div>", want: FormatMarkdown},
		{name: "markdown long name", file: "notes.markdown", want: FormatMarkdown},
		{name: "text file", file: "summary.txt", text: "<p>", want: FormatMarkdown},
		{name: "other file, html text", file: "report", text: "\n  <!doctype html><p>x", want: FormatHTML},
		{name: "inline html", text: "<section>done</section>", want: FormatHTML},
		{name: "inline markdown", text: "## Done\n\n- a", want: FormatMarkdown},
		{name: "inline plain", text: "fixed it", want: FormatMarkdown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatOf(tt.file, tt.text); got != tt.want {
				t.Errorf("FormatOf(%q, %q) = %q, want %q", tt.file, tt.text, got, tt.want)
			}
		})
	}
}
