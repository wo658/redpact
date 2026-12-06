// Package proc runs project commands through the shell and programs without one.
package proc

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// defaultGrace is how long a stopped command may take to exit after SIGTERM.
const defaultGrace = 5 * time.Second

// drainWait bounds reading output still held open by a process that left
// the command's process group.
const drainWait = time.Second

// Shell runs commands with /bin/sh, each in its own process group so the
// command and every child it starts can be stopped together.
type Shell struct {
	// Grace is how long a stopped command may take to exit after SIGTERM
	// before it gets SIGKILL; zero means five seconds.
	Grace time.Duration
}

// Run runs line in dir, writes its combined output to out and returns the exit
// code. A nil env inherits this process's environment.
//
// When ctx is done the process group gets SIGTERM, then SIGKILL after the
// grace period, and Run returns ctx's error. Processes the command leaves
// running in its group are killed when it exits. Otherwise the error is set
// only when the command could not run at all.
func (s Shell) Run(ctx context.Context, dir, line string, env []string, out io.Writer) (int, error) {
	return s.Exec(ctx, Cmd{Dir: dir, Name: "/bin/sh", Args: []string{"-c", line}, Env: env, Stdout: out, Stderr: out})
}

// Cmd is a program to run without a shell.
type Cmd struct {
	Dir  string
	Name string
	Args []string
	// Env is the whole environment; nil inherits this process's.
	Env    []string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Exec runs c in its own process group and returns its exit code, stopping
// the group the way Run does. When Stdout and Stderr are the same writer the
// two streams share one pipe, so their order is kept; a nil writer discards.
func (s Shell) Exec(ctx context.Context, c Cmd) (int, error) {
	cmd := exec.Command(c.Name, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = c.Env
	cmd.Stdin = c.Stdin
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Pipes of our own, rather than exec's copying, let Wait return when the
	// program exits even if a child still holds its output open.
	outputs := []io.Writer{orDiscard(c.Stdout)}
	if !same(c.Stdout, c.Stderr) {
		outputs = append(outputs, orDiscard(c.Stderr))
	}
	readers := make([]*os.File, 0, len(outputs))
	writers := make([]*os.File, 0, len(outputs))
	defer func() {
		for _, r := range readers {
			r.Close()
		}
	}()
	for range outputs {
		r, w, err := os.Pipe()
		if err != nil {
			for _, w := range writers {
				w.Close()
			}
			return -1, err
		}
		readers = append(readers, r)
		writers = append(writers, w)
	}
	cmd.Stdout = writers[0]
	cmd.Stderr = writers[len(writers)-1]
	err := cmd.Start()
	for _, w := range writers {
		w.Close()
	}
	if err != nil {
		return -1, err
	}
	copied := make(chan struct{}, len(outputs))
	for i, out := range outputs {
		go func() {
			_, _ = io.Copy(out, readers[i])
			copied <- struct{}{}
		}()
	}

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	group := -cmd.Process.Pid
	grace := s.Grace
	if grace <= 0 {
		grace = defaultGrace
	}
	var waitErr error
	select {
	case waitErr = <-exited:
	case <-ctx.Done():
		_ = syscall.Kill(group, syscall.SIGTERM)
		timer := time.NewTimer(grace)
		select {
		case waitErr = <-exited:
			timer.Stop()
		case <-timer.C:
			_ = syscall.Kill(group, syscall.SIGKILL)
			waitErr = <-exited
		}
	}
	// Stop whatever the program left running, then read the rest of its
	// output.
	_ = syscall.Kill(group, syscall.SIGKILL)
	drain := time.After(drainWait)
	for range outputs {
		select {
		case <-copied:
		case <-drain:
			for _, r := range readers {
				r.Close()
			}
			<-copied
		}
	}

	if ctx.Err() != nil {
		return -1, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(waitErr, &exit) {
		return exit.ExitCode(), nil
	}
	if waitErr != nil {
		return -1, waitErr
	}
	return 0, nil
}

// same reports whether two writers are one; writers whose type cannot be
// compared count as different.
func same(a, b io.Writer) (eq bool) {
	defer func() {
		if recover() != nil {
			eq = false
		}
	}()
	return a == b
}

func orDiscard(w io.Writer) io.Writer {
	if w == nil {
		return io.Discard
	}
	return w
}
