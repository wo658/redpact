package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

func TestGitEndpoints(t *testing.T) {
	s := newServer(t, nil)
	sha := strings.Repeat("a", 40)
	tests := []struct {
		path   string
		status int
		body   string
	}{
		{"/api/v1/repos", 200, `[{"id":"r1","projectId":"r1","name":"r1","path":"/r1","base":"main"}]`},
		{"/api/v1/projects", 200, `[{"id":"r1","name":"r1","listed":false,"stackRepoId":"r1","repoIds":["r1"],"repos":[{"id":"r1","name":"r1","path":"/r1","known":true}]}]`},
		{"/api/v1/projects/r1/stack", 200, `{"projectId":"r1","services":[]}`},
		{"/api/v1/projects/nope/stack", 404, `"not_found"`},
		{"/api/v1/projects/r1/inbox", 200, `{"projectId":"r1","counts":{},"rows":[],"warnings":[]}`},
		{"/api/v1/projects/r1/inbox?scope=unknown", 400, `"invalid_request"`},
		{"/api/v1/projects/nope/inbox", 404, `"not_found"`},
		{"/api/v1/repos/r1/work", 200, `{"repo":"r1","base":"main","items":[],"warnings":[]}`},
		{"/api/v1/repos/nope/work", 404, `"not_found"`},
		{"/api/v1/repos/r1/graph", 200, `{"repoId":"r1","repo":"/r1","base":"main","commits":[],"branches":[],"truncated":false}`},
		{"/api/v1/repos/r1/commits/" + sha + "/changes", 200, `{"files":[{"path":"bin","status":"added","old":null,"new":null}],"truncated":false}`},
		{"/api/v1/repos/r1/commits/" + sha + "/resolution", 200, `{"files":[{"path":"a.txt","status":"modified","old":["<<<<<<<"],"new":["x"]}],"truncated":false}`},
		{"/api/v1/repos/r1/commits/abc/resolution", 400, `"invalid_request"`},
		{"/api/v1/repos/r1/commits/abc/changes", 400, `"invalid_request"`},
		{"/api/v1/repos/r1/commits/" + sha + "/tree", 200, `{"paths":["a.txt"],"truncated":false}`},
		{"/api/v1/repos/r1/commits/" + sha + "/files/a.txt", 200, `{"path":"a.txt","lines":["x"]}`},
		{"/api/v1/repos/r1/commits/" + sha + "/files/..%2Fx", 400, `"invalid_request"`},
		{"/api/v1/repos/r1/commits/" + sha + "/files/%2E%2E/x", 400, `"invalid_request"`},
		{"/api/v1/repos/r1/commits/" + sha + "/files/src/a.txt", 200, `{"path":"src/a.txt","lines":["x"]}`},
		{"/api/v1/repos/r1/commits/" + sha + "/files/", 400, `"invalid_request"`},
		{"/api/v1/checkouts/aaaaaaaaaaaa/changes", 200, `{"files":[],"truncated":true}`},
		{"/api/v1/checkouts/bbbbbbbbbbbb/changes", 404, `"not_found"`},
		{"/api/v1/checkouts/aaaaaaaaaaaa/tree", 200, `{"paths":["w.txt"],"truncated":false}`},
		{"/api/v1/checkouts/bbbbbbbbbbbb/tree", 404, `"not_found"`},
		{"/api/v1/checkouts/aaaaaaaaaaaa/files/w.txt", 200, `{"path":"w.txt","lines":["now"]}`},
		{"/api/v1/checkouts/aaaaaaaaaaaa/files/..%2Fx", 400, `"invalid_request"`},
		{"/api/v1/checkouts/aaaaaaaaaaaa/files/%2E%2E/x", 400, `"invalid_request"`},
		{"/api/v1/checkouts/aaaaaaaaaaaa/files/src/..%2F..%2Fx", 400, `"invalid_request"`},
		{"/api/v1/checkouts/aaaaaaaaaaaa/files/src/w.txt", 200, `{"path":"src/w.txt","lines":["now"]}`},
		{"/api/v1/checkouts/aaaaaaaaaaaa/files/", 400, `"invalid_request"`},
		{"/api/v1/repos/r1/tests", 200, `{"found":true,"valid":true,"tests":[{"name":"unit","mode":"in-process","command":"go test ./...","timeout":"30m0s","default":true}],"warnings":[]}`},
		{"/api/v1/repos/nope/tests", 404, `"not_found"`},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			resp := s.do(t, "GET", tt.path, "", nil)
			body := strings.TrimSpace(readBody(t, resp))
			if resp.StatusCode != tt.status || !strings.Contains(body, tt.body) {
				t.Fatalf("GET %s = %d %s, want %d containing %s", tt.path, resp.StatusCode, body, tt.status, tt.body)
			}
		})
	}
}

