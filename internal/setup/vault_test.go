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
	if value, err := s.Value(id, "API_KEY"); err != nil || value != "k" {
		t.Fatalf("Value = %q, %v", value, err)
	}
	if removed, err := s.Unset(id, "API_KEY"); err != nil || !removed {
		t.Fatalf("Unset = %v, %v; want removed", removed, err)
	}
	if removed, err := s.Unset(id, "API_KEY"); err != nil || removed {
		t.Fatalf("second Unset = %v, %v; want not removed", removed, err)
	}
}

// A hint tells values apart without giving one away, so a value that four
// characters would say much about has none.
func TestHints(t *testing.T) {
	tests := []struct{ name, value, want string }{
		{"one character", "k", ""},
		{"four characters", "1234", ""},
		{"just too short", "0123456789abcde", ""},
		{"long enough", "0123456789abcdef", "cdef"},
		{"an API key", "sk-ant-fake-0123456789-wxyz", "wxyz"},
		{"counted in characters, not bytes", "비밀번호비밀번호", ""},
		{"cut between characters", "비밀번호비밀번호비밀번호가나다라", "가나다라"},
		{"a file's last line break", "0123456789abcdef\n", "cdef"},
		{"padding does not make it long", "secret              ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := VaultService{Repos: fakeRepos{}, Store: fakeStore{"r": {"A": tt.value}}}
			got, err := s.Hints("r")
			if want := map[string]string{"A": tt.want}; err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("Hints = %q, %v; want %q", got, err, want)
			}
		})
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
		{"bad name to read", func(s VaultService) error { _, err := s.Value("r", "A-B"); return err }, InvalidName},
		{"missing name to read", func(s VaultService) error { _, err := s.Value("r", "A"); return err }, NoValue},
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
