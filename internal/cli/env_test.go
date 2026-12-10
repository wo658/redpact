package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
)

// fakeVault answers as the runtime would and remembers what it was asked.
type fakeVault struct {
	out api.EnvOutput
	err error
	// calls is each call with its folder and name; value is the last value
	// set.
	calls []string
	value string
}

func (v *fakeVault) Names(_ context.Context, dir string) (api.EnvOutput, error) {
	v.calls = append(v.calls, "names "+dir)
	return v.out, v.err
}

func (v *fakeVault) Set(_ context.Context, dir, name, value string) (api.EnvOutput, error) {
	v.calls = append(v.calls, "set "+dir+" "+name)
	v.value = value
	return v.out, v.err
}

func (v *fakeVault) Unset(_ context.Context, dir, name string) (api.EnvOutput, error) {
	v.calls = append(v.calls, "unset "+dir+" "+name)
	return v.out, v.err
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

func TestEnvSetReadsTheValueAndHandsItOver(t *testing.T) {
	names := []string{"DATABASE_URL"}
	v := &fakeVault{out: api.EnvOutput{OK: true, Repo: "/repo", Names: &names, Hint: "Every test"}}
	code, out, prompt := runEnv(t, v, "postgres://secret", "set", "DATABASE_URL")
	if code != ExitPassed {
		t.Fatalf("exit %d, output %s", code, out)
	}
	if len(v.calls) != 1 || v.calls[0] != "set /repo/sub DATABASE_URL" || v.value != "postgres://secret" {
		t.Fatalf("calls %q, value %q", v.calls, v.value)
	}
	if !strings.Contains(prompt, "DATABASE_URL") {
		t.Errorf("prompt %q does not name the variable", prompt)
	}
	want := "{\n  \"ok\": true,\n  \"repo\": \"/repo\",\n  \"names\": [\n    \"DATABASE_URL\"\n  ],\n  \"hint\": \"Every test\"\n}\n"
	if out != want {
		t.Fatalf("output = %q, want the answer as it is: %q", out, want)
	}
}

func TestEnvPrintsTheAnswer(t *testing.T) {
	names := []string{"A", "B"}
	tests := []struct {
		name     string
		args     []string
		out      api.EnvOutput
		err      error
		wantCall string
		wantCode int
		want     string
	}{
		{name: "list", args: []string{"list"}, out: api.EnvOutput{OK: true, Repo: "/repo", Names: &names}, wantCall: "names /repo/sub", wantCode: ExitPassed, want: `"names": [`},
		{name: "unset", args: []string{"unset", "A"}, out: api.EnvOutput{OK: true, Repo: "/repo", Names: &names, Hint: "Removed A"}, wantCall: "unset /repo/sub A", wantCode: ExitPassed, want: "Removed A"},
		{name: "outside git", args: []string{"list"}, out: api.EnvOutput{Error: &api.Problem{Code: "no_worktree", Message: "no"}}, wantCall: "names /repo/sub", wantCode: ExitInput, want: `"code": "no_worktree"`},
		{name: "invalid name", args: []string{"set", "1A"}, out: api.EnvOutput{Error: &api.Problem{Code: "invalid_name", Message: "bad"}}, wantCall: "set /repo/sub 1A", wantCode: ExitInput, want: `"code": "invalid_name"`},
		{name: "git cannot run", args: []string{"list"}, out: api.EnvOutput{Error: &api.Problem{Code: "git_missing", Message: "no git"}}, wantCall: "names /repo/sub", wantCode: ExitEnv, want: `"code": "git_missing"`},
		{name: "store broken", args: []string{"list"}, out: api.EnvOutput{Error: &api.Problem{Code: "internal", Message: "disk"}}, wantCall: "names /repo/sub", wantCode: ExitEnv, want: `"code": "internal"`},
		{name: "no runtime", args: []string{"unset", "A"}, err: errors.New("no data folder"), wantCall: "unset /repo/sub A", wantCode: ExitEnv, want: `"message": "no data folder"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := &fakeVault{out: tt.out, err: tt.err}
			code, out, errOut := runEnv(t, v, "v", tt.args...)
			if code != tt.wantCode || !strings.Contains(out, tt.want) {
				t.Fatalf("exit %d, stdout %s, stderr %s; want exit %d mentioning %q", code, out, errOut, tt.wantCode, tt.want)
			}
			if len(v.calls) != 1 || v.calls[0] != tt.wantCall {
				t.Fatalf("calls %q, want %q", v.calls, tt.wantCall)
			}
			var got api.EnvOutput
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The value goes to the runtime and nowhere else: an error on the way
// back that quotes it is printed without it.
func TestEnvSetNeverPrintsTheValue(t *testing.T) {
	for _, v := range []*fakeVault{
		{err: errors.New("cannot reach the runtime: postgres://secret")},
		{out: api.EnvOutput{Error: &api.Problem{Code: "internal", Message: "disk postgres://secret"}}},
	} {
		_, out, errOut := runEnv(t, v, "postgres://secret", "set", "A")
		if strings.Contains(out+errOut, "postgres://secret") {
			t.Fatalf("output shows the value: %s %s", out, errOut)
		}
	}
}

func TestEnvRefusesItsArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"value as an argument", []string{"set", "A", "secret"}, "standard input"},
		{"no name", []string{"set"}, "usage"},
		{"unknown subcommand", []string{"get", "A"}, "usage"},
		{"nothing", nil, "usage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := &fakeVault{}
			code, out, errOut := runEnv(t, v, "v", tt.args...)
			if code != ExitInput || out != "" || !strings.Contains(errOut, tt.want) {
				t.Fatalf("exit %d, stdout %s, stderr %s; want exit 2 mentioning %q", code, out, errOut, tt.want)
			}
			if len(v.calls) != 0 {
				t.Fatalf("asked the runtime: %q", v.calls)
			}
		})
	}
}

func TestEnvSetCannotReadTheValue(t *testing.T) {
	var stdout, stderr bytes.Buffer
	v := &fakeVault{}
	env := Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Vault: v, ReadSecret: func(string) (string, error) { return "", errors.New("closed") }}
	code := Run(context.Background(), []string{"env", "set", "A"}, env)
	if code != ExitInput || !strings.Contains(stderr.String(), "cannot read the value: closed") || len(v.calls) != 0 {
		t.Fatalf("exit %d, stderr %q, calls %q", code, stderr.String(), v.calls)
	}
}