// A picture comes from the repository, so its address must never act as a
// page of this origin, and its bytes never change under one blob ID.
func TestImageEndpoint(t *testing.T) {
	s := newServer(t, nil)
	blob := strings.Repeat("a", 40)
	resp := s.do(t, "GET", "/api/v1/repos/r1/images/"+blob, "", nil)
	if body := readBody(t, resp); resp.StatusCode != 200 || body != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("image = %d %q, want 200 and its bytes", resp.StatusCode, body)
	}
	for name, want := range map[string]string{
		"Content-Type":                 "image/png",
		"X-Content-Type-Options":       "nosniff",
		"Content-Security-Policy":      "sandbox; default-src 'none'",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Cache-Control":                "private, max-age=31536000, immutable",
	} {
		if got := resp.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	for path, want := range map[string]int{
		"/api/v1/repos/r1/images/HEAD":      400,
		"/api/v1/repos/nope/images/" + blob: 404,
	} {
		resp := s.do(t, "GET", path, "", nil)
		if body := readBody(t, resp); resp.StatusCode != want {
			t.Errorf("GET %s = %d %s, want %d", path, resp.StatusCode, body, want)
		}
	}
}

// Revealing opens the known checkout's own folder, never a path a request
// names.
func TestReveal(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, "POST", "/api/v1/checkouts/aaaaaaaaaaaa:reveal", `{"path":"/etc"}`, nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"path":"/wt/a"`) || s.revealed != "/wt/a" {
		t.Fatalf("reveal = %d %s, revealed %q; want 200 and /wt/a", resp.StatusCode, body, s.revealed)
	}
	resp = s.do(t, "POST", "/api/v1/checkouts/bbbbbbbbbbbb:reveal", `{}`, nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusNotFound || !strings.Contains(body, `"not_found"`) {
		t.Fatalf("reveal of an unknown checkout = %d %s, want 404", resp.StatusCode, body)
	}
	s.revealErr = errors.New("no file manager")
	resp = s.do(t, "POST", "/api/v1/checkouts/aaaaaaaaaaaa:reveal", `{}`, nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusInternalServerError || !strings.Contains(body, "no file manager") {
		t.Fatalf("failed reveal = %d %s, want 500 with the reason", resp.StatusCode, body)
	}
}

// fakeRepos answers for repository r1 and checkout aaaaaaaaaaaa, and
// validates commit IDs and paths the way the service does.
type fakeRepos struct{}

var testRepo = checkout.Repo{ID: "r1", ProjectID: "r1", Name: "r1", Path: "/r1", Base: "main"}

func (fakeRepos) List(context.Context) ([]checkout.Repo, error) {
	return []checkout.Repo{testRepo}, nil
}

func (fakeRepos) Graph(_ context.Context, id string) (git.Graph, error) {
	return git.Graph{RepoID: id, Repo: "/r1", Base: "main", Commits: []git.Commit{}, Branches: []git.Branch{}}, nil
}

func (fakeRepos) Projects(context.Context) ([]checkout.Project, error) {
	return []checkout.Project{{ID: "r1", Name: "r1", StackRepoID: "r1", RepoIDs: []string{"r1"}, Repos: []checkout.ProjectRepo{{ID: "r1", Name: "r1", Path: "/r1", Known: true}}}}, nil
}

func (fakeRepos) Stack(_ context.Context, id string) (checkout.Stack, error) {
	if id != "r1" {
		return checkout.Stack{}, checkout.ErrNotFound
	}
	return checkout.Stack{ProjectID: id, Services: []checkout.StackService{}}, nil
}

func (fakeRepos) Inbox(_ context.Context, id string) (checkout.Inbox, error) {
	if id == "tracked" {
		in := checkout.NewInbox(id, []checkout.Row{
			{Item: checkout.Item{Branch: "done"}, Group: checkout.GroupDone, Reasons: []checkout.Reason{{Kind: checkout.KindMerged}}},
			{Item: checkout.Item{Branch: "pr"}, Group: checkout.GroupDone, Reasons: []checkout.Reason{{Kind: checkout.KindPROpen}}},
			{Item: checkout.Item{Branch: "new"}, Group: checkout.GroupUnsubmitted},
		})
		in.Warnings = []string{"offline"}
		return in, nil
	}
	if id != "r1" {
		return checkout.Inbox{}, checkout.ErrNotFound
	}
	return checkout.Inbox{ProjectID: id, Counts: map[checkout.Group]int{}, Rows: []checkout.Row{}, Warnings: []string{}}, nil
}

func (fakeRepos) Work(_ context.Context, id string) (checkout.Board, error) {
	if id != "r1" {
		return checkout.Board{}, checkout.ErrNotFound
	}
	return checkout.Board{Repo: "r1", Base: "main", Items: []checkout.Item{}, Warnings: []string{}}, nil
}

func checkSHA(sha string) error {
	if !git.ValidSHA(sha) {
		return fmt.Errorf("%w: bad sha", checkout.ErrInvalid)
	}
	return nil
}

func (fakeRepos) CommitChanges(_ context.Context, id, sha string) (git.Changes, error) {
	if err := checkSHA(sha); err != nil {
		return git.Changes{}, err
	}
	return git.Changes{Files: []git.FileChange{{Path: "bin", Status: git.StatusAdded}}}, nil
}

func (fakeRepos) ResolutionChanges(_ context.Context, id, sha string) (git.Changes, error) {
	if err := checkSHA(sha); err != nil {
		return git.Changes{}, err
	}
	return git.Changes{Files: []git.FileChange{{Path: "a.txt", Status: git.StatusModified, Old: []string{"<<<<<<<"}, New: []string{"x"}}}}, nil
}

func (fakeRepos) Tree(_ context.Context, id, sha string) (git.Tree, error) {
	return git.Tree{Paths: []string{"a.txt"}}, checkSHA(sha)
}

func (fakeRepos) File(_ context.Context, id, sha, path string) (git.File, error) {
	if !git.ValidPath(path) {
		return git.File{}, checkout.ErrInvalid
	}
	return git.File{Path: path, Lines: []string{"x"}}, checkSHA(sha)
}

func (fakeRepos) Image(_ context.Context, id, blob string) ([]byte, error) {
	if id != "r1" {
		return nil, checkout.ErrNotFound
	}
	return []byte("\x89PNG\r\n\x1a\n"), checkSHA(blob)
}

func (fakeRepos) CheckoutChanges(_ context.Context, id string) (git.Changes, error) {
	if id != "aaaaaaaaaaaa" {
		return git.Changes{}, checkout.ErrNotFound
	}
	return git.Changes{Files: []git.FileChange{}, Truncated: true}, nil
}

func (fakeRepos) CheckoutTree(_ context.Context, id string) (git.Tree, error) {
	if id != "aaaaaaaaaaaa" {
		return git.Tree{}, checkout.ErrNotFound
	}
	return git.Tree{Paths: []string{"w.txt"}}, nil
}

func (fakeRepos) CheckoutFile(_ context.Context, id, path string) (git.File, error) {
	if !git.ValidPath(path) {
		return git.File{}, checkout.ErrInvalid
	}
	return git.File{Path: path, Lines: []string{"now"}}, nil
}

func (fakeRepos) Tests(_ context.Context, id string) (config.Listing, error) {
	if id != "r1" {
		return config.Listing{}, checkout.ErrNotFound
	}
	return config.List([]byte(`{"tests": {"unit": {"mode": "in-process", "command": "go test ./..."}}}`)), nil
}

func TestInboxScope(t *testing.T) {
	s := newServer(t, nil)
	for _, tt := range []struct {
		query string
		done  int
	}{{"", 2}, {"?scope=all", 2}, {"?scope=unmerged", 1}} {
		t.Run(tt.query, func(t *testing.T) {
			resp := s.do(t, "GET", "/api/v1/projects/tracked/inbox"+tt.query, "", nil)
			var in checkout.Inbox
			if err := json.Unmarshal([]byte(readBody(t, resp)), &in); err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != 200 || in.ProjectID != "tracked" || len(in.Warnings) != 1 || len(in.Rows) != tt.done+1 || in.Counts[checkout.GroupDone] != tt.done || in.Counts[checkout.GroupUnsubmitted] != 1 || in.Rows[0].Branch != "new" || (tt.done == 1 && in.Rows[1].Branch != "pr") {
				t.Fatalf("unexpected inbox: %+v", in)
			}
		})
	}
}

func (fakeRepos) Base(_ context.Context, id string) (checkout.BaseChoice, error) {
	if id != "r1" {
		return checkout.BaseChoice{}, checkout.ErrNotFound
	}
	return checkout.BaseChoice{RepoID: id, Base: "main", Branches: []string{"develop", "main"}}, nil
}

func (fakeRepos) SetBase(_ context.Context, id, branch string) (checkout.BaseChoice, error) {
	if id != "r1" {
		return checkout.BaseChoice{}, checkout.ErrNotFound
	}
	if branch != "" && branch != "develop" && branch != "main" {
		return checkout.BaseChoice{}, fmt.Errorf("%w: no branch %q", checkout.ErrInvalid, branch)
	}
	if branch == "" {
		return checkout.BaseChoice{RepoID: id, Base: "main", Branches: []string{"develop", "main"}}, nil
	}
	return checkout.BaseChoice{RepoID: id, Base: branch, Chosen: true, Branches: []string{"develop", "main"}}, nil
}

// A picked or cleared base moves every checkout of the repository, so the
// change is told to the web like a moved shared ref.
func TestBaseEndpoints(t *testing.T) {
	tests := []struct {
		method, path, body string
		status             int
		want               string
		changed            bool
	}{
		{"GET", "/api/v1/repos/r1/base", "", 200, `{"repoId":"r1","base":"main","chosen":false,"branches":["develop","main"]}`, false},
		{"GET", "/api/v1/repos/nope/base", "", 404, `"not_found"`, false},
		{"POST", "/api/v1/repos/r1/base", `{"branch":"develop"}`, 200, `{"repoId":"r1","base":"develop","chosen":true,`, true},
		{"POST", "/api/v1/repos/r1/base", `{"branch":"gone"}`, 400, `"invalid_request"`, false},
		{"POST", "/api/v1/repos/r1/base", `{"branch":""}`, 400, `"invalid_request"`, false},
		{"POST", "/api/v1/repos/r1/base", `not json`, 400, `"invalid_request"`, false},
		{"POST", "/api/v1/repos/nope/base", `{"branch":"main"}`, 404, `"not_found"`, false},
		{"DELETE", "/api/v1/repos/r1/base", "", 200, `"chosen":false`, true},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path+" "+tt.body, func(t *testing.T) {
			s := newServer(t, nil)
			past, _, stop := s.bus.Subscribe(0, true, "")
			stop()
			resp := s.do(t, tt.method, tt.path, tt.body, nil)
			body := strings.TrimSpace(readBody(t, resp))
			if resp.StatusCode != tt.status || !strings.Contains(body, tt.want) {
				t.Fatalf("%s %s = %d %s, want %d containing %s", tt.method, tt.path, resp.StatusCode, body, tt.status, tt.want)
			}
			after, _, stop := s.bus.Subscribe(0, true, "")
			stop()
			changed := false
			for _, e := range after[len(past):] {
				changed = changed || (e.Event.Type == evidence.CheckoutChanged && e.Event.CheckoutID == "")
			}
			if changed != tt.changed {
				t.Fatalf("checkout.changed published = %v, want %v", changed, tt.changed)
			}
		})
	}
}
