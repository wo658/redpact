package api

import (
	"context"
	"encoding/json"
	"errors"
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
	hintsErr error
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

func (v *fakeVault) Hints(repoID string) (map[string]string, error) {
	v.gotRepo = repoID
	if v.err != nil {
		return nil, v.err
	}
	if v.hintsErr != nil {
		return nil, v.hintsErr
	}
	hints := map[string]string{}
	for name := range v.values {
		hints[name] = "hint of " + name
	}
	return hints, nil
}

func (v *fakeVault) Value(repoID, name string) (string, error) {
	v.gotRepo = repoID
	if v.err != nil {
		return "", v.err
	}
	value, ok := v.values[name]
	if !ok {
		return "", &setup.VaultError{Code: setup.NoValue, Err: errors.New("no value")}
	}
	return value, nil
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
	}{
		{
			name:       "lists names",
			vault:      fakeVault{values: map[string]string{"B": "2", "A": "1"}},
			method:     http.MethodGet,
			path:       "/api/v1/repos/r1/localValues",
			wantStatus: http.StatusOK,
			wantNames:  []string{"A", "B"},
		},
		{
			name:       "lists none",
			vault:      fakeVault{values: map[string]string{}},
			method:     http.MethodGet,
			path:       "/api/v1/repos/r1/localValues",
			wantStatus: http.StatusOK,
			wantNames:  []string{},
		},
		{
			name:       "sets a value",
			vault:      fakeVault{values: map[string]string{}},
			method:     http.MethodPatch,
			path:       "/api/v1/repos/r1/localValues/DATABASE_URL",
			body:       `{"value":"` + secretValue + `"}`,
			wantStatus: http.StatusOK,
			wantNames:  []string{"DATABASE_URL"},
		},
		{
			name:       "unsets a value",
			vault:      fakeVault{values: map[string]string{"A": "1", "B": "2"}},
			method:     http.MethodDelete,
			path:       "/api/v1/repos/r1/localValues/A",
			wantStatus: http.StatusOK,
			wantNames:  []string{"B"},
		},
		{
			name:       "unsets a value that was not set",
			vault:      fakeVault{values: map[string]string{}},
			method:     http.MethodDelete,
			path:       "/api/v1/repos/r1/localValues/A",
			wantStatus: http.StatusOK,
			wantNames:  []string{},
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
			if tt.wantErr == "" {
				want := LocalValueList{OK: true, Repo: "/repo", Names: tt.wantNames, Hints: map[string]string{}}
				for _, name := range tt.wantNames {
					want.Hints[name] = "hint of " + name
				}
				var list LocalValueList
				if err := json.Unmarshal([]byte(body), &list); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(list, want) {
					t.Fatalf("answer = %s, want %+v", body, want)
				}
				if s.vault.gotRepo != "r1" {
					t.Fatalf("asked the vault about %q, want r1", s.vault.gotRepo)
				}
				return
			}
			var out EnvOutput
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatal(err)
			}
			if out.OK || out.Error == nil || out.Error.Code != tt.wantErr {
				t.Fatalf("answer = %s, want error %s", body, tt.wantErr)
			}
		})
	}
}

// Only a request for one value answers with it, and no answer about local
// values is kept by the browser.
func TestReadingOneLocalValue(t *testing.T) {
	stored := map[string]string{"A": secretValue, "B": "another-value"}
	tests := []struct {
		name       string
		vault      fakeVault
		path       string
		wantStatus int
		want       string
	}{
		{"its value", fakeVault{values: stored}, "/api/v1/repos/r1/localValues/A", http.StatusOK, `{"ok":true,"name":"A","value":"` + secretValue + `"}`},
		{"the list holds no value", fakeVault{values: stored}, "/api/v1/repos/r1/localValues", http.StatusOK, `{"ok":true,"repo":"/repo","names":["A","B"],"hints":{"A":"hint of A","B":"hint of B"}}`},
		{"a name without a value", fakeVault{values: stored}, "/api/v1/repos/r1/localValues/C", http.StatusNotFound, `{"ok":false,"error":{"code":"not_found","message":"no value"}}`},
		{"an unknown repository", fakeVault{values: stored}, "/api/v1/repos/r2/localValues/A", http.StatusNotFound, `{"ok":false,"error":{"code":"not_found","message":"no repository r2 is known to this runtime"}}`},
		{"the store fails", fakeVault{err: errors.New("disk")}, "/api/v1/repos/r1/localValues/A", http.StatusInternalServerError, `{"ok":false,"error":{"code":"internal","message":"disk"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.vault = tt.vault
			resp := s.do(t, http.MethodGet, tt.path, "", nil)
			body := strings.TrimSpace(readBody(t, resp))
			if resp.StatusCode != tt.wantStatus || body != tt.want {
				t.Fatalf("answer = %d %s, want %d %s", resp.StatusCode, body, tt.wantStatus, tt.want)
			}
			if got := resp.Header.Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

func TestReadingALocalValueLeavesNoEvent(t *testing.T) {
	s := newServer(t, nil)
	s.vault.values["A"] = secretValue
	backlog, live, cancel := s.bus.Subscribe(0, true, "")
	defer cancel()
	readBody(t, s.do(t, http.MethodGet, "/api/v1/repos/r1/localValues/A", "", nil))
	if len(backlog) != 0 || len(live) != 0 {
		t.Fatal("reading a value published an event")
	}
}

func TestReadingALocalValueFromAnotherSite(t *testing.T) {
	s := newServer(t, nil)
	s.vault.values["A"] = secretValue
	resp := s.do(t, http.MethodGet, "/api/v1/repos/r1/localValues/A", "", map[string]string{"Origin": "https://evil.example"})
	if body := readBody(t, resp); resp.StatusCode != http.StatusForbidden || strings.Contains(body, secretValue) {
		t.Fatalf("answer = %d %s, want 403", resp.StatusCode, body)
	}
}

// Agents read what `redpact env list` prints, so the client drops the hints
// the web UI gets with the names.
func TestClientListsNamesOnly(t *testing.T) {
	rt := &commandRuntime{status: 200, body: `{"ok":true,"repo":"/repo","names":["A"],"hints":{"A":"wxyz"}}`}
	out, err := rt.start(t).LocalValueNames(context.Background(), "/wt")
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(out); string(data) != `{"ok":true,"repo":"/repo","names":["A"]}` {
		t.Fatalf("output = %s, want names only", data)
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
		{name: "hints fail after the set and quote it", vault: fakeVault{values: map[string]string{}, hintsErr: errors.New("cannot read " + secretValue)}, path: path, body: body},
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
		callErr   bool
	}{
		{
			name: "set", status: 200, body: `{"ok":true,"repo":"/repo","names":["A"]}`,
			call:      set("/wt", "A"),
			wantPaths: []string{"POST /api/v1/checkouts", "PATCH /api/v1/repos/r1/localValues/A"}, wantSent: map[string]any{"value": secretValue}, wantOK: true,
		},
		{
			name: "an invalid name never leaves the shell with the value", call: set("/wt", "A/B"),
			wantErr: "invalid_name",
		},
		{
			name: "an empty name to remove", call: func(c Client) (EnvOutput, error) { return c.UnsetLocalValue(context.Background(), "/wt", "") },
			wantErr: "invalid_name",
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
			if data, _ := json.Marshal(out); strings.Contains(string(data), secretValue) {
				t.Fatalf("output holds the value: %s", data)
			}
		})
	}
}
