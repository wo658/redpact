package api

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/diagram"
)

func TestClientDiagram(t *testing.T) {
	asked := []string{"POST /api/v1/checkouts", "POST /api/v1/agent/checkouts/abc:uploadDiagram"}
	tests := []struct {
		name      string
		req       DiagramRequest
		wantPaths []string
		wantSent  map[string]any
		wantCode  string
		wantNext  string
	}{
		{
			name: "a page goes to the checkout holding the folder", req: DiagramRequest{Dir: "/wt", HTML: "<p>x</p>", File: "arch.html"},
			wantPaths: asked, wantSent: map[string]any{"html": "<p>x</p>", "file": "arch.html"}, wantCode: "too_large", wantNext: "n",
		},
		{
			name: "a page the runtime would refuse is not sent", req: DiagramRequest{Dir: "/wt", HTML: strings.Repeat("a", diagram.MaxBytes+1), File: "huge.html"},
			wantCode: "too_large", wantNext: "smaller",
		},
		{
			name: "a folder outside a repository", req: DiagramRequest{Dir: "/tmp", HTML: "x"},
			wantPaths: []string{"POST /api/v1/checkouts"}, wantCode: "no_worktree", wantNext: "one of the project's repositories",
		},
		{
			name: "a git that cannot run", req: DiagramRequest{Dir: "/nogit", HTML: "x"},
			wantPaths: []string{"POST /api/v1/checkouts"}, wantCode: "git_missing", wantNext: GitMissingNext,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &setupRuntime{status: 413, body: `{"ok":false,"error":{"code":"too_large","message":"x"},"next":"n"}`}
			out, err := rt.start(t).Diagram(context.Background(), tt.req)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(rt.paths, tt.wantPaths) {
				t.Errorf("paths %q, want %q", rt.paths, tt.wantPaths)
			}
			if tt.wantSent != nil && !maps.Equal(rt.sent, tt.wantSent) {
				t.Errorf("sent %v, want %v", rt.sent, tt.wantSent)
			}
			if out.Error == nil || out.Error.Code != tt.wantCode || !strings.Contains(out.Next, tt.wantNext) {
				t.Fatalf("answer %+v", out)
			}
		})
	}
}
