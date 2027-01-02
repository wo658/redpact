package agent

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/store"
)

// The runtime launches agents through these; a mismatch fails here.
var (
	_ Executor = CLI{}
	_ Store    = store.Store{}
)

var start = time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.now
	c.now = c.now.Add(time.Second)
	return t
}

type nopCloser struct{ *bytes.Buffer }

func (nopCloser) Close() error { return nil }

type fakeStore struct {
	mu    sync.Mutex
	saved []evidence.AgentRecord
	logs  map[string]*bytes.Buffer
}

func (s *fakeStore) SaveAgent(r evidence.AgentRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved = append(s.saved, r)
	return nil
}

func (s *fakeStore) CreateAgentLog(id string) (io.WriteCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.logs == nil {
		s.logs = map[string]*bytes.Buffer{}
	}
	b := &bytes.Buffer{}
	s.logs[id] = b
	return nopCloser{b}, nil
}

// fakeExec records what it was asked to run and answers with run.
type fakeExec struct {
	mu    sync.Mutex
	cmd   Command
	env   []string
	stdin string
	run   func(ctx context.Context, out io.Writer) (int, bool, error)
}

func (e *fakeExec) Exec(ctx context.Context, c Command, env []string, stdin io.Reader, out io.Writer) (int, bool, error) {
	in, _ := io.ReadAll(stdin)
	e.mu.Lock()
	e.cmd, e.env, e.stdin = c, env, string(in)
	e.mu.Unlock()
	return e.run(ctx, out)
}

func exitWith(code int, output string) func(context.Context, io.Writer) (int, bool, error) {
	return func(_ context.Context, out io.Writer) (int, bool, error) {
		_, _ = io.WriteString(out, output)
		return code, true, nil
	}
}

func spec() Spec {
	return Spec{Role: evidence.RoleMerge, Harness: evidence.HarnessClaude, Worktree: "/work/repo-merge-1", GitDir: "/work/repo/.git", Home: "/Users/me"}
}

func newService(exec *fakeExec, store *fakeStore, token string) *Launcher {
	return &Launcher{
		Exec:   exec,
		Store:  store,
		Clock:  &fakeClock{now: start},
		Random: bytes.NewReader(bytes.Repeat([]byte{0xab}, 64)),
		Env:    []string{"PATH=/usr/bin", "HOME=/Users/me", "ANTHROPIC_API_KEY=k"},
		Token:  func() string { return token },
	}
}

func TestStart(t *testing.T) {
	tests := []struct {
		name       string
		token      string
		run        func(context.Context, io.Writer) (int, bool, error)
		wantState  evidence.AgentState
		wantSignIn evidence.SignIn
		wantCode   *int
		wantToken  bool
	}{
		{name: "login, exits 0", run: exitWith(0, "done\n"), wantState: evidence.AgentStateExited, wantSignIn: evidence.SignInLogin, wantCode: ptr(0)},
		{name: "token, exits 0", token: "sk-ant-oat01-t", run: exitWith(0, "done\n"), wantState: evidence.AgentStateExited, wantSignIn: evidence.SignInToken, wantCode: ptr(0), wantToken: true},
		{name: "not signed in", run: exitWith(1, "Invalid API key · Please run /login\n"), wantState: evidence.AgentStateNotSignedIn, wantSignIn: evidence.SignInLogin, wantCode: ptr(1)},
		{name: "cli missing", run: func(context.Context, io.Writer) (int, bool, error) {
			return -1, false, errors.New(`exec: "claude": executable file not found in $PATH`)
		}, wantState: evidence.AgentStateCLIMissing, wantSignIn: evidence.SignInLogin},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exec := &fakeExec{run: tt.run}
			store := &fakeStore{}
			s := newService(exec, store, tt.token)
			first, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: spec(), Prompt: "fix the conflict"})
			if err != nil {
				t.Fatalf("Start: %v", err)
			}
			if first.State != evidence.AgentStateRunning || first.ID != "20261203-090000-ababab" || first.Checkout != "c1" || first.SignIn != tt.wantSignIn {
				t.Fatalf("first record = %+v", first)
			}
			last := <-done
			if last.State != tt.wantState || last.SignIn != tt.wantSignIn || last.EndedAt == nil {
				t.Fatalf("last record = %+v, want state %s", last, tt.wantState)
			}
			if (last.ExitCode == nil) != (tt.wantCode == nil) || (last.ExitCode != nil && *last.ExitCode != *tt.wantCode) {
				t.Fatalf("exit code = %v, want %v", last.ExitCode, tt.wantCode)
			}
			if exec.cmd.Name != "claude" || exec.cmd.Dir != "/work/repo-merge-1" || exec.stdin != "fix the conflict" {
				t.Fatalf("ran %+v with stdin %q", exec.cmd, exec.stdin)
			}
			if slices.Contains(exec.env, "ANTHROPIC_API_KEY=k") {
				t.Fatalf("env carries the API key: %q", exec.env)
			}
			if got := slices.Contains(exec.env, "CLAUDE_CODE_OAUTH_TOKEN=sk-ant-oat01-t"); got != tt.wantToken {
				t.Fatalf("token in env = %v, want %v", got, tt.wantToken)
			}
			if len(store.saved) != 2 || store.saved[0].State != evidence.AgentStateRunning || store.saved[1].State != tt.wantState {
				t.Fatalf("saved = %+v", store.saved)
			}
			if _, ok := store.logs[first.ID]; !ok {
				t.Fatal("no log created")
			}
		})
	}
}

