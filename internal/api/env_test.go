package api

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/setup"
)

// secretValue stands for a person's local value; no answer may hold it.
const secretValue = "postgres://me:hunter2@db/app"

type fakeVault struct {
	values map[string]string
	// gotRepo is the repository ID of the last call.
	gotRepo string
	// err fails every call; setErr fails only Set.
	err      error
	setErr   error
	namesErr error
}

func (v *fakeVault) Set(repoID, name, value string) error {
	v.gotRepo = repoID
	if v.setErr != nil {
		return v.setErr
	}
	if v.err != nil {
		return v.err
	}
	v.values[name] = value
	return nil
}

func (v *fakeVault) Unset(repoID, name string) (bool, error) {
	v.gotRepo = repoID
	if v.err != nil {
		return false, v.err
	}
	_, ok := v.values[name]
	delete(v.values, name)
	return ok, nil
}

func (v *fakeVault) Names(repoID string) ([]string, error) {
	v.gotRepo = repoID
	if v.err != nil {
		return nil, v.err
	}
	if v.namesErr != nil {
		return nil, v.namesErr
	}
	return slices.Sorted(maps.Keys(v.values)), nil
}

// The test server knows repository r1 at /repo, through checkout
// aaaaaaaaaaaa.
func TestLocalValues(t *testing.T) {
	tests := []struct {
		name       string
		vault      fakeVault
		method     string
		path       string
		body       string
		wantStatus int
		wantNames  []string
		wantErr    string
		wantNext   string
	}{
		{
			name:       "lists names",
			vault:      fakeVault{values: map[string]string{"B": "2", "A": "1"}},
			method:     http.MethodGet,
			path:       "/api/v1/repos/r1/localValues",
			wantStatus: http.StatusOK,
			wantNames:  []string{"A", "B"},
			wantNext:   "Every test of this repository gets these values",
		},
		{
			name:       "lists none",
			vault:      fakeVault{values: map[string]string{}},
			method:     http.MethodGet,
			path:       "/api/v1/repos/r1/localValues",
			wantStatus: http.StatusOK,
			wantNames:  []string{},
			wantNext:   "No local values yet.",
		},
		{
			name:       "sets a value",
			vault:      fakeVault{values: map[string]string{}},
			method:     http.MethodPatch,
			path:       "/api/v1/repos/r1/localValues/DATABASE_URL",
			body:       `{"value":"` + secretValue + `"}`,
			wantStatus: http.StatusOK,
			wantNames:  []string{"DATABASE_URL"},
			wantNext:   "Every test of this repository gets DATABASE_URL from now on",
		},
		{
			name:       "unsets a value",
			vault:      fakeVault{values: map[string]string{"A": "1", "B": "2"}},
			method:     http.MethodDelete,
			path:       "/api/v1/repos/r1/localValues/A",
			wantStatus: http.StatusOK,
			wantNames:  []string{"B"},
			wantNext:   "Removed A; tests no longer get it.",
		},
		{
			name:       "unsets a value that was not set",
			vault:      fakeVault{values: map[string]string{}},
			method:     http.MethodDelete,
			path:       "/api/v1/repos/r1/localValues/A",
			wantStatus: http.StatusOK,
			wantNames:  []string{},
			wantNext:   "A was not set; nothing changed.",
		},
		{
			name:       "an unknown repository",
			vault:      fakeVault{values: map[string]string{}},
			method:     http.MethodGet,
			path:       "/api/v1/repos/r2/localValues",
			wantStatus: http.StatusNotFound,
			wantErr:    "not_found",
		},
		{
			name:       "an unknown repository to set",
			vault:      fakeVault{values: map[string]string{}},
			method:     http.MethodPatch,
			path:       "/api/v1/repos/r2/localValues/A",
			body:       `{"value":"v"}`,
			wantStatus: http.StatusNotFound,
			wantErr:    "not_found",
		},
		{
			name:       "an invalid name",
			vault:      fakeVault{setErr: &setup.VaultError{Code: setup.InvalidName, Err: errors.New("a name must match")}},
			method:     http.MethodPatch,
			path:       "/api/v1/repos/r1/localValues/1A",
			body:       `{"value":"v"}`,
			wantStatus: http.StatusBadRequest,
			wantErr:    "invalid_name",
			wantNext:   "Use a name such as DATABASE_URL",
		},
		{
			name:       "the store fails",
			vault:      fakeVault{err: errors.New("disk full")},
			method:     http.MethodDelete,
			path:       "/api/v1/repos/r1/localValues/A",
			wantStatus: http.StatusInternalServerError,
			wantErr:    "internal",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.vault = tt.vault
			resp := s.do(t, tt.method, tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.wantStatus, body)
			}
			var out EnvOutput
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatal(err)
			}
			if tt.wantErr == "" {
				if !out.OK || out.Repo != "/repo" || out.Names == nil || !slices.Equal(*out.Names, tt.wantNames) {
					t.Fatalf("answer = %s", body)
				}
				if s.vault.gotRepo != "r1" {
					t.Fatalf("asked the vault about %q, want r1", s.vault.gotRepo)
				}
			} else if out.OK || out.Error == nil || out.Error.Code != tt.wantErr {
				t.Fatalf("answer = %s, want error %s", body, tt.wantErr)
			}
			if !strings.Contains(out.Hint, tt.wantNext) {
				t.Fatalf("hint = %q, want %q", out.Hint, tt.wantNext)
			}
		})
	}
}

