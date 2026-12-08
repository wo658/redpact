package setup

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

const repo = "/work/app"

type fakeRepos struct{ err error }

func (r fakeRepos) Checkout(context.Context, string) (string, string, error) {
	return repo, "main", r.err
}

type fakeStore map[string]map[string]string

func (s fakeStore) LoadEnv(id string) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range s[id] {
		out[k] = v
	}
	return out, nil
}

func (s fakeStore) SaveEnv(id string, values map[string]string) error {
	s[id] = values
	return nil
}

func TestSetListUnset(t *testing.T) {
	ctx := context.Background()
	store := fakeStore{}
	s := VaultService{Repos: fakeRepos{}, Store: store}

	if got, err := s.Set(ctx, "/work/app-wt", "DATABASE_URL", "postgres://x"); err != nil || got != repo {
		t.Fatalf("Set = %q, %v; want %q, nil", got, err, repo)
	}
	if _, err := s.Set(ctx, "/work/app-wt", "API_KEY", "k"); err != nil {
		t.Fatal(err)
	}
	if got := store[evidence.RepoID(repo)]; !reflect.DeepEqual(got, map[string]string{"DATABASE_URL": "postgres://x", "API_KEY": "k"}) {
		t.Fatalf("stored %v under the repository ID", got)
	}
	values, err := s.Values(ctx, "/work/app-wt")
	if err != nil || values["API_KEY"] != "k" {
		t.Fatalf("Values = %v, %v", values, err)
	}
	_, names, err := s.Names(ctx, "/work/app")
	if err != nil || !reflect.DeepEqual(names, []string{"API_KEY", "DATABASE_URL"}) {
		t.Fatalf("Names = %v, %v; want sorted names", names, err)
	}
	if _, removed, err := s.Unset(ctx, "/work/app", "API_KEY"); err != nil || !removed {
		t.Fatalf("Unset = %v, %v; want removed", removed, err)
	}
	if _, removed, err := s.Unset(ctx, "/work/app", "API_KEY"); err != nil || removed {
		t.Fatalf("second Unset = %v, %v; want not removed", removed, err)
	}
}

func TestRejects(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name       string
		repos      fakeRepos
		key, value string
		want       VaultCode
	}{
		{"outside git", fakeRepos{err: errors.New("not a git repository")}, "A", "b", VaultNoWorktree},
		{"bad name", fakeRepos{}, "A-B", "b", InvalidName},
		{"empty value", fakeRepos{}, "A", "", EmptyValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := VaultService{Repos: tt.repos, Store: fakeStore{}}.Set(ctx, "/x", tt.key, tt.value)
			var verr *VaultError
			if !errors.As(err, &verr) || verr.Code != tt.want {
				t.Fatalf("Set error = %v, want code %s", err, tt.want)
			}
		})
	}
}
