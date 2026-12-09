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
	id := evidence.RepoID(repo)

	if err := s.Set(id, "DATABASE_URL", "postgres://x"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(id, "API_KEY", "k"); err != nil {
		t.Fatal(err)
	}
	if got := store[id]; !reflect.DeepEqual(got, map[string]string{"DATABASE_URL": "postgres://x", "API_KEY": "k"}) {
		t.Fatalf("stored %v under the repository ID", got)
	}
	values, err := s.Values(ctx, "/work/app-wt")
	if err != nil || values["API_KEY"] != "k" {
		t.Fatalf("Values = %v, %v", values, err)
	}
	names, err := s.Names(id)
	if err != nil || !reflect.DeepEqual(names, []string{"API_KEY", "DATABASE_URL"}) {
		t.Fatalf("Names = %v, %v; want sorted names", names, err)
	}
	if removed, err := s.Unset(id, "API_KEY"); err != nil || !removed {
		t.Fatalf("Unset = %v, %v; want removed", removed, err)
	}
	if removed, err := s.Unset(id, "API_KEY"); err != nil || removed {
		t.Fatalf("second Unset = %v, %v; want not removed", removed, err)
	}
}

func TestValuesOutsideGit(t *testing.T) {
	_, err := VaultService{Repos: fakeRepos{err: errors.New("not a git repository")}, Store: fakeStore{}}.Values(context.Background(), "/x")
	var verr *VaultError
	if !errors.As(err, &verr) || verr.Code != VaultNoWorktree {
		t.Fatalf("Values error = %v, want code %s", err, VaultNoWorktree)
	}
}

func TestRejects(t *testing.T) {
	tests := []struct {
		name   string
		change func(VaultService) error
		want   VaultCode
	}{
		{"bad name", func(s VaultService) error { return s.Set("r", "A-B", "b") }, InvalidName},
		{"empty value", func(s VaultService) error { return s.Set("r", "A", "") }, EmptyValue},
		{"bad name to remove", func(s VaultService) error { _, err := s.Unset("r", ""); return err }, InvalidName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.change(VaultService{Repos: fakeRepos{}, Store: fakeStore{}})
			var verr *VaultError
			if !errors.As(err, &verr) || verr.Code != tt.want {
				t.Fatalf("error = %v, want code %s", err, tt.want)
			}
		})
	}
}