// The value travels to the runtime, but no answer carries it back: not
// even an error from below that happens to quote it, or a request the
// runtime cannot read.
func TestSettingAValueNeverAnswersWithIt(t *testing.T) {
	const path = "/api/v1/repos/r1/localValues/A"
	body := `{"value":"` + secretValue + `"}`
	tests := []struct {
		name  string
		vault fakeVault
		path  string
		body  string
	}{
		{name: "stored", vault: fakeVault{values: map[string]string{}}, path: path, body: body},
		{name: "the store quotes it", vault: fakeVault{setErr: errors.New("cannot write " + secretValue)}, path: path, body: body},
		{name: "a refusal quotes it", vault: fakeVault{setErr: &setup.VaultError{Code: setup.InvalidName, Err: errors.New("bad " + secretValue)}}, path: path, body: body},
		{name: "names fail after the set and quote it", vault: fakeVault{values: map[string]string{}, namesErr: errors.New("cannot read " + secretValue)}, path: path, body: body},
		{name: "a broken request", vault: fakeVault{values: map[string]string{}}, path: path, body: `{"value":"` + secretValue + `\x"}`},
		{name: "a request of the wrong type", vault: fakeVault{values: map[string]string{}}, path: path, body: `{"value":["` + secretValue + `"]}`},
		{name: "an unknown repository", vault: fakeVault{values: map[string]string{}}, path: "/api/v1/repos/r2/localValues/A", body: body},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.vault = tt.vault
			resp := s.do(t, http.MethodPatch, tt.path, tt.body, nil)
			if body := readBody(t, resp); strings.Contains(body, secretValue) || strings.Contains(body, "hunter2") {
				t.Fatalf("the answer holds the value: %s", body)
			}
		})
	}
}

func TestEnvRefusalHidesTheValue(t *testing.T) {
	for _, err := range []error{
		errors.New("open " + secretValue + ": denied"),
		&setup.VaultError{Code: setup.EmptyValue, Err: errors.New(secretValue)},
	} {
		_, out := envRefusal(err, secretValue)
		if data, _ := json.Marshal(out); strings.Contains(string(data), secretValue) {
			t.Fatalf("answer holds the value: %s", data)
		}
	}
}

func TestClientLocalValues(t *testing.T) {
	set := func(dir, name string) func(Client) (EnvOutput, error) {
		return func(c Client) (EnvOutput, error) {
			return c.SetLocalValue(context.Background(), EnvSetRequest{Dir: dir, Name: name, Value: secretValue})
		}
	}
	tests := []struct {
		name      string
		status    int
		body      string
		call      func(Client) (EnvOutput, error)
		wantPaths []string
		wantSent  map[string]any
		wantOK    bool
		wantErr   string
		wantNext  string
		callErr   bool
	}{
		{
			name: "set", status: 200, body: `{"ok":true,"repo":"/repo","names":["A"]}`,
			call:      set("/wt", "A"),
			wantPaths: []string{"POST /api/v1/checkouts", "PATCH /api/v1/repos/r1/localValues/A"}, wantSent: map[string]any{"value": secretValue}, wantOK: true,
		},
		{
			name: "an invalid name never leaves the shell with the value", call: set("/wt", "A/B"),
			wantErr: "invalid_name", wantNext: "Use a name such as DATABASE_URL",
		},
		{
			name: "an empty name to remove", call: func(c Client) (EnvOutput, error) { return c.UnsetLocalValue(context.Background(), "/wt", "") },
			wantErr: "invalid_name", wantNext: "Use a name such as DATABASE_URL",
		},
		{
			name: "no JSON is an error that does not hold the value", status: 502, body: `bad gateway`,
			call:      set("/wt", "A"),
			wantPaths: []string{"POST /api/v1/checkouts", "PATCH /api/v1/repos/r1/localValues/A"}, wantSent: map[string]any{"value": secretValue}, callErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &commandRuntime{status: tt.status, body: tt.body}
			out, err := tt.call(rt.start(t))
			if !slices.Equal(rt.paths, tt.wantPaths) {
				t.Fatalf("asked %v, want %v", rt.paths, tt.wantPaths)
			}
			if !reflect.DeepEqual(rt.sent, tt.wantSent) {
				t.Fatalf("sent %v, want %v", rt.sent, tt.wantSent)
			}
			if tt.callErr {
				if err == nil {
					t.Fatalf("no error: %+v", out)
				}
				if strings.Contains(err.Error(), secretValue) {
					t.Fatalf("error holds the value: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if out.OK != tt.wantOK || (tt.wantErr != "" && (out.Error == nil || out.Error.Code != tt.wantErr)) {
				t.Fatalf("output %+v", out)
			}
			if !strings.Contains(out.Hint, tt.wantNext) {
				t.Fatalf("hint = %q, want %q", out.Hint, tt.wantNext)
			}
			if data, _ := json.Marshal(out); strings.Contains(string(data), secretValue) {
				t.Fatalf("output holds the value: %s", data)
			}
		})
	}
}
