package proc

import (
	"context"
	"fmt"
	"io"
)

// Process is a command running in the background.
type Process interface {
	// Exited is closed once the command has ended.
	Exited() <-chan struct{}
	ExitCode() int
	// Stop stops the command and everything it started, and waits for it.
	Stop()
}

// Background is a command left running, such as a service a test uses.
type Background struct {
	cancel context.CancelFunc
	done   chan struct{}
	code   int
}

// Start runs line in dir in the background, in its own process group, the
// way Run does. A command that cannot start ends at once with code -1 and
// says why in out.
func (s Shell) Start(dir, line string, env []string, out io.Writer) (Process, error) {
	ctx, cancel := context.WithCancel(context.Background())
	b := &Background{cancel: cancel, done: make(chan struct{})}
	go func() {
		code, err := s.Run(ctx, dir, line, env, orDiscard(out))
		if err != nil && ctx.Err() == nil {
			_, _ = fmt.Fprintf(orDiscard(out), "cannot start %q: %v\n", line, err)
		}
		b.code = code
		close(b.done)
	}()
	return b, nil
}

// Exited is closed once the command has ended.
func (b *Background) Exited() <-chan struct{} { return b.done }

// ExitCode is the command's exit code once Exited is closed.
func (b *Background) ExitCode() int {
	<-b.done
	return b.code
}

// Stop stops the command's process group and waits for it to end.
func (b *Background) Stop() {
	b.cancel()
	<-b.done
}
