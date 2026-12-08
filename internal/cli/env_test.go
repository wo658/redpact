package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/setup"
)

type fakeVault struct {
	values map[string]string
	err    error
}

func (v *fakeVault) Set(_ context.Context, _ string, name, value string) (string, error) {
	if v.err != nil {
		return "", v.err
	}
	v.values[name] = value
	return "/repo", nil
}

func (v *fakeVault) Unset(_ context.Context, _ string, name string) (string, bool, error) {
	_, ok := v.values[name]
	delete(v.values, name)
	return "/repo", ok, v.err
}

func (v *fakeVault) Names(context.Context, string) (string, []string, error) {
	var names []string
	for n := range v.values {
		names = append(names, n)
	}
	slices.Sort(names)
	return "/repo", names, v.err
}

func runEnv(t *testing.T, v *fakeVault, secret string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	var prompts []string
	env := Env{
		Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Vault: v,
		ReadSecret: func(prompt string) (string, error) {
			prompts = append(prompts, prompt)
			return secret, nil
		},
	}
	code := Run(context.Background(), append([]string{"env"}, args...), env)
	return code, stdout.String(), stderr.String() + strings.Join(prompts, "|")
}

func TestEnvSet(t *testing.T) {
	v := &fakeVault{values: map[string]string{}}
	code, out, prompt := runEnv(t, v, "postgres://secret", "set", "DATABASE_URL")
	if code != ExitPassed {
		t.Fatalf("exit %d, output %s", code, out)
	}
	if v.values["DATABASE_URL"] != "postgres://secret" {
		t.Fatalf("stored %v", v.values)
	}
	if strings.Contains(out, "postgres://secret") {
		t.Fatalf("output shows the value: %s", out)
	}
	if !strings.Contains(prompt, "DATABASE_URL") {
		t.Errorf("prompt %q does not name the variable", prompt)
	}
	var got envOutput
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if !got.OK || got.Repo != "/repo" || got.Names == nil || !reflect.DeepEqual(*got.Names, []string{"DATABASE_URL"}) || got.Next == "" {
		t.Errorf("output = %+v", got)
	}
}

func TestEnvListAndUnset(t *testing.T) {
	v := &fakeVault{values: map[string]string{"B": "2", "A": "1"}}
	_, out, _ := runEnv(t, v, "", "list")
	if !strings.Contains(out, `"names": [`) || strings.Contains(out, `"1"`) || strings.Index(out, `"A"`) > strings.Index(out, `"B"`) {
		t.Fatalf("list output = %s; want sorted names without values", out)
	}
	if code, out, _ := runEnv(t, v, "", "unset", "A"); code != ExitPassed || strings.Contains(out, `"A"`) {
		t.Fatalf("unset: exit %d, output %s", code, out)
	}
	if code, out, _ := runEnv(t, v, "", "unset", "A"); code != ExitPassed || !strings.Contains(out, "was not set") {
		t.Fatalf("unset again: exit %d, output %s", code, out)
	}
}

func TestEnvRefuses(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		err      error
		wantCode int
		want     string
	}{
		{"value as an argument", []string{"set", "A", "secret"}, nil, ExitInput, "standard input"},
		{"no name", []string{"set"}, nil, ExitInput, "usage"},
		{"unknown subcommand", []string{"get", "A"}, nil, ExitInput, "usage"},
		{"invalid name", []string{"set", "A"}, &setup.VaultError{Code: setup.InvalidName, Err: errors.New("bad")}, ExitInput, `"code": "invalid_name"`},
		{"outside git", []string{"list"}, &setup.VaultError{Code: setup.VaultNoWorktree, Err: errors.New("no")}, ExitInput, `"code": "no_worktree"`},
		{"store broken", []string{"list"}, errors.New("disk"), ExitEnv, `"code": "internal"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := runEnv(t, &fakeVault{values: map[string]string{}, err: tt.err}, "v", tt.args...)
			if code != tt.wantCode || !strings.Contains(out+errOut, tt.want) {
				t.Fatalf("exit %d, stdout %s, stderr %s; want exit %d mentioning %q", code, out, errOut, tt.wantCode, tt.want)
			}
		})
	}
}
