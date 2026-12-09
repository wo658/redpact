package agent

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/proc"
)

const (
	loginURL = "https://claude.com/cai/oauth/authorize?code=true&client_id=abc&response_type=code" +
		"&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback&scope=user%3Ainference" +
		"&code_challenge=Xq2b8W1u5yQ0nH3kT7vR9sL4mE6cP2aZ1dF8gJ0hK3o&code_challenge_method=S256&state=Rk3m9Pq2Vx7Lw4Nz8Ty1Bc"
	newToken = "sk-ant-oat01-sample_token_for_parser_tests_only_1234"
)

// fakeCLI plays `claude setup-token` on a terminal: the sign-in screen, then
// the token once a code and Return arrive.
type fakeCLI struct {
	out    *io.PipeReader
	w      *io.PipeWriter
	mu     sync.Mutex
	typed  []string
	stops  int
	done   chan struct{}
	finish func(typed string) string
}

func newFakeCLI(finish func(typed string) string) *fakeCLI {
	r, w := io.Pipe()
	f := &fakeCLI{out: r, w: w, done: make(chan struct{}), finish: finish}
	go func() {
		_, _ = io.WriteString(w, "Browser didn't open? Use the url below to sign in:\r\n\r\n"+loginURL+"\r\n\r\nPaste code here if prompted > ")
	}()
	return f
}

func (f *fakeCLI) Read(p []byte) (int, error) { return f.out.Read(p) }

func (f *fakeCLI) Write(p []byte) (int, error) {
	f.mu.Lock()
	f.typed = append(f.typed, string(p))
	all := strings.Join(f.typed, "")
	f.mu.Unlock()
	if strings.HasSuffix(all, "\r") {
		go func() {
			_, _ = io.WriteString(f.w, f.finish(strings.TrimSuffix(all, "\r")))
			_ = f.w.Close()
		}()
	}
	return len(p), nil
}

func (f *fakeCLI) Stop() {
	f.mu.Lock()
	f.stops++
	f.mu.Unlock()
	_ = f.w.Close()
}

func (f *fakeCLI) Wait() error {
	_, _ = io.Copy(io.Discard, strings.NewReader(""))
	return nil
}

type fakeTerminal struct {
	cli *fakeCLI
	err error
}

func (t *fakeTerminal) Start(context.Context) (proc.Session, error) {
	if t.err != nil {
		return nil, t.err
	}
	return t.cli, nil
}

func success(string) string {
	return "\r\n✓ Long-lived authentication token created successfully!\r\n\r\nYour OAuth token (valid for 1 year):\r\n\r\n" +
		newToken + "\r\n\r\nStore this token securely. You won't be able to see it again.\r\n"
}

// waitFor polls the login until it reaches status.
func waitFor(t *testing.T, s *SignInService, status LoginStatus) LoginFlow {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		l := s.Login()
		if l.Status == status {
			return l
		}
		if time.Now().After(deadline) {
			t.Fatalf("login status = %q (%s), want %q", l.Status, l.Error, status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLoginStoresTheToken(t *testing.T) {
	secrets := &fakeSecrets{values: map[string]string{}}
	cli := newFakeCLI(success)
	s := &SignInService{Secrets: secrets, Terminal: &fakeTerminal{cli: cli}}

	if l, err := s.StartLogin(); err != nil || l.Status != LoginStatusStarting {
		t.Fatalf("StartLogin = %+v, %v", l, err)
	}
	open := waitFor(t, s, LoginStatusOpen)
	if open.URL != loginURL || !open.WantsCode {
		t.Fatalf("open login = %+v", open)
	}
	if _, err := s.SubmitCode("Ab3_x-Y9#Rk3m9Pq2"); err != nil {
		t.Fatal(err)
	}
	done := waitFor(t, s, LoginStatusDone)
	if done.URL != "" {
		t.Errorf("a finished login still shows its URL: %+v", done)
	}
	if got := secrets.values[TokenVar]; got != newToken {
		t.Errorf("stored token = %q", got)
	}
	cli.mu.Lock()
	defer cli.mu.Unlock()
	if strings.Join(cli.typed, "") != "Ab3_x-Y9#Rk3m9Pq2\r" || len(cli.typed) != 2 {
		t.Errorf("typed %q, want the code then Return on its own", cli.typed)
	}
	if cli.stops == 0 {
		t.Error("the CLI was not stopped after the token")
	}
}

func TestLoginRefusals(t *testing.T) {
	secrets := &fakeSecrets{values: map[string]string{}}
	s := &SignInService{Secrets: secrets, Terminal: &fakeTerminal{cli: newFakeCLI(success)}}
	if _, err := s.SubmitCode("abc"); !errors.Is(err, ErrNoLogin) {
		t.Errorf("code without a login: %v, want ErrNoLogin", err)
	}
	if _, err := s.StartLogin(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, LoginStatusOpen)
	if _, err := s.SubmitCode("has space"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad code: %v, want ErrInvalid", err)
	}
	if l := s.CancelLogin(); l.Status != LoginStatusCanceled {
		t.Errorf("cancel = %+v", l)
	}
	if secrets.values[TokenVar] != "" {
		t.Error("a canceled login stored a token")
	}
}

func TestLoginFailsWithoutAToken(t *testing.T) {
	secrets := &fakeSecrets{values: map[string]string{}}
	cli := newFakeCLI(func(typed string) string {
		return "\r\nOAuth error: Invalid code. Please make sure the full code was copied\r\n"
	})
	s := &SignInService{Secrets: secrets, Terminal: &fakeTerminal{cli: cli}}
	if _, err := s.StartLogin(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, LoginStatusOpen)
	if _, err := s.SubmitCode("wrong"); err != nil {
		t.Fatal(err)
	}
	failed := waitFor(t, s, LoginStatusFailed)
	if strings.Contains(failed.Error, "Invalid code") {
		t.Errorf("the error repeats the CLI's output: %q", failed.Error)
	}
}

func TestLoginWithoutTheCLI(t *testing.T) {
	s := &SignInService{Secrets: &fakeSecrets{values: map[string]string{}}, Terminal: &fakeTerminal{err: errors.New(`exec: "claude": executable file not found in $PATH`)}}
	l, err := s.StartLogin()
	if err != nil {
		t.Fatal(err)
	}
	if l.Status != LoginStatusFailed || !strings.Contains(l.Error, "claude") {
		t.Errorf("login = %+v", l)
	}
}