// A token stored or removed while the runtime runs applies to the next
// start.
func TestStartReadsTheTokenEachTime(t *testing.T) {
	stored := ""
	exec := &fakeExec{run: exitWith(0, "")}
	s := newService(exec, &fakeStore{}, "")
	s.Token = func() string { return stored }
	for _, token := range []string{"sk-ant-oat01-t", ""} {
		stored = token
		rec, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: spec(), Prompt: "p"})
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		<-done
		want := SignInOf(evidence.HarnessClaude, token)
		if rec.SignIn != want {
			t.Fatalf("sign-in with %q stored = %s, want %s", token, rec.SignIn, want)
		}
		if got := slices.Contains(exec.env, "CLAUDE_CODE_OAUTH_TOKEN=sk-ant-oat01-t"); got != (token != "") {
			t.Fatalf("token in env with %q stored = %v", token, got)
		}
	}
}

func TestStartLogsOutput(t *testing.T) {
	store := &fakeStore{}
	s := newService(&fakeExec{run: exitWith(0, "line 1\nline 2\n")}, store, "")
	first, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: spec(), Prompt: "p"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	<-done
	if got := store.logs[first.ID].String(); got != "line 1\nline 2\n" {
		t.Fatalf("log = %q", got)
	}
}

func TestOneAgentPerCheckout(t *testing.T) {
	release := make(chan struct{})
	exec := &fakeExec{run: func(context.Context, io.Writer) (int, bool, error) {
		<-release
		return 0, true, nil
	}}
	s := newService(exec, &fakeStore{}, "")
	_, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: spec(), Prompt: "p"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	_, _, err = s.Start(context.Background(), Request{Checkout: "c1", Spec: spec(), Prompt: "p"})
	var le *Error
	if !errors.As(err, &le) || le.Code != Busy {
		t.Fatalf("second Start error = %v, want %s", err, Busy)
	}
	if err := s.Check(Request{Checkout: "c1", Spec: spec(), Prompt: "p"}); !errors.As(err, &le) || le.Code != Busy {
		t.Fatalf("Check while an agent runs = %v, want %s", err, Busy)
	}
	if err := s.Check(Request{Checkout: "c2", Spec: spec(), Prompt: "p"}); err != nil {
		t.Fatalf("Check for another checkout = %v", err)
	}
	close(release)
	<-done
	if err := s.Check(Request{Checkout: "c1", Spec: spec(), Prompt: "p"}); err != nil {
		t.Fatalf("Check after the agent ended = %v", err)
	}
	_, done, err = s.Start(context.Background(), Request{Checkout: "c1", Spec: spec(), Prompt: "p"})
	if err != nil {
		t.Fatalf("Start after the first ended: %v", err)
	}
	<-done
}

func TestStopped(t *testing.T) {
	blockUntilStopped := func(ctx context.Context, _ io.Writer) (int, bool, error) {
		<-ctx.Done()
		return -1, true, ctx.Err()
	}
	t.Run("timeout", func(t *testing.T) {
		s := newService(&fakeExec{run: blockUntilStopped}, &fakeStore{}, "")
		s.Timeout = 10 * time.Millisecond
		_, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: spec(), Prompt: "p"})
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		if last := <-done; last.State != evidence.AgentStateFailed {
			t.Fatalf("state = %s, want failed", last.State)
		}
	})
	t.Run("stop", func(t *testing.T) {
		s := newService(&fakeExec{run: blockUntilStopped}, &fakeStore{}, "")
		rec, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: spec(), Prompt: "p"})
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		if !s.Stop(rec.ID) {
			t.Fatal("Stop found no agent")
		}
		if last := <-done; last.State != evidence.AgentStateFailed {
			t.Fatalf("state = %s, want failed", last.State)
		}
		if s.Stop(rec.ID) {
			t.Fatal("Stop found an agent after it ended")
		}
	})
}

