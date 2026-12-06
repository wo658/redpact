package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/app/repos"
	"github.com/wo658/redpact/internal/domain/board"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/history"
	"github.com/wo658/redpact/internal/domain/inbox"
)

func TestGitEndpoints(t *testing.T) {
	s := newServer(t, nil)
	sha := strings.Repeat("a", 40)
	tests := []struct {
		path   string
		status int
		body   string
	}{
		{"/api/repos", 200, `[{"id":"r1","projectId":"r1","name":"r1","path":"/r1","base":"main"}]`},
		{"/api/repos/r1", 200, `{"id":"r1","projectId":"r1","name":"r1","path":"/r1","base":"main"}`},
		{"/api/projects", 200, `[{"id":"r1","name":"r1","listed":false,"stackRepoId":"r1","repoIds":["r1"],"repos":[{"id":"r1","name":"r1","path":"/r1","known":true}]}]`},
		{"/api/projects/r1/stack", 200, `{"projectId":"r1","services":[]}`},
		{"/api/projects/nope/stack", 404, `"not_found"`},
		{"/api/projects/r1/inbox", 200, `{"projectId":"r1","counts":{},"rows":[],"warnings":[]}`},
		{"/api/projects/nope/inbox", 404, `"not_found"`},
		{"/api/repos/r1/work", 200, `{"repo":"r1","base":"main","baseCommits":[],"items":[],"warnings":[]}`},
		{"/api/repos/nope/work", 404, `"not_found"`},
		{"/api/repos/nope", 404, `"not_found"`},
		{"/api/repos/r1/graph", 200, `{"repoId":"r1","repo":"/r1","base":"main","commits":[],"branches":[],"truncated":false}`},
		{"/api/repos/r1/commits/" + sha + "/changes", 200, `{"files":[{"path":"bin","status":"added","old":null,"new":null}],"truncated":false}`},
		{"/api/repos/r1/commits/abc/changes", 400, `"invalid_request"`},
		{"/api/repos/r1/commits/" + sha + "/tree", 200, `{"paths":["a.txt"],"truncated":false}`},
		{"/api/repos/r1/commits/" + sha + "/files?path=a.txt", 200, `{"path":"a.txt","lines":["x"]}`},
		{"/api/repos/r1/commits/" + sha + "/files?path=..%2Fx", 400, `"invalid_request"`},
		{"/api/repos/r1/commits/" + sha + "/files", 400, `"invalid_request"`},
		{"/api/checkouts/aaaaaaaaaaaa/graph", 200, `[]`},
		{"/api/checkouts/aaaaaaaaaaaa/changes", 200, `{"files":[],"truncated":true}`},
		{"/api/checkouts/bbbbbbbbbbbb/changes", 404, `"not_found"`},
		{"/api/checkouts/aaaaaaaaaaaa/tree", 200, `{"paths":["w.txt"],"truncated":false}`},
		{"/api/checkouts/bbbbbbbbbbbb/tree", 404, `"not_found"`},
		{"/api/checkouts/aaaaaaaaaaaa/files?path=w.txt", 200, `{"path":"w.txt","lines":["now"]}`},
		{"/api/checkouts/aaaaaaaaaaaa/files?path=..%2Fx", 400, `"invalid_request"`},
		{"/api/checkouts/aaaaaaaaaaaa/files", 400, `"invalid_request"`},
		{"/api/repos/r1/tests", 200, `{"found":true,"valid":true,"tests":[{"name":"unit","mode":"in-process","command":"go test ./...","timeout":"30m0s","default":true}],"warnings":[]}`},
		{"/api/repos/nope/tests", 404, `"not_found"`},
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

// Revealing opens the known checkout's own folder, never a path a request
// names.
func TestReveal(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, "POST", "/api/checkouts/aaaaaaaaaaaa/reveal", `{"path":"/etc"}`, nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"path":"/wt/a"`) || s.revealed != "/wt/a" {
		t.Fatalf("reveal = %d %s, revealed %q; want 200 and /wt/a", resp.StatusCode, body, s.revealed)
	}
	resp = s.do(t, "POST", "/api/checkouts/bbbbbbbbbbbb/reveal", `{}`, nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusNotFound || !strings.Contains(body, `"not_found"`) {
		t.Fatalf("reveal of an unknown checkout = %d %s, want 404", resp.StatusCode, body)
	}
	s.revealErr = errors.New("no file manager")
	resp = s.do(t, "POST", "/api/checkouts/aaaaaaaaaaaa/reveal", `{}`, nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusInternalServerError || !strings.Contains(body, "no file manager") {
		t.Fatalf("failed reveal = %d %s, want 500 with the reason", resp.StatusCode, body)
	}
}

func TestGitEndpointsNeedToken(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, "GET", "/api/repos", "", map[string]string{"Authorization": ""})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", resp.StatusCode)
	}
}

// fakeRepos answers for repository r1 and checkout aaaaaaaaaaaa, and
// validates commit IDs and paths the way the service does.
type fakeRepos struct{}

var testRepo = history.Repo{ID: "r1", ProjectID: "r1", Name: "r1", Path: "/r1", Base: "main"}

func (fakeRepos) List(context.Context) ([]history.Repo, error) {
	return []history.Repo{testRepo}, nil
}

func (fakeRepos) Get(_ context.Context, id string) (history.Repo, error) {
	if id != "r1" {
		return history.Repo{}, repos.ErrNotFound
	}
	return testRepo, nil
}

func (fakeRepos) Graph(_ context.Context, id string) (history.Graph, error) {
	return history.Graph{RepoID: id, Repo: "/r1", Base: "main", Commits: []history.Commit{}, Branches: []history.Branch{}}, nil
}

func (fakeRepos) Projects(context.Context) ([]history.Project, error) {
	return []history.Project{{ID: "r1", Name: "r1", StackRepoID: "r1", RepoIDs: []string{"r1"}, Repos: []history.ProjectRepo{{ID: "r1", Name: "r1", Path: "/r1", Known: true}}}}, nil
}

func (fakeRepos) Stack(_ context.Context, id string) (history.Stack, error) {
	if id != "r1" {
		return history.Stack{}, repos.ErrNotFound
	}
	return history.Stack{ProjectID: id, Services: []history.StackService{}}, nil
}

func (fakeRepos) Inbox(_ context.Context, id string) (inbox.Inbox, error) {
	if id != "r1" {
		return inbox.Inbox{}, repos.ErrNotFound
	}
	return inbox.Inbox{ProjectID: id, Counts: map[inbox.Group]int{}, Rows: []inbox.Row{}, Warnings: []string{}}, nil
}

func (fakeRepos) Work(_ context.Context, id string) (board.Board, error) {
	if id != "r1" {
		return board.Board{}, repos.ErrNotFound
	}
	return board.Board{Repo: "r1", Base: "main", BaseCommits: []board.BaseCommit{}, Items: []board.Item{}, Warnings: []string{}}, nil
}

func checkSHA(sha string) error {
	if !history.ValidSHA(sha) {
		return fmt.Errorf("%w: bad sha", repos.ErrInvalid)
	}
	return nil
}

func (fakeRepos) CommitChanges(_ context.Context, id, sha string) (history.Changes, error) {
	if err := checkSHA(sha); err != nil {
		return history.Changes{}, err
	}
	return history.Changes{Files: []history.FileChange{{Path: "bin", Status: history.Added}}}, nil
}

func (fakeRepos) Tree(_ context.Context, id, sha string) (history.Tree, error) {
	return history.Tree{Paths: []string{"a.txt"}}, checkSHA(sha)
}

func (fakeRepos) File(_ context.Context, id, sha, path string) (history.File, error) {
	if !history.ValidPath(path) {
		return history.File{}, repos.ErrInvalid
	}
	return history.File{Path: path, Lines: []string{"x"}}, checkSHA(sha)
}

func (fakeRepos) CheckoutGraph(_ context.Context, id string) ([]history.Commit, error) {
	return []history.Commit{}, nil
}

func (fakeRepos) CheckoutChanges(_ context.Context, id string) (history.Changes, error) {
	if id != "aaaaaaaaaaaa" {
		return history.Changes{}, repos.ErrNotFound
	}
	return history.Changes{Files: []history.FileChange{}, Truncated: true}, nil
}

func (fakeRepos) CheckoutTree(_ context.Context, id string) (history.Tree, error) {
	if id != "aaaaaaaaaaaa" {
		return history.Tree{}, repos.ErrNotFound
	}
	return history.Tree{Paths: []string{"w.txt"}}, nil
}

func (fakeRepos) CheckoutFile(_ context.Context, id, path string) (history.File, error) {
	if !history.ValidPath(path) {
		return history.File{}, repos.ErrInvalid
	}
	return history.File{Path: path, Lines: []string{"now"}}, nil
}

func (fakeRepos) Tests(_ context.Context, id string) (config.Listing, error) {
	if id != "r1" {
		return config.Listing{}, repos.ErrNotFound
	}
	return config.List([]byte(`{"tests": {"unit": {"mode": "in-process", "command": "go test ./..."}}}`)), nil
}
