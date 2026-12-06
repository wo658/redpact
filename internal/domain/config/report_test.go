package config

import (
	"strings"
	"testing"
)

func TestParseReport(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    Report
		wantErr string
	}{
		{name: "missing", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}}`},
		{name: "language and format", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"language": "ko", "format": "html"}}`, want: Report{Language: "ko", Format: FormatHTML}},
		{name: "region tag", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"language": "pt-BR"}}`, want: Report{Language: "pt-BR"}},
		{name: "any", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"format": "any"}}`, want: Report{Format: FormatAny}},
		{name: "markdown", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"format": "markdown"}}`, want: Report{Format: FormatMarkdown}},
		{name: "unknown format", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"format": "pdf"}}`, wantErr: `report.format must be html, markdown or any`},
		{name: "not a tag", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"language": "Korean"}}`, wantErr: `report.language must be a language tag such as ko or en`},
		{name: "style from a file", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"style": ".redpact/report-style.md"}}`, want: Report{Style: ".redpact/report-style.md"}},
		{name: "not a Markdown file", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"style": "explainer"}}`, wantErr: `report.style must be a .md file in the repository`},
		{name: "style file outside the repository", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"style": "../style.md"}}`, wantErr: `report.style must be a .md file in the repository`},
		{name: "absolute style file", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"style": "/etc/style.md"}}`, wantErr: `report.style must be`},
		{name: "unknown key", data: `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}, "report": {"tone": "warm"}}`, wantErr: `unknown field "tone"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := Parse([]byte(tt.data))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Parse error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if got.Report != tt.want {
				t.Errorf("Report = %+v, want %+v", got.Report, tt.want)
			}
		})
	}
}

func TestParseLocalReport(t *testing.T) {
	got, err := ParseLocal([]byte(`{"report": {"language": "ko", "format": "markdown"}}`))
	if err != nil {
		t.Fatalf("ParseLocal: %v", err)
	}
	if want := (Report{Language: "ko", Format: FormatMarkdown}); got.Report != want {
		t.Errorf("Report = %+v, want %+v", got.Report, want)
	}
	if _, err := ParseLocal([]byte(`{"report": {"format": "docx"}}`)); err == nil || !strings.Contains(err.Error(), "report.format") {
		t.Errorf("ParseLocal error = %v, want a report.format error", err)
	}
}

func TestReportOver(t *testing.T) {
	tests := []struct {
		name          string
		repo, machine Report
		want          Report
	}{
		{name: "neither sets anything", want: Report{Format: FormatHTML}},
		{name: "machine only", machine: Report{Language: "ko", Format: FormatMarkdown}, want: Report{Language: "ko", Format: FormatMarkdown}},
		{name: "repository wins per key", repo: Report{Format: FormatAny}, machine: Report{Language: "ko", Format: FormatMarkdown}, want: Report{Language: "ko", Format: FormatAny}},
		{name: "repository language wins", repo: Report{Language: "en"}, machine: Report{Language: "ko"}, want: Report{Language: "en", Format: FormatHTML}},
		{name: "machine style", machine: Report{Style: "story"}, want: Report{Format: FormatHTML, Style: "story"}},
		{name: "repository style wins", repo: Report{Style: "docs/report.md"}, machine: Report{Style: "story"}, want: Report{Format: FormatHTML, Style: "docs/report.md"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.repo.Over(tt.machine); got != tt.want {
				t.Errorf("Over = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReportInstruction(t *testing.T) {
	tests := []struct {
		name string
		r    Report
		want string
	}{
		{name: "html in Korean", r: Report{Language: "ko", Format: FormatHTML}, want: "Write the report in Korean (ko), as one HTML page that helps a person understand the work, made as `redpact guide report` says."},
		{name: "markdown, no language", r: Report{Format: FormatMarkdown}, want: "Write the report as one Markdown file."},
		{name: "markdown ignores the style", r: Report{Format: FormatMarkdown, Style: "story"}, want: "Write the report as one Markdown file."},
		{name: "any", r: Report{Language: "ja", Format: FormatAny}, want: "Write the report in Japanese (ja), as one HTML page that helps a person understand the work, or one Markdown file; a page made as `redpact guide report` says."},
		{name: "tag without a known name", r: Report{Language: "x-klingon", Format: FormatHTML}, want: "Write the report in the language tagged x-klingon, as one HTML page that helps a person understand the work, made as `redpact guide report` says."},
		{name: "unset format reads as html", r: Report{}, want: "Write the report as one HTML page that helps a person understand the work, made as `redpact guide report` says."},
		{name: "style file", r: Report{Format: FormatHTML, Style: ".redpact/report-style.md"}, want: "Write the report as one HTML page that helps a person understand the work, made as `redpact guide report` says, in the style .redpact/report-style.md describes."},
		{name: "any with a style file", r: Report{Format: FormatAny, Style: "docs/report.md"}, want: "Write the report as one HTML page that helps a person understand the work, or one Markdown file; a page made as `redpact guide report` says, in the style docs/report.md describes."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.Instruction(); got != tt.want {
				t.Errorf("Instruction = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReportAccepts(t *testing.T) {
	tests := []struct {
		setting, summary string
		want             bool
	}{
		{FormatHTML, FormatHTML, true},
		{FormatHTML, FormatMarkdown, false},
		{"", FormatMarkdown, false},
		{FormatMarkdown, FormatMarkdown, true},
		{FormatMarkdown, FormatHTML, false},
		{FormatAny, FormatHTML, true},
		{FormatAny, FormatMarkdown, true},
	}
	for _, tt := range tests {
		if got := (Report{Format: tt.setting}).Accepts(tt.summary); got != tt.want {
			t.Errorf("Report{%q}.Accepts(%q) = %v, want %v", tt.setting, tt.summary, got, tt.want)
		}
	}
}
