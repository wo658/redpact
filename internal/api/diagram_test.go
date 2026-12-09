package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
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

// The page is an agent's HTML: it is served so that no script in it runs
// and it cannot reach the API, whether framed or opened on its own.
func TestDiagramPageIsSandboxed(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, "GET", "/api/v1/projects/community/diagram:render?v=1", "", nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(body, diagramPage) || !strings.Contains(body, "::-webkit-scrollbar-thumb:hover") {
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

func TestDiagramRoutesNeedToken(t *testing.T) {
	s := newServer(t, nil)
	for _, path := range []string{"/api/v1/projects/community/diagram", "/api/v1/projects/community/diagram:render"} {
		resp := s.do(t, "GET", path, "", map[string]string{"Authorization": ""})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want 401", path, resp.StatusCode)
		}
	}
	if len(s.diagrams.calls) != 0 {
		t.Fatalf("service calls = %q, want none", s.diagrams.calls)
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
// worktree, checks the page, keeps it and writes next.
func TestSubmitDiagramAnswers(t *testing.T) {
	const drew = "one self-contained HTML file of at most 1024 KiB: inline SVG and CSS, no scripts and nothing loaded from elsewhere"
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
			want: `{"ok":true,"project":"community","updatedAt":"2026-12-04T09:00:00Z","bytes":8,"link":"http://HOST/api/v1/projects/community/diagram:render?v=1796374800000",
				"next":"The diagram replaced the project's previous one; people see it under Infra, Architecture. Draw it again and submit it when the project's repositories or services change."}`,
		},
		{
			name: "outside a worktree", body: `{"html":"x","file":"arch.html"}`,
			loadErr:    &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")},
			wantStatus: 422,
			want:       `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"},"next":"Run redpact inside one of the project's repositories."}`,
		},
		{
			name: "git missing", body: `{"html":"x","file":"arch.html"}`,
			loadErr:    &runner.Error{Code: runner.GitMissing, Err: errors.New("no git")},
			wantStatus: 503,
			want:       `{"ok":false,"error":{"code":"git_missing","message":"no git"},"next":"` + GitMissingNext + `"}`,
		},
		{
			name: "a worktree without settings still has a project", body: `{"html":"x","file":"arch.html"}`,
			loaded: root, loadErr: &runner.Error{Code: runner.NotSetup, Err: errors.New("no settings")},
			wantStatus: 200, wantCall: `submit /wt/a "x"`,
		},
		{
			name: "an empty page", body: `{"html":"","file":"arch.html"}`, loaded: root, submitErr: diagram.ErrEmpty,
			wantStatus: 400, wantCall: `submit /wt/a ""`,
			want: `{"ok":false,"error":{"code":"invalid_request","message":"the page is empty"},"next":"The page is empty. Write the diagram as ` + drew + `."}`,
		},
		{
			name: "a page over the limit", body: `{"html":"` + strings.Repeat("a", diagram.MaxBytes+1) + `","file":"huge.html"}`, loaded: root,
			wantStatus: 413,
			want: fmt.Sprintf(`{"ok":false,"error":{"code":"too_large","message":"huge.html has %d bytes, more than %d"},"next":"Make the page smaller: %s. Draw with SVG shapes rather than embedded images."}`,
				diagram.MaxBytes+1, diagram.MaxBytes, drew),
		},
		{
			name: "a broken store", body: `{"html":"x","file":"arch.html"}`, loaded: root, submitErr: errors.New("disk on fire"),
			wantStatus: 500, wantCall: `submit /wt/a "x"`,
			want: `{"ok":false,"error":{"code":"internal","message":"disk on fire"}}`,
		},
		{name: "an unknown checkout", checkout: "bbbbbbbbbbbb", body: `{"html":"x"}`, wantStatus: 404, want: `{"error":{"code":"not_found","message":"unknown checkout"}}`},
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
		wantNext bool
	}{
		{"an old runtime", &Error{Code: "runtime_mismatch", Message: "old"}, "runtime_mismatch", true},
		{"a code the command does not know", &Error{Code: "shutting_down", Message: "x"}, "internal", false},
		{"no data folder", errors.New("no home"), "internal", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := DiagramRefusal(tt.err)
			if out.OK || out.Error == nil || out.Error.Code != tt.wantCode || out.Error.Message != tt.err.Error() || (out.Next != "") != tt.wantNext {
				t.Fatalf("DiagramRefusal = %+v", out)
			}
		})
	}
}

func TestDiagramUnreadable(t *testing.T) {
	out := DiagramUnreadable("open /x: no such file")
	want := `{"ok":false,"error":{"code":"page_unreadable","message":"open /x: no such file"},
		"next":"Write the diagram to a file, one self-contained HTML file of at most 1024 KiB: inline SVG and CSS, no scripts and nothing loaded from elsewhere, and pass its path."}`
	sameJSON(t, out, want)
}

func TestDiagramOutputFollowsItsSchema(t *testing.T) {
	s, _ := schemaAndOutput(t, "project-output.schema.json", nil)
	codes := s["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	for _, code := range DiagramCodes {
		if !slices.Contains(codes, any(code)) {
			t.Errorf("project diagram: error code %q is not in the schema", code)
		}
	}
	if !strings.Contains(s["description"].(string), "diagram") {
		t.Errorf("the schema's description does not name `redpact project diagram`")
	}
	_, out := diagramKept(diagram.Diagram{ProjectID: "p", UpdatedAt: diagramAt, Bytes: 1}, "http://h/x")
	_, got := schemaAndOutput(t, "project-output.schema.json", out)
	declared(t, "project diagram", s, got)
}
