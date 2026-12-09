package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/wo658/redpact/internal/setup"
)

type fakeUpdates struct {
	view    setup.View
	err     error
	applied int
	checked int
}

func (f *fakeUpdates) View() setup.View { return f.view }

func (f *fakeUpdates) Apply(context.Context) (setup.View, error) {
	f.applied++
	if f.err != nil {
		return f.view, f.err
	}
	f.view.Updating = f.view.Available
	return f.view, nil
}

func (f *fakeUpdates) Check(context.Context) (setup.View, error) {
	f.checked++
	return f.view, f.err
}

func TestUpdateCheck(t *testing.T) {
	newer := setup.View{Current: "v0.1.0", Latest: "v0.1.1", Available: true}
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "asks now", wantStatus: http.StatusOK},
		{name: "a source build is not checked", err: setup.ErrFromSource, wantStatus: http.StatusConflict, wantCode: "from_source"},
		{name: "the check fails", err: errors.New("download: 503"), wantStatus: http.StatusBadGateway, wantCode: "update_check_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.updates.view, s.updates.err = newer, tt.err
			resp := s.do(t, "POST", "/api/v1/runtime/update:check", "", nil)
			defer resp.Body.Close()
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if s.updates.checked != 1 || s.updates.applied != 0 {
				t.Fatalf("checked %d, applied %d; want one check and no install", s.updates.checked, s.updates.applied)
			}
			if tt.wantCode != "" {
				var body struct {
					Error struct{ Code string } `json:"error"`
				}
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Error.Code != tt.wantCode {
					t.Fatalf("error %+v (%v), want code %q", body, err, tt.wantCode)
				}
				return
			}
			var got setup.View
			if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || got != newer {
				t.Fatalf("view %+v (%v), want %+v", got, err, newer)
			}
		})
	}
}

func TestUpdates(t *testing.T) {
	newer := setup.View{Current: "main-aaa1111", Latest: "main-bbb2222", Available: true}
	tests := []struct {
		name       string
		method     string
		path       string
		view       setup.View
		err        error
		wantStatus int
		wantCode   string
		wantView   setup.View
		wantApply  int
	}{
		{name: "shows the last check", method: "GET", path: "/api/v1/runtime/update", view: newer, wantStatus: http.StatusOK, wantView: newer},
		{name: "installs the newer build", method: "POST", path: "/api/v1/runtime:update", view: newer, wantStatus: http.StatusAccepted, wantView: setup.View{Current: "main-aaa1111", Latest: "main-bbb2222", Available: true, Updating: true}, wantApply: 1},
		{name: "a source build is not updated", method: "POST", path: "/api/v1/runtime:update", view: setup.View{Current: "dev", FromSource: true}, err: setup.ErrFromSource, wantStatus: http.StatusConflict, wantCode: "from_source", wantApply: 1},
		{name: "an update is already waiting", method: "POST", path: "/api/v1/runtime:update", view: newer, err: setup.ErrUpdating, wantStatus: http.StatusConflict, wantCode: "updating", wantApply: 1},
		{name: "the download fails", method: "POST", path: "/api/v1/runtime:update", view: newer, err: errors.New("download: 404"), wantStatus: http.StatusBadGateway, wantCode: "update_failed", wantApply: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.updates.view, s.updates.err = tt.view, tt.err
			resp := s.do(t, tt.method, tt.path, "", nil)
			defer resp.Body.Close()
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if s.updates.applied != tt.wantApply {
				t.Fatalf("applied %d times, want %d", s.updates.applied, tt.wantApply)
			}
			if tt.wantCode != "" {
				var body struct {
					Error struct{ Code string } `json:"error"`
				}
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Error.Code != tt.wantCode {
					t.Fatalf("error %+v (%v), want code %q", body, err, tt.wantCode)
				}
				return
			}
			var got setup.View
			if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || got != tt.wantView {
				t.Fatalf("view %+v (%v), want %+v", got, err, tt.wantView)
			}
		})
	}
}
