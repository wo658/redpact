package api

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/app/registry"
	"github.com/wo658/redpact/internal/domain/evidence"
)

type fakeAdder struct {
	dirs    []string
	removed []string
}

func (f *fakeAdder) Remove(id string) error {
	switch id {
	case "bbbbbbbbbbbb":
		f.removed = append(f.removed, id)
		return nil
	case "aaaaaaaaaaaa":
		return registry.ErrHasRuns
	}
	return registry.ErrNotAdded
}

func (f *fakeAdder) Add(_ context.Context, dir string) (evidence.Checkout, error) {
	if dir != "/wt/b" && dir != "/home/me/wt/b" {
		return evidence.Checkout{}, fmt.Errorf("%w: %s", registry.ErrNotRepository, dir)
	}
	f.dirs = append(f.dirs, dir)
	return evidence.Checkout{ID: "bbbbbbbbbbbb", Path: dir}, nil
}

func TestAddCheckout(t *testing.T) {
	tests := []struct {
		name, body string
		want       int
		wantCode   string
		wantDir    string
	}{
		{name: "added", body: `{"dir": "/wt/b"}`, want: 201, wantDir: "/wt/b"},
		{name: "home", body: `{"dir": "~/wt/b"}`, want: 201, wantDir: "/home/me/wt/b"},
		{name: "spaces trimmed", body: `{"dir": "  /wt/b  "}`, want: 201, wantDir: "/wt/b"},
		{name: "not a repository", body: `{"dir": "/tmp"}`, want: 400, wantCode: "not_repository"},
		{name: "no JSON", body: `/wt/b`, want: 400, wantCode: "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			resp := s.do(t, "POST", "/api/checkouts", tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			if tt.wantCode != "" && !strings.Contains(body, `"code":"`+tt.wantCode+`"`) {
				t.Fatalf("body = %s, want code %s", body, tt.wantCode)
			}
			if tt.wantDir != "" && (len(s.adder.dirs) != 1 || s.adder.dirs[0] != tt.wantDir) {
				t.Fatalf("added %v, want %s", s.adder.dirs, tt.wantDir)
			}
		})
	}
}

func TestSignInCheck(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, "GET", "/api/agents/sign-in/check", "", nil)
	body := readBody(t, resp)
	if resp.StatusCode != 200 || !strings.Contains(body, `"ready":false`) || !strings.Contains(body, `"cli":`) {
		t.Fatalf("check = %d %s, want a check that is not ready", resp.StatusCode, body)
	}
}

func TestRemoveCheckout(t *testing.T) {
	tests := []struct {
		id       string
		want     int
		wantCode string
	}{
		{id: "bbbbbbbbbbbb", want: 200},
		{id: "aaaaaaaaaaaa", want: 409, wantCode: "has_runs"},
		{id: "cccccccccccc", want: 404, wantCode: "not_added"},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			s := newServer(t, nil)
			resp := s.do(t, "DELETE", "/api/checkouts/"+tt.id, "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			if tt.wantCode != "" && !strings.Contains(body, `"code":"`+tt.wantCode+`"`) {
				t.Fatalf("body = %s, want code %s", body, tt.wantCode)
			}
			if tt.want == 200 && len(s.adder.removed) != 1 {
				t.Fatalf("removed %v, want %s", s.adder.removed, tt.id)
			}
		})
	}
}
