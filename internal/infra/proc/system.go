package proc

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// System finds and runs programs for checks.
type System struct{}

// LookPath finds a program on PATH.
func (System) LookPath(name string) (string, error) { return exec.LookPath(name) }

// Output runs a program and returns its standard output. The error carries
// what it printed on standard error.
func (System) Output(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return string(out), fmt.Errorf("%s", msg)
		}
		return string(out), err
	}
	return string(out), nil
}