func TestStartRefuses(t *testing.T) {
	tests := []struct {
		name string
		req  Request
		code Code
	}{
		{name: "no checkout", req: Request{Spec: spec(), Prompt: "p"}, code: Invalid},
		{name: "no prompt", req: Request{Checkout: "c1", Spec: spec()}, code: Invalid},
		{name: "spec Build refuses", req: Request{Checkout: "c1", Spec: Spec{Role: evidence.RoleMerge, Harness: evidence.HarnessClaude, Worktree: "relative", GitDir: "/g", Home: "/h"}, Prompt: "p"}, code: Invalid},
		{name: "unknown harness", req: Request{Checkout: "c1", Spec: Spec{Role: evidence.RoleAsk, Harness: "aider", Worktree: "/w", GitDir: "/g"}, Prompt: "p"}, code: NotSupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}
			s := newService(&fakeExec{run: exitWith(0, "")}, store, "")
			_, _, err := s.Start(context.Background(), tt.req)
			var le *Error
			if !errors.As(err, &le) || le.Code != tt.code {
				t.Fatalf("Start error = %v, want %s", err, tt.code)
			}
			if len(store.saved) != 0 {
				t.Fatalf("saved %+v for a refused start", store.saved)
			}
			// Check refuses what Start would, without starting anything.
			if err := s.Check(tt.req); !errors.As(err, &le) || le.Code != tt.code {
				t.Fatalf("Check error = %v, want %s", err, tt.code)
			}
		})
	}
}

func ptr(n int) *int { return &n }

func TestStartAddsInstructionsToTheFirstPrompt(t *testing.T) {
	exec := &fakeExec{run: exitWith(0, "")}
	s := newService(exec, &fakeStore{}, "")
	var asked Spec
	s.Instructions = func(sp Spec) string {
		asked = sp
		return "\n\n## Instructions\n\nWrite in Korean.\n"
	}
	_, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: spec(), Prompt: "fix the conflict"})
	if err != nil {
		t.Fatal(err)
	}
	<-done
	if want := "fix the conflict\n\n## Instructions\n\nWrite in Korean.\n"; exec.stdin != want {
		t.Fatalf("stdin = %q, want %q", exec.stdin, want)
	}
	if asked.GitDir != "/work/repo/.git" {
		t.Fatalf("instructions asked for %+v, want the agent's spec", asked)
	}

	// A resumed conversation was given them when it started.
	resumed := spec()
	resumed.Session, resumed.Resume = "0b6a9c52-1c51-4a2b-9d8e-3f4e5a6b7c8d", true
	_, done, err = s.Start(context.Background(), Request{Checkout: "c1", Spec: resumed, Prompt: "and the tests?"})
	if err != nil {
		t.Fatal(err)
	}
	<-done
	if exec.stdin != "and the tests?" {
		t.Fatalf("stdin of a resumed conversation = %q, want the message alone", exec.stdin)
	}
}

func TestStartCapturesCLISessionAndFormatsAntigravityPrompt(t *testing.T) {
	t.Run("codex captures thread_id", func(t *testing.T) {
		exec := &fakeExec{run: exitWith(0, `{"type":"thread.started","thread_id":"0199a213-81c0-7800-8aa1-bbab2a035a53"}`+"\n")}
		st := &fakeStore{}
		s := newService(exec, st, "")
		sp := Spec{Role: evidence.RoleAsk, Harness: evidence.HarnessCodex, Worktree: "/work/repo", GitDir: "/work/repo/.git", Home: "/Users/me"}
		_, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: sp, Prompt: "why?"})
		if err != nil {
			t.Fatal(err)
		}
		last := <-done
		if last.Session != "0199a213-81c0-7800-8aa1-bbab2a035a53" {
			t.Fatalf("session = %q, want captured thread_id", last.Session)
		}
	})

	t.Run("agy formats stdin as stream-json and captures conversation_id", func(t *testing.T) {
		exec := &fakeExec{run: exitWith(0, `{"event":"init","conversation_id":"c3b66b04-872b-4fbe-a3a4-058a026ef20a"}`+"\n")}
		st := &fakeStore{}
		s := newService(exec, st, "")
		sp := Spec{Role: evidence.RoleAsk, Harness: evidence.HarnessAntigravity, Worktree: "/work/repo", GitDir: "/work/repo/.git", Home: "/Users/me"}
		_, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: sp, Prompt: "why?"})
		if err != nil {
			t.Fatal(err)
		}
		last := <-done
		if last.Session != "c3b66b04-872b-4fbe-a3a4-058a026ef20a" {
			t.Fatalf("session = %q, want captured conversation_id", last.Session)
		}
		if want := `{"event":"user","message":{"content":"why?"}}` + "\n"; exec.stdin != want {
			t.Fatalf("stdin = %q, want %q", exec.stdin, want)
		}
	})
}
