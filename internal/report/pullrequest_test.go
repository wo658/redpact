package report

import (
	"strings"
	"testing"
)

func TestPullRequestBody(t *testing.T) {
	tests := []struct {
		name    string
		summary *Summary
		want    []string
		absent  []string
	}{
		{
			name:    "markdown goes in as it is",
			summary: &Summary{Text: "## Done\n\nRetries **once**.", Format: FormatMarkdown, At: t1},
			want:    []string{"## Done\n\nRetries **once**.", "Report version 1. Delivered by Redpact"},
		},
		{
			name:    "html goes in as its text",
			summary: &Summary{Text: "<html><head><style>p{color:red}</style><script>x()</script></head><body><h1>Done</h1><p>Fish &amp; chips</p><ul><li>one</li><li>two</li></ul></body></html>", Format: FormatHTML, At: t1},
			want:    []string{"Done\n\nFish & chips\n\none\n\ntwo", "Report version 1"},
			absent:  []string{"<", "color:red", "x()"},
		},
		{
			name:    "no summary",
			summary: nil,
			want:    []string{"Report version 1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := reviewed()
			r.Summary = tt.summary
			got := PullRequestBody(r)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Fatalf("body = %q, want it to hold %q", got, w)
				}
			}
			for _, a := range tt.absent {
				if strings.Contains(got, a) {
					t.Fatalf("body = %q, want no %q", got, a)
				}
			}
		})
	}
}
