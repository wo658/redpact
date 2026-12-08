package proc

import (
	"context"
	"io"
	"os"
	"os/exec"
	"slices"
	"sync"
	"syscall"

	"github.com/creack/pty"
)

// SetupToken runs `claude setup-token` on a pseudo-terminal for a sign-in
// from the browser: without a terminal the CLI shows no
// sign-in screen.
type SetupToken struct {
	// Env is the CLI's environment; a terminal type is added to it.
	Env []string
}

// Session is one run of a program on a pseudo-terminal: its screen
// output, its keyboard and a stop that ends its whole session.
type Session interface {
	io.Reader
	io.Writer
	// Stop ends the program; calling it again does nothing.
	Stop()
	Wait() error
}

// TokenSession is one run of the CLI: its screen output, its keyboard and a
// stop that ends its whole session.
type TokenSession struct {
	tty  *os.File
	cmd  *exec.Cmd
	once sync.Once
}

// Start starts the CLI. The terminal is wide so the sign-in URL and the token
// stay on one line each.
func (s SetupToken) Start(ctx context.Context) (Session, error) {
	path, err := exec.LookPath("claude")
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, path, "setup-token")
	cmd.Env = s.env()
	// pty.Start makes the CLI a session leader, so a stop reaches its children.
	tty, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 1000, Rows: 50})
	if err != nil {
		return nil, err
	}
	return &TokenSession{tty: tty, cmd: cmd}, nil
}

// env is Env and a terminal type, which the CLI's sign-in screen needs.
func (s SetupToken) env() []string {
	return append(slices.Clip(s.Env), "TERM=xterm-256color")
}

func (t *TokenSession) Read(p []byte) (int, error) {
	n, err := t.tty.Read(p)
	// The terminal reports EIO once the CLI has exited and its output is read.
	if err != nil && n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func (t *TokenSession) Write(p []byte) (int, error) { return t.tty.Write(p) }

// Stop kills the CLI's session; calling it again does nothing.
func (t *TokenSession) Stop() {
	t.once.Do(func() {
		if t.cmd.Process != nil {
			_ = syscall.Kill(-t.cmd.Process.Pid, syscall.SIGKILL)
		}
	})
}

// Wait waits for the CLI to exit, then closes the terminal.
func (t *TokenSession) Wait() error {
	err := t.cmd.Wait()
	_ = t.tty.Close()
	return err
}
