package registry

import (
	"context"
	"testing"

	"github.com/wo658/redpact/internal/domain/evidence"
)

func TestProjectsComeFromTheLists(t *testing.T) {
	git := &fakeGit{branches: map[string]string{"/wt/a": "feature"}}
	r := New(git, &fakeStore{}, fakeClock{})
	r.Note(context.Background(), run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.Finished, t0))
	got, _ := r.Get("aaaaaaaaaaaa")
	if got.ProjectID != got.RepoID {
		t.Fatalf("without lists the project is the repository: %+v", got)
	}
	r.UseProjects(func(repo string) string {
		if repo == got.Repo {
			return "shop"
		}
		return ""
	})
	got, _ = r.Get("aaaaaaaaaaaa")
	if got.ProjectID != "shop" {
		t.Fatalf("Get project = %q, want shop", got.ProjectID)
	}
	list := r.List()
	if len(list) == 0 || list[0].ProjectID != "shop" {
		t.Fatalf("List = %+v", list)
	}
}
