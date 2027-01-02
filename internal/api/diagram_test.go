package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/runner"
)

// fakeDiagrams keeps one page for the project "community".
type fakeDiagrams struct {
	calls []string
	err   error
}

var diagramAt = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

const diagramPage = "<!doctype html><svg></svg>"

func (f *fakeDiagrams) Submit(_ context.Context, dir string, page []byte) (diagram.Diagram, error) {
	f.calls = append(f.calls, fmt.Sprintf("submit %s %q", dir, page))
	if f.err != nil {
		return diagram.Diagram{}, f.err
	}
	return diagram.Diagram{ProjectID: "community", UpdatedAt: diagramAt, Bytes: len(page)}, nil
}

func (f *fakeDiagrams) Get(project string) (diagram.Diagram, error) {
	f.calls = append(f.calls, "get "+project)
	if f.err != nil {
		return diagram.Diagram{}, f.err
	}
	if project != "community" {
		return diagram.Diagram{}, diagram.ErrNotFound
	}
	return diagram.Diagram{ProjectID: project, UpdatedAt: diagramAt, Bytes: len(diagramPage)}, nil
}

func (f *fakeDiagrams) Page(project string) ([]byte, error) {
	f.calls = append(f.calls, "page "+project)
	if f.err != nil {
		return nil, f.err
	}
	if project != "community" {
		return nil, diagram.ErrNotFound
	}
	return []byte(diagramPage), nil
}

func TestDiagramRoutes(t *testing.T) {
	const pageURL = "/api/v1/projects/community/diagram:render?v=1796374800000"
	meta := map[string]any{"projectId": "community", "updatedAt": "2026-12-04T09:00:00Z", "bytes": float64(len(diagramPage)), "url": pageURL}
	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		err      error
		want     int
		wantCode string
		wantCall string
		wantBody map[string]any
	}{
		{name: "read", method: "GET", path: "/api/v1/projects/community/diagram", want: 200, wantCall: "get community", wantBody: meta},
		{name: "read a project without one", method: "GET", path: "/api/v1/projects/other/diagram", want: 404, wantCode: "not_found", wantCall: "get other"},
		{name: "read from a broken store", method: "GET", path: "/api/v1/projects/community/diagram", err: errors.New("disk on fire"), want: 500, wantCode: "internal", wantCall: "get community"},
		{name: "the page of a project without one", method: "GET", path: "/api/v1/projects/other/diagram:render", want: 404, wantCode: "not_found", wantCall: "page other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.diagrams.err = tt.err
			resp := s.do(t, tt.method, tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(s.diagrams.calls, wantCalls) {
				t.Fatalf("service calls = %q, want %q", s.diagrams.calls, wantCalls)
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatalf("body is not JSON: %s", body)
			}
			if tt.wantCode != "" {
				e, _ := got["error"].(map[string]any)
				if e["code"] != tt.wantCode || e["message"] == "" {
					t.Fatalf("error body = %s, want code %s with a message", body, tt.wantCode)
				}
				return
			}
			if !reflect.DeepEqual(got, tt.wantBody) {
				t.Fatalf("body = %v\nwant %v", got, tt.wantBody)
			}
		})
	}
}

// The page gets Redpact's colours before its own styles, so what it sets
// itself wins, in the theme asked for or else the browser's.
func TestDiagramPageFollowsTheTheme(t *testing.T) {
	tests := []struct{ query, want string }{
		{"&theme=dark", `<html data-theme="dark">`},
		{"&theme=light", `<html data-theme="light">`},
		{"", `<html>`},
		{"&theme=%22%3E%3Cb%3E", `<html>`},
	}
	for _, tt := range tests {
		s := newServer(t, nil)
		resp := s.do(t, "GET", "/api/v1/projects/community/diagram:render?v=1"+tt.query, "", nil)
		body := readBody(t, resp)
		if want := "<!doctype html>" + tt.want + "<style>"; !strings.HasPrefix(body, want) {
			t.Errorf("%q: page starts %.60q, want %q", tt.query, body, want)
		}
		if at := strings.Index(body, "--rp-bg"); at < 0 || at > strings.Index(body, diagramPage) {
			t.Errorf("%q: the theme does not come before the page", tt.query)
		}
	}
}

