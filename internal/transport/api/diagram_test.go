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

	"github.com/wo658/redpact/internal/app/architecture"
	"github.com/wo658/redpact/internal/domain/diagram"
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
		return diagram.Diagram{}, architecture.ErrNotFound
	}
	return diagram.Diagram{ProjectID: project, UpdatedAt: diagramAt, Bytes: len(diagramPage)}, nil
}

func (f *fakeDiagrams) Page(project string) ([]byte, error) {
	f.calls = append(f.calls, "page "+project)
	if f.err != nil {
		return nil, f.err
	}
	if project != "community" {
		return nil, architecture.ErrNotFound
	}
	return []byte(diagramPage), nil
}

func TestDiagramRoutes(t *testing.T) {
	const pageURL = "/api/projects/community/diagram/page?v=1796374800000"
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
		{name: "read", method: "GET", path: "/api/projects/community/diagram", want: 200, wantCall: "get community", wantBody: meta},
		{name: "read a project without one", method: "GET", path: "/api/projects/other/diagram", want: 404, wantCode: "not_found", wantCall: "get other"},
		{name: "read from a broken store", method: "GET", path: "/api/projects/community/diagram", err: errors.New("disk on fire"), want: 500, wantCode: "internal", wantCall: "get community"},
		{name: "submit", method: "POST", path: "/api/diagrams", body: `{"dir": "/wt/a", "html": "<p>x</p>"}`, want: 200, wantCall: `submit /wt/a "<p>x</p>"`,
			wantBody: map[string]any{"projectId": "community", "updatedAt": "2026-12-04T09:00:00Z", "bytes": float64(8), "url": pageURL}},
		{name: "submit with a relative dir", method: "POST", path: "/api/diagrams", body: `{"dir": "wt", "html": "x"}`, want: 400, wantCode: "invalid_request"},
		{name: "submit without JSON", method: "POST", path: "/api/diagrams", body: `nope`, want: 400, wantCode: "invalid_request"},
		{name: "submit an empty page", method: "POST", path: "/api/diagrams", body: `{"dir": "/wt/a", "html": ""}`, err: diagram.ErrEmpty, want: 400, wantCode: "invalid_request", wantCall: `submit /wt/a ""`},
		{name: "submit a page over the limit", method: "POST", path: "/api/diagrams", body: `{"dir": "/wt/a", "html": "x"}`, err: diagram.ErrTooLarge, want: 413, wantCode: "too_large", wantCall: `submit /wt/a "x"`},
		{name: "submit outside a worktree", method: "POST", path: "/api/diagrams", body: `{"dir": "/tmp", "html": "x"}`, err: fmt.Errorf("%w: /tmp", architecture.ErrNoWorktree), want: 422, wantCode: "no_worktree", wantCall: `submit /tmp "x"`},
		{name: "the page of a project without one", method: "GET", path: "/api/projects/other/diagram/page", want: 404, wantCode: "not_found", wantCall: "page other"},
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
	resp := s.do(t, "GET", "/api/projects/community/diagram/page?v=1", "", nil)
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
	for _, path := range []string{"/api/projects/community/diagram", "/api/projects/community/diagram/page"} {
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
// service, not the decoder, says it is too large.
func TestSubmitDiagramTakesAFullPage(t *testing.T) {
	s := newServer(t, nil)
	page := strings.Repeat("<", diagram.MaxBytes)
	// Escaped as an encoder escapes HTML: six bytes for each '<'.
	body, err := json.Marshal(map[string]string{"dir": "/wt/a", "html": page})
	if err != nil {
		t.Fatal(err)
	}
	resp := s.do(t, "POST", "/api/diagrams", string(body), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d: %s", resp.StatusCode, readBody(t, resp))
	}
}
