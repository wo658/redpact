package agent

import (
	"context"
	"fmt"
	"io"
	"os/exec"

	"github.com/wo658/redpact/internal/proc"
)

// CLI runs the agent CLIs Redpact starts.
type CLI struct {
	Shell proc.Shell
}

// Exec runs c with exactly env, the prompt on standard input and both output
// streams to out, in its own process group like proc.Shell.Exec. started is false
// when the CLI cannot be found, which Exec also notes in out.
func (a CLI) Exec(ctx context.Context, c Command, env []string, stdin io.Reader, out io.Writer) (int, bool, error) {
	// exec looks programs up on this process's PATH, so this is the same
	// lookup Start would make.
	if _, err := exec.LookPath(c.Name); err != nil {
		_, _ = fmt.Fprintf(out, "redpact: %v\n", err)
		return -1, false, err
	}
	code, err := a.Shell.Exec(ctx, proc.Cmd{Dir: c.Dir, Name: c.Name, Args: c.Args, Env: env, Stdin: stdin, Stdout: out, Stderr: out})
	return code, true, err
}