// The page is an agent's HTML: it is served so that no script in it runs
// and it cannot reach the API, whether framed or opened on its own.
func TestDiagramPageIsSandboxed(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, "GET", "/api/v1/projects/community/diagram:render?v=1", "", nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, diagramPage) || !strings.Contains(body, "::-webkit-scrollbar-thumb:hover") {
		t.Fatalf("status %d, body %q", resp.StatusCode, body)
	}
	h := resp.Header
	if got := h.Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	csp := h.Get("Content-Security-Policy")
	for _, want := range []string{"sandbox", "default-src 'none'", "frame-ancestors 'self'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("Content-Security-Policy %q lacks %q", csp, want)
		}
	}
	// A sandbox that allowed scripts or the page's own origin would let the
	// page call the API with the person's cookie.
	for _, never := range []string{"allow-scripts", "allow-same-origin", "script-src"} {
		if strings.Contains(csp, never) {
			t.Errorf("Content-Security-Policy %q has %q", csp, never)
		}
	}
	for key, want := range map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"Referrer-Policy":              "no-referrer",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Cache-Control":                "no-cache",
	} {
		if got := h.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

// A page larger than the JSON limit of other routes still arrives, so the
// size check, not the decoder, says it is too large.
func TestSubmitDiagramTakesAFullPage(t *testing.T) {
	s := newServer(t, nil)
	page := strings.Repeat("<", diagram.MaxBytes)
	// Escaped as an encoder escapes HTML: six bytes for each '<'.
	body, err := json.Marshal(map[string]string{"html": page})
	if err != nil {
		t.Fatal(err)
	}
	resp := s.do(t, "POST", "/api/v1/agent/checkouts/aaaaaaaaaaaa:uploadDiagram", string(body), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d: %s", resp.StatusCode, readBody(t, resp))
	}
}

// The runtime answers what `redpact project diagram` prints: it finds the
// worktree, checks the page, keeps it and answers.
func TestSubmitDiagramAnswers(t *testing.T) {
	root := runner.Loaded{Root: "/wt/a"}
	tests := []struct {
		name       string
		checkout   string
		body       string
		loaded     runner.Loaded
		loadErr    error
		submitErr  error
		wantStatus int
		wantCall   string
		want       string
	}{
		{
			name: "a page kept", body: `{"html":"<p>x</p>","file":"arch.html"}`, loaded: root,
			wantStatus: 200, wantCall: `submit /wt/a "<p>x</p>"`,
			want: `{"ok":true,"project":"community","updatedAt":"2026-12-04T09:00:00Z","bytes":8,"link":"http://HOST/api/v1/projects/community/diagram:render?v=1796374800000"}`,
		},
		{
			name: "a worktree that is gone", body: `{"html":"x","file":"arch.html"}`,
			submitErr:  fmt.Errorf("%w: %w", diagram.ErrNoWorktree, errors.New("not a git repository")),
			wantStatus: 422, wantCall: `submit /wt/a "x"`,
			want: `{"ok":false,"error":{"code":"no_worktree","message":"not inside a git worktree: not a git repository"}}`,
		},
		{
			name: "git missing", body: `{"html":"x","file":"arch.html"}`,
			submitErr:  fmt.Errorf("%w: %w", diagram.ErrNoWorktree, &Error{Code: string(runner.GitMissing), Message: "no git"}),
			wantStatus: 503, wantCall: `submit /wt/a "x"`,
			want: `{"ok":false,"error":{"code":"git_missing","message":"no git"}}`,
		},
		{
			// The settings are not read: a worktree without them has a project.
			name: "a worktree without settings still has a project", body: `{"html":"x","file":"arch.html"}`,
			loadErr:    &runner.Error{Code: runner.NotSetup, Err: errors.New("no settings")},
			wantStatus: 200, wantCall: `submit /wt/a "x"`,
		},
		{
			name: "an empty page", body: `{"html":"","file":"arch.html"}`, loaded: root, submitErr: diagram.ErrEmpty,
			wantStatus: 400, wantCall: `submit /wt/a ""`,
			want: `{"ok":false,"error":{"code":"invalid_request","message":"the page is empty"}}`,
		},
		{
			name: "a page over the limit", body: `{"html":"` + strings.Repeat("a", diagram.MaxBytes+1) + `","file":"huge.html"}`, loaded: root,
			wantStatus: 413,
			want: fmt.Sprintf(`{"ok":false,"error":{"code":"too_large","message":"huge.html has %d bytes, more than %d"}}`,
				diagram.MaxBytes+1, diagram.MaxBytes),
		},
		{
			name: "a broken store", body: `{"html":"x","file":"arch.html"}`, loaded: root, submitErr: errors.New("disk on fire"),
			wantStatus: 500, wantCall: `submit /wt/a "x"`,
			want: `{"ok":false,"error":{"code":"internal","message":"disk on fire"}}`,
		},
		{name: "no JSON", body: `nope`, wantStatus: 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.worktrees.loaded, s.worktrees.err = tt.loaded, tt.loadErr
			s.diagrams.err = tt.submitErr
			checkout := tt.checkout
			if checkout == "" {
				checkout = "aaaaaaaaaaaa"
			}
			resp := s.do(t, http.MethodPost, "/api/v1/agent/checkouts/"+checkout+":uploadDiagram", tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.wantStatus, body)
			}
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(s.diagrams.calls, wantCalls) {
				t.Fatalf("service calls = %q, want %q", s.diagrams.calls, wantCalls)
			}
			var got any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatalf("body is not JSON: %s", body)
			}
			if tt.want == "" {
				return
			}
			sameJSON(t, got, strings.ReplaceAll(tt.want, "HOST", strings.TrimPrefix(s.URL, "http://")))
		})
	}
}

func TestDiagramRefusal(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode string
	}{
		{"an old runtime", &Error{Code: "runtime_mismatch", Message: "old"}, "runtime_mismatch"},
		{"a code the command does not know", &Error{Code: "shutting_down", Message: "x"}, "internal"},
		{"no data folder", errors.New("no home"), "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := DiagramRefusal(tt.err)
			if out.OK || out.Error == nil || out.Error.Code != tt.wantCode || out.Error.Message != tt.err.Error() {
				t.Fatalf("DiagramRefusal = %+v", out)
			}
		})
	}
}
