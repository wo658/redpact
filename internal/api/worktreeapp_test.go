package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/checkout"
)

type fakeWorktreeApps struct {
	calls []string
	err   error
}

func (f *fakeWorktreeApps) answer(call, root string, state checkout.BaseAppState) (checkout.WorktreeApp, error) {
	f.calls = append(f.calls, call+" "+root)
	return checkout.WorktreeApp{Declared: true, State: state}, f.err
}

func (f *fakeWorktreeApps) Get(_ context.Context, root string) (checkout.WorktreeApp, error) {
	return f.answer("get", root, checkout.BaseAppStateStopped)
}

func (f *fakeWorktreeApps) Start(_ context.Context, root string) (checkout.WorktreeApp, error) {
	return f.answer("start", root, checkout.BaseAppStateStarting)
}

func (f *fakeWorktreeApps) Stop(_ context.Context, root string) (checkout.WorktreeApp, error) {
	return f.answer("stop", root, checkout.BaseAppStateStopped)
}

// The test server knows checkout aaaaaaaaaaaa at /wt/a.
func TestWorktreeAppRoutes(t *testing.T) {
	const at = "/api/v1/checkouts/aaaaaaaaaaaa/app"
	tests := []struct {
		name, method, path string
		err                error
		wantStatus         int
		wantCalls          []string
		want               string
	}{
		{name: "reads", method: http.MethodGet, path: at, wantStatus: http.StatusOK,
			wantCalls: []string{"get /wt/a"}, want: `{"ok":true,"app":{"declared":true,"state":"stopped"}}`},
		{name: "starts", method: http.MethodPost, path: at + ":start", wantStatus: http.StatusOK,
			wantCalls: []string{"start /wt/a"}, want: `{"ok":true,"app":{"declared":true,"state":"starting"}}`},
		{name: "stops", method: http.MethodPost, path: at + ":stop", wantStatus: http.StatusOK,
			wantCalls: []string{"stop /wt/a"}, want: `{"ok":true,"app":{"declared":true,"state":"stopped"}}`},
		{name: "an unknown checkout", method: http.MethodPost, path: "/api/v1/checkouts/bbbbbbbbbbbc/app:start", wantStatus: http.StatusNotFound,
			want: `{"error":{"code":"not_found","message":"unknown checkout"}}`},
		{name: "docker is not running", method: http.MethodGet, path: at, err: errors.New("why"), wantStatus: http.StatusInternalServerError,
			wantCalls: []string{"get /wt/a"}, want: `{"ok":false,"error":{"code":"internal","message":"why"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.worktreeApps.err = tt.err
			resp := s.do(t, tt.method, tt.path, "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.wantStatus, body)
			}
			sameJSON(t, json.RawMessage(body), tt.want)
			if !slices.Equal(s.worktreeApps.calls, tt.wantCalls) {
				t.Errorf("calls = %v, want %v", s.worktreeApps.calls, tt.wantCalls)
			}
		})
	}
}
