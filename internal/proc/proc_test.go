package proc

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REDPACT_PROC_TEST", "inherited")
	tests := []struct {
		name     string
		line     string
		env      []string
		wantCode int
		wantOut  string
	}{
		{name: "runs in dir", line: "pwd -P", wantOut: mustEval(t, dir) + "\n"},
		{name: "combines stdout and stderr", line: "echo out; echo err >&2", wantOut: "out\nerr\n"},
		{name: "returns the exit code", line: "exit 3", wantCode: 3},
		{name: "supports shell redirects", line: "echo hi > f && cat f", wantOut: "hi\n"},
		{name: "nil env inherits", line: `echo "$REDPACT_PROC_TEST"`, wantOut: "inherited\n"},
		{name: "explicit env replaces", line: `echo "[$REDPACT_PROC_TEST][$ONLY]"`, env: []string{"ONLY=set"}, wantOut: "[][set]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			code, err := Shell{}.Run(context.Background(), dir, tt.line, tt.env, &out)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d", code, tt.wantCode)
			}
			if out.String() != tt.wantOut {
				t.Fatalf("output = %q, want %q", out.String(), tt.wantOut)
			}
		})
	}
}

func TestRunMissingDir(t *testing.T) {
	var out bytes.Buffer
	if _, err := (Shell{}).Run(context.Background(), filepath.Join(t.TempDir(), "nope"), "true", nil, &out); err == nil {
		t.Fatal("want an error when the command cannot start")
	}
}

func mustEval(t *testing.T, p string) string {
	t.Helper()
	got, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestExec(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name       string
		cmd        Cmd
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "passes arguments without a shell", cmd: Cmd{Name: "/bin/echo", Args: []string{"a; echo b", "$HOME"}}, wantStdout: "a; echo b $HOME\n"},
		{name: "feeds standard input", cmd: Cmd{Name: "/bin/cat", Stdin: strings.NewReader("prompt\n")}, wantStdout: "prompt\n"},
		{name: "keeps the streams apart", cmd: Cmd{Name: "/bin/sh", Args: []string{"-c", "echo out; echo err >&2; exit 4"}}, wantCode: 4, wantStdout: "out\n", wantStderr: "err\n"},
		{name: "runs in dir with only the given env", cmd: Cmd{Name: "/bin/sh", Args: []string{"-c", `pwd -P; echo "[$ONLY]"`}, Env: []string{"ONLY=set"}}, wantStdout: mustEval(t, dir) + "\n[set]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			tt.cmd.Dir, tt.cmd.Stdout, tt.cmd.Stderr = dir, &stdout, &stderr
			code, err := Shell{}.Exec(context.Background(), tt.cmd)
			if err != nil {
				t.Fatalf("Exec: %v", err)
			}
			if code != tt.wantCode || stdout.String() != tt.wantStdout || stderr.String() != tt.wantStderr {
				t.Fatalf("got code %d stdout %q stderr %q, want %d %q %q", code, stdout.String(), stderr.String(), tt.wantCode, tt.wantStdout, tt.wantStderr)
			}
		})
	}
}

func TestExecMissingProgram(t *testing.T) {
	var out bytes.Buffer
	_, err := Shell{}.Exec(context.Background(), Cmd{Name: filepath.Join(t.TempDir(), "nope"), Dir: t.TempDir(), Stdout: &out, Stderr: &out})
	if err == nil {
		t.Fatal("want an error when the program does not exist")
	}
}
